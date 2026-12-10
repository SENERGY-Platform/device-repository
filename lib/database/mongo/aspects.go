/*
 * Copyright 2022 InfAI (CC SES)
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *    http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package mongo

import (
	"context"
	"errors"
	"fmt"
	"log"
	"regexp"
	"strings"
	"time"

	"github.com/SENERGY-Platform/device-repository/v3/lib/model"
	"github.com/SENERGY-Platform/models/go/models"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

var AspectBson = getBsonFieldObject[models.Aspect]()

func init() {
	CreateCollections = append(CreateCollections, func(db *Mongo) error {
		var err error
		collection := db.client.Database(db.config.MongoDatabase).Collection(db.config.MongoAspectCollection)
		err = db.ensureIndex(collection, "aspectidindex", AspectBson.Id, true, true)
		if err != nil {
			return err
		}
		err = db.ensureIndex(collection, "aspectAspectClassIdIndex", AspectBson.AspectClassId, true, false)
		if err != nil {
			return err
		}
		return nil
	})
}

func (this *Mongo) aspectCollection() *mongo.Collection {
	return this.client.Database(this.config.MongoDatabase).Collection(this.config.MongoAspectCollection)
}

func (this *Mongo) ListAspects(ctx context.Context, listOptions model.AspectListOptions) (result []models.Aspect, total int64, err error) {
	opt := options.Find()
	opt.SetLimit(listOptions.Limit)
	opt.SetSkip(listOptions.Offset)

	parts := strings.Split(listOptions.SortBy, ".")
	sortby := AspectBson.Id
	switch parts[0] {
	case "id":
		sortby = AspectBson.Id
	case "name":
		sortby = AspectBson.Name
	default:
		sortby = AspectBson.Id
	}
	direction := int32(1)
	if len(parts) > 1 && parts[1] == "desc" {
		direction = int32(-1)
	}
	opt.SetSort(bson.D{{sortby, direction}})

	filter := bson.M{NotDeletedFilterKey: NotDeletedFilterValue}
	if listOptions.Ids != nil {
		filter[AspectBson.Id] = bson.M{"$in": listOptions.Ids}
	}
	if listOptions.AspectClassIds != nil {
		filter[AspectBson.AspectClassId] = bson.M{"$in": listOptions.AspectClassIds}
	}
	search := strings.TrimSpace(listOptions.Search)
	if search != "" {
		escapedSearch := regexp.QuoteMeta(search)
		filter[AspectBson.Name] = bson.M{"$regex": escapedSearch, "$options": "i"}
	}

	cursor, err := this.aspectCollection().Find(ctx, filter, opt)
	if err != nil {
		return nil, 0, err
	}
	err = cursor.All(ctx, &result)
	if err != nil {
		return nil, 0, err
	}
	total, err = this.aspectCollection().CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	return result, total, nil
}

func (this *Mongo) GetAspect(ctx context.Context, id string) (aspect models.Aspect, exists bool, err error) {
	result := this.aspectCollection().FindOne(ctx, bson.M{AspectBson.Id: id, NotDeletedFilterKey: NotDeletedFilterValue})
	err = result.Err()
	if errors.Is(err, mongo.ErrNoDocuments) {
		return aspect, false, nil
	}
	if err != nil {
		return
	}
	err = result.Decode(&aspect)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return aspect, false, nil
	}
	return aspect, true, err
}

type AspectWithSyncInfo struct {
	models.Aspect `bson:",inline"`
	SyncInfo      `bson:",inline"`
}

func (this *Mongo) SetAspect(ctx context.Context, aspect models.Aspect, syncHandler func(models.Aspect, model.SyncAudit[models.Aspect]) error) (err error) {
	timestamp := time.Now().Unix()
	collection := this.aspectCollection()
	before, _, token, err := replaceWithAudit(ctx, this.aspectCollection(), bson.M{AspectBson.Id: aspect.Id}, AspectWithSyncInfo{
		Aspect: aspect,
		SyncInfo: SyncInfo{
			SyncTodo:          true,
			SyncDelete:        false,
			SyncUnixTimestamp: timestamp,
		},
	}, true)
	if err != nil {
		return err
	}
	err = this.SetLastUpdateTimestamp(ctx, this.config.MongoAspectCollection, "")
	if err != nil {
		return err
	}
	err = syncHandler(aspect, syncAuditOfWrite[models.Aspect](model.AuditInfoFromContext(ctx), before))
	if err != nil {
		log.Printf("WARNING: error in SetAspect::syncHandler %v, will be retried later\n", err)
		return nil
	}
	err = this.setSynced(ctx, collection, AspectBson.Id, aspect.Id, timestamp, token)
	if err != nil {
		log.Printf("WARNING: error in SetAspect::setSynced %v, will be retried later\n", err)
		return nil
	}
	return nil
}

func (this *Mongo) RemoveAspect(ctx context.Context, id string, syncDeleteHandler func(models.Aspect, model.SyncAudit[models.Aspect]) error) error {
	old, exists, err := this.GetAspect(ctx, id)
	if err != nil {
		return err
	}
	if !exists {
		return nil
	}
	collection := this.aspectCollection()
	err = this.setDeleted(ctx, collection, AspectBson.Id, id)
	if err != nil {
		return err
	}
	err = this.SetLastUpdateTimestamp(ctx, this.config.MongoAspectCollection, "")
	if err != nil {
		return err
	}
	err = syncDeleteHandler(old, syncAuditOfRemove(ctx, old))
	if err != nil {
		log.Printf("WARNING: error in RemoveAspect::syncDeleteHandler %v, will be retried later\n", err)
		return nil
	}
	_, err = collection.DeleteOne(ctx, bson.M{AspectBson.Id: id})
	if err != nil {
		log.Printf("WARNING: error in RemoveAspect::DeleteOne %v, will be retried later\n", err)
		return nil
	}
	return nil
}

func (this *Mongo) RetryAspectSync(lockduration time.Duration, syncDeleteHandler func(models.Aspect, model.SyncAudit[models.Aspect]) error, syncHandler func(models.Aspect, model.SyncAudit[models.Aspect]) error) error {
	collection := this.aspectCollection()
	jobs, err := FetchSyncJobs[AspectWithSyncInfo](collection, lockduration, FetchSyncJobsDefaultBatchSize)
	if err != nil {
		return err
	}
	for _, job := range jobs {
		if job.SyncDelete {
			err = syncDeleteHandler(job.Aspect, syncAuditOfDelete(job.SyncAudit, job.Aspect))
			if err != nil {
				log.Printf("WARNING: error in RetryAspectSync::syncDeleteHandler %v, will be retried later\n", err)
				continue
			}
			// A Set or Remove whose last update timestamp could not be written returns an error but leaves the element marked.
			// A repeated Remove does not find an element marked as deleted, so the timestamp is written here,
			// before the element is deleted or marked as synced; a failure keeps the job for the next run.
			timestampCtx, cancelTimestamp := getTimeoutContext()
			err = this.SetLastUpdateTimestamp(timestampCtx, this.config.MongoAspectCollection, "")
			cancelTimestamp()
			if err != nil {
				this.config.GetLogger().Warn(fmt.Sprintf("error in RetryAspectSync::SetLastUpdateTimestamp %v, will be retried later\n", err))
				continue
			}
			ctx, _ := getTimeoutContext()
			_, err = collection.DeleteOne(ctx, bson.M{AspectBson.Id: job.Id})
			if err != nil {
				log.Printf("WARNING: error in RetryAspectSync::DeleteOne %v, will be retried later\n", err)
				continue
			}
		} else if job.SyncTodo {
			err = syncHandler(job.Aspect, syncAuditOfSet[models.Aspect](job.SyncAudit))
			if err != nil {
				log.Printf("WARNING: error in RetryAspectSync::syncHandler %v, will be retried later\n", err)
				continue
			}
			timestampCtx, cancelTimestamp := getTimeoutContext()
			err = this.SetLastUpdateTimestamp(timestampCtx, this.config.MongoAspectCollection, "")
			cancelTimestamp()
			if err != nil {
				this.config.GetLogger().Warn(fmt.Sprintf("error in RetryAspectSync::SetLastUpdateTimestamp %v, will be retried later\n", err))
				continue
			}
			ctx, _ := getTimeoutContext()
			err = this.setSynced(ctx, collection, AspectBson.Id, job.Id, job.SyncUnixTimestamp, job.SyncToken)
			if err != nil {
				log.Printf("WARNING: error in RetryAspectSync::setSynced %v, will be retried later\n", err)
				continue
			}
		}
	}
	return nil
}

func (this *Mongo) ListAllAspects(ctx context.Context) (result []models.Aspect, err error) {
	cursor, err := this.aspectCollection().Find(ctx, bson.M{NotDeletedFilterKey: NotDeletedFilterValue}, options.Find().SetSort(bson.D{{AspectBson.Id, 1}}))
	if err != nil {
		return nil, err
	}
	defer cursor.Close(context.Background())
	result = []models.Aspect{}
	for cursor.Next(context.Background()) {
		aspect := models.Aspect{}
		err = cursor.Decode(&aspect)
		if err != nil {
			return nil, err
		}
		result = append(result, aspect)
	}
	err = cursor.Err()
	return
}

// returns all aspects used in combination with measuring functions (usage may optionally be by its descendants or ancestors)
func (this *Mongo) ListAspectsWithMeasuringFunction(ctx context.Context, ancestors bool, descendants bool) (result []models.Aspect, err error) {
	return this.listAspectsWithFunctionType(ctx, false, ancestors, descendants)
}

// returns all aspects used in combination with controlling functions (usage may optionally be by its descendants or ancestors)
func (this *Mongo) ListAspectsWithControllingFunction(ctx context.Context, ancestors bool, descendants bool) (result []models.Aspect, err error) {
	return this.listAspectsWithFunctionType(ctx, true, ancestors, descendants)
}

func (this *Mongo) listAspectsWithFunctionType(ctx context.Context, controlling bool, ancestors bool, descendants bool) (result []models.Aspect, err error) {
	aspectIds, err := this.deviceTypeCriteriaCollection().Distinct(ctx, DeviceTypeCriteriaBson.AspectIds[0], bson.M{
		deviceTypeCriteriaIsControllingFunctionKey: controlling,
		DeviceTypeCriteriaBson.AspectIds[0]:        bson.M{"$exists": true, "$ne": bson.A{}},
	})
	if err != nil {
		return nil, err
	}
	var cursor *mongo.Cursor
	if ancestors || descendants {
		or := bson.A{
			bson.D{{AspectNodeBson.Id, bson.M{"$in": aspectIds}}},
		}
		if ancestors {
			or = append(or, bson.D{{aspectNodeAncestorIdsKey, bson.M{"$in": aspectIds}}})
		}
		if descendants {
			or = append(or, bson.D{{aspectNodeDescendentIdsKey, bson.M{"$in": aspectIds}}})
		}
		if len(or) == 0 {
			return []models.Aspect{}, nil
		}
		rootIds, err := this.aspectNodeCollection().Distinct(ctx, AspectNodeBson.RootId, bson.D{{"$or", or}})
		if err != nil {
			return nil, err
		}
		cursor, err = this.aspectCollection().Find(ctx, bson.M{AspectBson.Id: bson.M{"$in": rootIds}, NotDeletedFilterKey: NotDeletedFilterValue}, options.Find().SetSort(bson.D{{AspectBson.Id, 1}}))
		if err != nil {
			return nil, err
		}
	} else {
		cursor, err = this.aspectCollection().Find(ctx, bson.M{AspectBson.Id: bson.M{"$in": aspectIds}, NotDeletedFilterKey: NotDeletedFilterValue}, options.Find().SetSort(bson.D{{AspectBson.Id, 1}}))
		if err != nil {
			return nil, err
		}
	}
	defer cursor.Close(context.Background())
	result = []models.Aspect{}
	for cursor.Next(context.Background()) {
		aspect := models.Aspect{}
		err = cursor.Decode(&aspect)
		if err != nil {
			return nil, err
		}
		result = append(result, aspect)
	}
	err = cursor.Err()
	return
}

// RemoveAspects is the batch variant of the single remove method, see removeMany.
func (this *Mongo) RemoveAspects(ctx context.Context, ids []string, syncDeleteHandler func([]models.Aspect, *models.AuditInfo) error) error {
	return removeMany(ctx, this.config.GetLogger(), "RemoveAspects", this.aspectCollection(), AspectBson.Id, ids,
		func([]models.Aspect, []string) error {
			return this.setLastUpdateTimestampForOwners(ctx, this.config.MongoAspectCollection, []string{""})
		},
		syncDeleteHandler)
}
