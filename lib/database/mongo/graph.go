/*
 * Copyright 2026 InfAI (CC SES)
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
	"regexp"
	"strings"
	"time"

	"github.com/SENERGY-Platform/device-repository/v3/lib/model"
	"github.com/SENERGY-Platform/models/go/models"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

var GraphBson = getBsonFieldObject[models.Graph]()
var GraphNodeBson = getBsonFieldObject[models.Node]()

func init() {
	CreateCollections = append(CreateCollections, func(db *Mongo) error {
		collection := db.graphCollection()
		err := db.ensureIndex(collection, "graphidindex", GraphBson.Id, true, true)
		if err != nil {
			return err
		}
		err = db.ensureCompoundIndex(collection, "graphnodenodedeviceindex", true, false, GraphBson.Nodes[0].ResourceType, GraphBson.Nodes[0].ResourceId)
		if err != nil {
			return err
		}
		return nil
	})
}

func (this *Mongo) graphCollection() *mongo.Collection {
	return this.client.Database(this.config.MongoDatabase).Collection(this.config.MongoGraphCollection)
}

func (this *Mongo) ListGraphs(ctx context.Context, listOptions model.GraphListOptions) (result []models.Graph, total int64, err error) {
	opt := options.Find()
	if listOptions.Limit > 0 {
		opt.SetLimit(listOptions.Limit)
	}
	if listOptions.Offset > 0 {
		opt.SetSkip(listOptions.Offset)
	}

	if listOptions.SortBy == "" {
		listOptions.SortBy = GraphBson.Id + ".asc"
	}

	sortby := listOptions.SortBy
	sortby = strings.TrimSuffix(sortby, ".asc")
	sortby = strings.TrimSuffix(sortby, ".desc")

	direction := int32(1)
	if strings.HasSuffix(listOptions.SortBy, ".desc") {
		direction = int32(-1)
	}
	opt.SetSort(bson.D{{sortby, direction}})

	andFilter := []interface{}{bson.M{NotDeletedFilterKey: NotDeletedFilterValue}}
	filter := bson.M{}
	if listOptions.Ids != nil {
		filter[GraphBson.Id] = bson.M{"$in": listOptions.Ids}
	}
	if listOptions.Attributes != nil {
		for _, attr := range listOptions.Attributes {
			attrFilter := bson.M{}
			attrFilter["key"] = attr.Key
			if attr.Value != "" {
				attrFilter["value"] = attr.Value
			}
			if attr.Origin != "" {
				attrFilter["origin"] = attr.Origin
			}
			andFilter = append(andFilter, bson.M{"attributes": bson.M{"$elemMatch": attrFilter}})
		}
	}
	if len(listOptions.DeviceIds) > 0 {
		//one $elemMatch with $in instead of one per id: a bulk delete asks for up to 10000 ids at once
		andFilter = append(andFilter, bson.M{"nodes": bson.M{"$elemMatch": bson.M{
			GraphNodeBson.ResourceType: models.GraphResourceTypeDevice,
			GraphNodeBson.ResourceId:   bson.M{"$in": listOptions.DeviceIds},
		}}})
	}

	if len(listOptions.ThingIds) > 0 {
		//one $elemMatch with $in instead of one per id: a bulk delete asks for up to 10000 ids at once
		andFilter = append(andFilter, bson.M{"nodes": bson.M{"$elemMatch": bson.M{
			GraphNodeBson.ResourceType: models.GraphResourceTypeThing,
			GraphNodeBson.ResourceId:   bson.M{"$in": listOptions.ThingIds},
		}}})
	}

	search := strings.TrimSpace(listOptions.Search)
	if search != "" {
		escapedSearch := regexp.QuoteMeta(search)
		orFilter := bson.M{"$or": []interface{}{
			bson.M{GraphBson.Id: bson.M{"$regex": escapedSearch, "$options": "i"}},
			bson.M{GraphBson.Attributes[0].Value: bson.M{"$regex": escapedSearch, "$options": "i"}},
		}}
		andFilter = append(andFilter, orFilter)
	}

	filter["$and"] = andFilter
	cursor, err := this.graphCollection().Find(ctx, filter, opt)
	if err != nil {
		return nil, 0, err
	}
	err = cursor.All(ctx, &result)
	if err != nil {
		return nil, 0, err
	}
	total, err = this.graphCollection().CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	return result, total, nil
}

func (this *Mongo) GetGraph(ctx context.Context, id string) (graph models.Graph, exists bool, err error) {
	result := this.graphCollection().FindOne(ctx, bson.M{GraphBson.Id: id, NotDeletedFilterKey: NotDeletedFilterValue})
	err = result.Err()
	if errors.Is(err, mongo.ErrNoDocuments) {
		return graph, false, nil
	}
	if err != nil {
		return
	}
	err = result.Decode(&graph)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return graph, false, nil
	}
	return graph, true, err
}

type GraphWithSyncInfo struct {
	models.Graph `bson:",inline"`
	SyncInfo     `bson:",inline"`
	Revision     int64 `bson:"revision"` //changes with every write, see SetGraphIfRevision; missing in documents written before it existed
}

// GetGraphWithRevision is GetGraph, and the revision to hand to SetGraphIfRevision. It is 0 for a graph that does not exist.
func (this *Mongo) GetGraphWithRevision(ctx context.Context, id string) (graph models.Graph, revision int64, exists bool, err error) {
	result := this.graphCollection().FindOne(ctx, bson.M{GraphBson.Id: id, NotDeletedFilterKey: NotDeletedFilterValue})
	err = result.Err()
	if errors.Is(err, mongo.ErrNoDocuments) {
		return graph, 0, false, nil
	}
	if err != nil {
		return
	}
	doc := GraphWithSyncInfo{}
	err = result.Decode(&doc)
	if err != nil {
		return graph, 0, false, err
	}
	return doc.Graph, doc.Revision, true, nil
}

func (this *Mongo) SetGraph(ctx context.Context, graph models.Graph, syncHandler func(models.Graph, model.SyncAudit[models.Graph]) error) error {
	_, err := this.replaceGraph(ctx, bson.M{GraphBson.Id: graph.Id}, 0, graph, syncHandler)
	return err
}

// SetGraphIfRevision writes the graph only if the stored graph still has the revision that GetGraphWithRevision answered
// (0 if it did not exist). Otherwise nothing is written and swapped is false.
// The revision is the time of the write in nanoseconds, so a graph that was written in between never has the old one again.
func (this *Mongo) SetGraphIfRevision(ctx context.Context, graph models.Graph, revision int64, syncHandler func(models.Graph, model.SyncAudit[models.Graph]) error) (swapped bool, err error) {
	filter := bson.M{GraphBson.Id: graph.Id, "revision": revision}
	if revision == 0 {
		//no graph, a graph written before revisions existed, or one that is deleted and waits for its cleanup
		filter = bson.M{GraphBson.Id: graph.Id, "$or": []interface{}{
			bson.M{"revision": bson.M{"$in": []interface{}{int64(0), nil}}},
			bson.M{SyncDeleteBson: true},
		}}
	}
	return this.replaceGraph(ctx, filter, revision, graph, syncHandler)
}

func (this *Mongo) replaceGraph(ctx context.Context, filter bson.M, oldRevision int64, graph models.Graph, syncHandler func(models.Graph, model.SyncAudit[models.Graph]) error) (swapped bool, err error) {
	now := time.Now()
	timestamp := now.Unix()
	revision := now.UnixNano()
	if revision <= oldRevision {
		revision = oldRevision + 1
	}
	collection := this.graphCollection()
	before, _, token, err := replaceWithAudit(ctx, collection, filter, GraphWithSyncInfo{
		Graph: graph,
		SyncInfo: SyncInfo{
			SyncTodo:          true,
			SyncDelete:        false,
			SyncUnixTimestamp: timestamp,
		},
		Revision: revision,
	}, true)
	if mongo.IsDuplicateKeyError(err) {
		//the filter did not match an existing graph, so the upsert ran into it
		return false, nil
	}
	if err != nil {
		return false, err
	}
	err = this.SetLastUpdateTimestamp(ctx, this.config.MongoGraphCollection, graph.Owner)
	if err != nil {
		err = nil
	}
	err = syncHandler(graph, syncAuditOfWrite[models.Graph](model.AuditInfoFromContext(ctx), before))
	if err != nil {
		this.config.GetLogger().Warn(fmt.Sprintf("error in SetGraph::syncHandler %v, will be retried later\n", err))
		return true, nil
	}
	err = this.setSynced(ctx, collection, GraphBson.Id, graph.Id, timestamp, token)
	if err != nil {
		this.config.GetLogger().Warn(fmt.Sprintf("error in SetGraph::setSynced %v, will be retried later\n", err))
		return true, nil
	}
	return true, nil
}

func (this *Mongo) RemoveGraph(ctx context.Context, id string, syncDeleteHandler func(models.Graph, model.SyncAudit[models.Graph]) error) error {
	old, exists, err := this.GetGraph(ctx, id)
	if err != nil {
		return err
	}
	if !exists {
		return nil
	}
	collection := this.graphCollection()
	err = this.setDeleted(ctx, collection, GraphBson.Id, id)
	if err != nil {
		return err
	}
	err = this.SetLastUpdateTimestamp(ctx, this.config.MongoGraphCollection, old.Owner)
	if err != nil {
		err = nil
	}
	err = syncDeleteHandler(old, syncAuditOfRemove(ctx, old))
	if err != nil {
		this.config.GetLogger().Warn(fmt.Sprintf("error in RemoveGraph::syncDeleteHandler %v, will be retried later\n", err))
		return nil
	}
	_, err = collection.DeleteOne(ctx, bson.M{GraphBson.Id: id})
	if err != nil {
		this.config.GetLogger().Warn(fmt.Sprintf("error in RemoveGraph::DeleteOne %v, will be retried later\n", err))
		return nil
	}
	return nil
}

func (this *Mongo) RetryGraphSync(lockduration time.Duration, syncDeleteHandler func(models.Graph, model.SyncAudit[models.Graph]) error, syncHandler func(models.Graph, model.SyncAudit[models.Graph]) error) error {
	collection := this.graphCollection()
	jobs, err := FetchSyncJobs[GraphWithSyncInfo](collection, lockduration, FetchSyncJobsDefaultBatchSize)
	if err != nil {
		return err
	}
	for _, job := range jobs {
		if job.SyncDelete {
			err = syncDeleteHandler(job.Graph, syncAuditOfDelete(job.SyncAudit, job.Graph))
			if err != nil {
				this.config.GetLogger().Warn(fmt.Sprintf("error in RetryGraphSync::syncDeleteHandler %v, will be retried later\n", err))
				continue
			}
			ctx, _ := getTimeoutContext()
			_, err = collection.DeleteOne(ctx, bson.M{GraphBson.Id: job.Id})
			if err != nil {
				this.config.GetLogger().Warn(fmt.Sprintf("error in RetryGraphSync::DeleteOne %v, will be retried later\n", err))
				continue
			}
		} else if job.SyncTodo {
			err = syncHandler(job.Graph, syncAuditOfSet[models.Graph](job.SyncAudit))
			if err != nil {
				this.config.GetLogger().Warn(fmt.Sprintf("error in RetryGraphSync::syncHandler %v, will be retried later\n", err))
				continue
			}
			ctx, _ := getTimeoutContext()
			err = this.setSynced(ctx, collection, GraphBson.Id, job.Id, job.SyncUnixTimestamp, job.SyncToken)
			if err != nil {
				this.config.GetLogger().Warn(fmt.Sprintf("error in RetryGraphSync::setSynced %v, will be retried later\n", err))
				continue
			}
		}
	}
	return nil
}

func (this *Mongo) DesyncUnknownGraphs(ctx context.Context, knownGraphs []string) (err error) {
	return this.desyncUnknown(ctx, this.graphCollection(), GraphBson.Id, knownGraphs)
}

// RemoveGraphs is the batch variant of the single remove method, see removeMany.
func (this *Mongo) RemoveGraphs(ctx context.Context, ids []string, syncDeleteHandler func([]models.Graph, *models.AuditInfo) error) error {
	return removeMany(ctx, this.config.GetLogger(), "RemoveGraphs", this.graphCollection(), GraphBson.Id, ids,
		func(elements []models.Graph, _ []string) error {
			owners := make([]string, 0, len(elements))
			for _, e := range elements {
				owners = append(owners, e.Owner)
			}
			_ = this.setLastUpdateTimestampForOwners(ctx, this.config.MongoGraphCollection, owners)
			return nil
		},
		syncDeleteHandler)
}
