/*
 * Copyright 2025 InfAI (CC SES)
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
	"log/slog"
	"time"

	"github.com/SENERGY-Platform/device-repository/v3/lib/model"
	"github.com/SENERGY-Platform/models/go/models"
	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type SyncInfo struct {
	SyncTodo          bool  `bson:"sync_todo"`
	SyncDelete        bool  `bson:"sync_delete"`
	SyncUnixTimestamp int64 `bson:"sync_unix_timestamp"`

	// SyncToken identifies one write. setSynced only marks the write as synced whose token it got, so that the
	// sync of a write cannot mark a later write of the same second as synced. Removed by setSynced.
	SyncToken string `bson:"sync_token,omitempty"`

	// SyncAudit holds audit and previous state of the unsynced change, so that the retry loop publishes them
	// unchanged. It is removed by setSynced.
	SyncAudit *SyncAuditDoc `bson:"sync_audit,omitempty"`
}

// SyncAuditDoc is the stored form of model.SyncAudit. Previous is the replaced document (without sync_audit);
// it is missing for new documents and for deletes, where the deleted document itself is the previous state.
type SyncAuditDoc struct {
	Audit    *models.AuditInfo `bson:"audit,omitempty"`
	Previous bson.Raw          `bson:"previous,omitempty"`
}

const SyncTodoBson = "sync_todo"
const SyncDeleteBson = "sync_delete"
const SyncUnixTimestampBson = "sync_unix_timestamp"
const SyncAuditBson = "sync_audit"
const SyncTokenBson = "sync_token"

// syncAuditOfSet converts the stored block of an unsynced write for the sync handler.
// A previous state that cannot be decoded is logged and left out.
func syncAuditOfSet[T any](doc *SyncAuditDoc) model.SyncAudit[T] {
	result := model.SyncAudit[T]{}
	if doc == nil {
		return result
	}
	result.Audit = doc.Audit
	if len(doc.Previous) > 0 {
		previous := new(T)
		err := bson.Unmarshal(doc.Previous, previous)
		if err != nil {
			slog.Warn("unable to decode previous state of sync audit", "error", err)
		} else {
			result.Previous = previous
		}
	}
	return result
}

// syncAuditOfDelete converts the stored block of an unsynced delete; the deleted element is the previous state.
func syncAuditOfDelete[T any](doc *SyncAuditDoc, deleted T) model.SyncAudit[T] {
	result := model.SyncAudit[T]{Previous: &deleted}
	if doc != nil {
		result.Audit = doc.Audit
	}
	return result
}

// syncAuditOfWrite is the block of a handler call that follows a write: audit from ctx, previous state decoded from
// the replaced document (nil if there was none).
func syncAuditOfWrite[T any](audit *models.AuditInfo, before bson.Raw) model.SyncAudit[T] {
	return syncAuditOfSet[T](&SyncAuditDoc{Audit: audit, Previous: before})
}

// replaceWithAudit replaces the document selected by filter with replacement, like ReplaceOne,
// and stores in the same atomic update the audit information of ctx and the replaced document as sync_audit.
// It returns the replaced document; found is false if there was none: the filter matched nothing and, with upsert,
// a new document has been written. Without upsert, written reports whether a document was replaced.
//
// An existing document is recognised by the field sync_unix_timestamp, which every document written by the
// repository has; the upserted document before the update consists only of the equality fields of the filter.
// A document that is marked as deleted and waits for its cleanup does not count as previous state.
func replaceWithAudit(ctx context.Context, collection *mongo.Collection, filter bson.M, replacement interface{}, upsert bool) (before bson.Raw, written bool, token string, err error) {
	replacementDoc, err := bson.Marshal(replacement)
	if err != nil {
		return nil, false, "", err
	}
	token = uuid.NewString()
	previous := bson.M{"$cond": bson.A{
		bson.M{"$or": bson.A{
			bson.M{"$eq": bson.A{bson.M{"$type": "$" + SyncUnixTimestampBson}, "missing"}},
			bson.M{"$eq": bson.A{"$" + SyncDeleteBson, true}},
		}},
		"$$REMOVE",
		bson.M{"$arrayToObject": bson.M{"$filter": bson.M{
			"input": bson.M{"$objectToArray": "$$ROOT"},
			"cond":  bson.M{"$not": bson.A{bson.M{"$in": bson.A{"$$this.k", bson.A{"_id", SyncAuditBson}}}}},
		}}},
	}}
	auditBlock := bson.M{"previous": previous}
	//the token belongs to the write, not to the sync_audit block: it is set also if there is no audit
	if audit := model.AuditInfoFromContext(ctx); audit != nil {
		auditBlock["audit"] = bson.M{"$literal": audit}
	}
	pipeline := mongo.Pipeline{{{Key: "$replaceWith", Value: bson.M{"$mergeObjects": bson.A{
		bson.M{"$literal": bson.Raw(replacementDoc)},
		bson.M{SyncAuditBson: auditBlock, SyncTokenBson: token},
	}}}}}
	result := collection.FindOneAndUpdate(ctx, filter, pipeline, options.FindOneAndUpdate().SetUpsert(upsert).SetReturnDocument(options.Before))
	err = result.Err()
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, upsert, token, nil
	}
	if err != nil {
		return nil, false, "", err
	}
	before, err = result.Raw()
	if err != nil {
		return nil, false, "", err
	}
	//same rule as in the stored copy of the pipeline above
	if _, err := before.LookupErr(SyncUnixTimestampBson); err != nil {
		return nil, true, token, nil
	}
	if deleted, ok := before.Lookup(SyncDeleteBson).BooleanOK(); ok && deleted {
		return nil, true, token, nil
	}
	return before, true, token, nil
}

var NotDeletedFilterKey = "$or"
var NotDeletedFilterValue = []interface{}{
	bson.M{SyncDeleteBson: bson.M{"$exists": false}},
	bson.M{SyncDeleteBson: false},
}

// setSynced marks the write with the given token as synced. A later write has another token and stays unsynced,
// also if it happened in the same second. Documents without token (written before it existed) match an empty token.
func (this *Mongo) setSynced(ctx context.Context, collection *mongo.Collection, idField string, idValue string, unixTimestampWhereElementIsUnsynced int64, token string) error {
	var tokenFilter interface{} = nil //matches a missing token
	if token != "" {
		tokenFilter = token
	}
	_, err := collection.UpdateOne(ctx, bson.M{
		idField:               idValue,
		SyncUnixTimestampBson: unixTimestampWhereElementIsUnsynced,
		SyncTokenBson:         tokenFilter,
	}, bson.M{
		"$set": bson.M{
			SyncTodoBson:          false,
			SyncUnixTimestampBson: time.Now().Unix(),
		},
		"$unset": bson.M{SyncAuditBson: "", SyncTokenBson: ""},
	})
	return err
}

// markDeletedUpdate is the update that marks documents as deleted and replaces the audit block of an earlier,
// unsynced write by the audit information of ctx.
func markDeletedUpdate(ctx context.Context) bson.M {
	update := bson.M{
		"$set": bson.M{
			SyncTodoBson:          true,
			SyncDeleteBson:        true,
			SyncUnixTimestampBson: time.Now().Unix(),
		},
	}
	//the token of an earlier write goes: its late setSynced must not touch the document that is now marked as deleted
	unset := bson.M{SyncTokenBson: ""}
	if audit := model.AuditInfoFromContext(ctx); audit != nil {
		update["$set"].(bson.M)[SyncAuditBson] = SyncAuditDoc{Audit: audit}
	} else {
		unset[SyncAuditBson] = ""
	}
	update["$unset"] = unset
	return update
}

func (this *Mongo) setDeleted(ctx context.Context, collection *mongo.Collection, idField string, idValue string) error {
	_, err := collection.UpdateOne(ctx, bson.M{
		idField: idValue,
	}, markDeletedUpdate(ctx))
	return err
}

// removeMany is the batch counterpart of the Remove<Resource> methods: it marks all existing, not yet deleted elements
// with the given ids as deleted, calls the sync handler once with all of them and deletes them afterwards.
// Like in the single variants, a failing sync handler or delete is logged and not returned:
// the marked elements are picked up by the Retry<Resource>Sync loop.
//
// afterMark runs once after the elements are marked (last update timestamps, dependent collections);
// it receives the loaded elements and their ids in the same order. An error from afterMark ends the removal
// before the sync handler is called, which matches the single variants of the resources that need it. afterMark may be nil.
// An error wrapping ErrLastUpdateTimestamp is returned to the caller, any other error is logged and not returned.
// Unknown ids and elements that are already marked as deleted are ignored.
func removeMany[T any](ctx context.Context, logger *slog.Logger, name string, collection *mongo.Collection, idField string, ids []string, afterMark func(elements []T, ids []string) error, syncDeleteHandler func([]T, *models.AuditInfo) error) error {
	if len(ids) == 0 {
		return nil
	}
	cursor, err := collection.Find(ctx, bson.M{idField: bson.M{"$in": ids}, NotDeletedFilterKey: NotDeletedFilterValue})
	if err != nil {
		return err
	}
	var raws []bson.Raw
	err = cursor.All(ctx, &raws)
	if err != nil {
		return err
	}
	if len(raws) == 0 {
		return nil
	}
	elements := make([]T, 0, len(raws))
	foundIds := make([]string, 0, len(raws))
	for _, raw := range raws {
		var element T
		err = bson.Unmarshal(raw, &element)
		if err != nil {
			return err
		}
		id, ok := raw.Lookup(idField).StringValueOK()
		if !ok {
			return fmt.Errorf("%v: element without string field %v", name, idField)
		}
		elements = append(elements, element)
		foundIds = append(foundIds, id)
	}

	_, err = collection.UpdateMany(ctx, bson.M{idField: bson.M{"$in": foundIds}}, markDeletedUpdate(ctx))
	if err != nil {
		return err
	}

	if afterMark != nil {
		err = afterMark(elements, foundIds)
		if errors.Is(err, ErrLastUpdateTimestamp) {
			return err
		}
		if err != nil {
			logger.Warn(fmt.Sprintf("error in %v::afterMark %v, will be retried later\n", name, err))
			return nil
		}
	}

	err = syncDeleteHandler(elements, model.AuditInfoFromContext(ctx))
	if err != nil {
		logger.Warn(fmt.Sprintf("error in %v::syncDeleteHandler %v, will be retried later\n", name, err))
		return nil
	}
	// fresh context: the sync handler may have used up the deadline of ctx, and the marked documents are only removed here
	deleteCtx, cancel := getTimeoutContext()
	defer cancel()
	_, err = collection.DeleteMany(deleteCtx, bson.M{idField: bson.M{"$in": foundIds}})
	if err != nil {
		logger.Warn(fmt.Sprintf("error in %v::DeleteMany %v, will be retried later\n", name, err))
		return nil
	}
	return nil
}

// setLastUpdateTimestampForOwners calls SetLastUpdateTimestamp once for every distinct owner.
// Errors are logged by SetLastUpdateTimestamp. Every owner is tried, the first error is returned;
// callers for collections that do not back a 304 answer ignore it, like the single remove methods do.
func (this *Mongo) setLastUpdateTimestampForOwners(ctx context.Context, collection string, owners []string) (err error) {
	seen := map[string]bool{}
	for _, owner := range owners {
		if seen[owner] {
			continue
		}
		seen[owner] = true
		if ownerErr := this.SetLastUpdateTimestamp(ctx, collection, owner); ownerErr != nil && err == nil {
			err = ownerErr
		}
	}
	return err
}

func (this *Mongo) desyncUnknown(ctx context.Context, collection *mongo.Collection, idField string, knownIds []string) error {
	result, err := collection.UpdateOne(ctx, bson.M{
		idField: bson.M{"$nin": knownIds},
	}, bson.M{
		"$set": bson.M{SyncTodoBson: true},
	})
	if err != nil {
		return err
	}
	this.config.GetLogger().Info("desynced unknown elements", "collection", collection.Name(), "affected", result.ModifiedCount)
	return nil
}

const FetchSyncJobsDefaultBatchSize = 1000

func FetchSyncJobs[OutputType any](collection *mongo.Collection, syncLockDuration time.Duration, maxBatchSize int) (jobs []OutputType, err error) {
	defer func() {
		slog.Debug("fetch sync jobs", "collection", collection.Name(), "jobs", len(jobs), "error", err)
	}()
	now := time.Now()
	cutoff := now.Add(-syncLockDuration)
	loopBreakTime := now.Add(syncLockDuration)
	for {
		//should never happen, emergency break
		if !time.Now().Before(loopBreakTime) {
			return jobs, nil
		}

		job, err := fetchSyncJob[OutputType](collection, now, cutoff)

		//no more jobs in queue
		if errors.Is(err, mongo.ErrNoDocuments) {
			return jobs, nil
		}

		//normal error handling
		if err != nil {
			return nil, err
		}

		jobs = append(jobs, job)

		if len(jobs) >= maxBatchSize {
			return jobs, nil
		}
	}
}

func fetchSyncJob[OutputType any](collection *mongo.Collection, now time.Time, cutoff time.Time) (job OutputType, err error) {
	ctx, _ := context.WithTimeout(context.Background(), 5*time.Second)
	result := collection.FindOneAndUpdate(ctx,
		bson.M{
			SyncTodoBson:          true,
			SyncUnixTimestampBson: bson.M{"$lt": cutoff.Unix()},
		},
		bson.M{
			"$set": bson.M{
				SyncUnixTimestampBson: now.Unix(),
			},
		},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	)
	if result.Err() != nil {
		err = result.Err()
		return job, err
	}
	err = result.Decode(&job)
	return job, err
}

// syncAuditOfRemove is the block of a handler call that follows a delete: audit from ctx, the deleted element as previous state.
func syncAuditOfRemove[T any](ctx context.Context, deleted T) model.SyncAudit[T] {
	return model.SyncAudit[T]{Audit: model.AuditInfoFromContext(ctx), Previous: &deleted}
}
