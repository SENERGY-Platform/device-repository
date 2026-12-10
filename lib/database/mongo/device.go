/*
 * Copyright 2019 InfAI (CC SES)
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

var DeviceBson = getBsonFieldObject[model.DeviceWithConnectionState]()

func init() {
	CreateCollections = append(CreateCollections, func(db *Mongo) error {
		var err error
		collection := db.client.Database(db.config.MongoDatabase).Collection(db.config.MongoDeviceCollection)
		err = db.ensureIndex(collection, "deviceidindex", DeviceBson.Id, true, true)
		if err != nil {
			return err
		}
		err = db.ensureIndex(collection, "devicelocalidindex", DeviceBson.LocalId, true, false)
		if err != nil {
			return err
		}
		err = db.ensureIndex(collection, "devicenameindex", DeviceBson.Name, true, false)
		if err != nil {
			return err
		}
		err = db.ensureIndex(collection, "devicedisplaynameindex", DeviceBson.DisplayName, true, false)
		if err != nil {
			return err
		}
		err = db.ensureIndex(collection, "devicenamesortindex", deviceNameSortKey, true, false) //to support faster sort
		if err != nil {
			return err
		}
		err = db.ensureIndex(collection, "devicedisplaynamesortindex", deviceDisplayNameSortKey, true, false) //to support faster sort
		if err != nil {
			return err
		}
		err = db.ensureIndex(collection, "deviceconnectionstateindex", DeviceBson.ConnectionState, true, false) //to support faster sort
		if err != nil {
			return err
		}
		err = db.ensureIndex(collection, "devicedevicetypeindex", DeviceBson.DeviceTypeId, true, false)
		if err != nil {
			return err
		}
		err = db.ensureCompoundIndex(collection, "deviceownerlocalidindex", true, false, DeviceBson.OwnerId, DeviceBson.LocalId)
		if err != nil {
			return err
		}
		err = migrateDisplayName(db, collection)
		if err != nil {
			return err
		}
		err = migrateDeviceSortKeys(db, collection)
		if err != nil {
			return err
		}
		return nil
	})
}

// deviceNameSortKey and deviceDisplayNameSortKey hold lower-cased copies of name and display_name, so that
// sorting by those fields ignores case. A collation on the list query would do the same for the sort, but it
// would also make the equality filters on ids, local ids and attributes case-insensitive.
const deviceNameSortKey = "name_sort"
const deviceDisplayNameSortKey = "display_name_sort"

// deviceSortFields maps the sort fields of the device list to the stored key they are sorted by.
var deviceSortFields = map[string]string{
	DeviceBson.Name:        deviceNameSortKey,
	DeviceBson.DisplayName: deviceDisplayNameSortKey,
}

type DeviceSortKeys struct {
	NameSort        string `bson:"name_sort"`
	DisplayNameSort string `bson:"display_name_sort"`
}

func getDeviceSortKeys(device model.DeviceWithConnectionState) DeviceSortKeys {
	return DeviceSortKeys{
		NameSort:        strings.ToLower(device.Name),
		DisplayNameSort: strings.ToLower(device.DisplayName),
	}
}

// migrateDeviceSortKeys sets the sort keys of devices stored before they existed. It runs after
// migrateDisplayName, whose replace drops them again.
func migrateDeviceSortKeys(db *Mongo, collection *mongo.Collection) error {
	ctx, _ := getTimeoutContext()
	cursor, err := collection.Find(ctx, bson.M{"$or": bson.A{
		bson.M{deviceNameSortKey: bson.M{"$exists": false}},
		bson.M{deviceDisplayNameSortKey: bson.M{"$exists": false}},
	}})
	if err != nil {
		return err
	}
	defer cursor.Close(ctx)
	for cursor.Next(ctx) {
		var device model.DeviceWithConnectionState
		err := cursor.Decode(&device)
		if err != nil {
			return err
		}
		_, err = collection.UpdateOne(ctx, bson.M{DeviceBson.Id: device.Id}, bson.M{"$set": getDeviceSortKeys(device)})
		if err != nil {
			return err
		}
	}
	return cursor.Err()
}

func migrateDisplayName(db *Mongo, collection *mongo.Collection) error {
	ctx, _ := getTimeoutContext()
	cursor, err := collection.Find(ctx, bson.M{DeviceBson.DisplayName: bson.M{"$exists": false}})
	if err != nil {
		return err
	}
	defer cursor.Close(ctx)
	for cursor.Next(ctx) {
		var device model.DeviceWithConnectionState
		err := cursor.Decode(&device)
		if err != nil {
			return err
		}
		device.DisplayName = getDisplayName(device)
		_, err = collection.ReplaceOne(ctx, bson.M{DeviceBson.Id: device.Id}, device, options.Replace().SetUpsert(true))
		if err != nil {
			return err
		}
	}
	return nil
}

func (this *Mongo) deviceCollection() *mongo.Collection {
	return this.client.Database(this.config.MongoDatabase).Collection(this.config.MongoDeviceCollection)
}

func (this *Mongo) GetDevice(ctx context.Context, id string) (device model.DeviceWithConnectionState, exists bool, err error) {
	result := this.deviceCollection().FindOne(ctx, bson.M{DeviceBson.Id: id, NotDeletedFilterKey: NotDeletedFilterValue})
	err = result.Err()
	if errors.Is(err, mongo.ErrNoDocuments) {
		return device, false, nil
	}
	if err != nil {
		return
	}
	err = result.Decode(&device)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return device, false, nil
	}
	return device, true, err
}

type DeviceWithSyncInfo struct {
	model.DeviceWithConnectionState `bson:",inline"`
	DeviceSortKeys                  `bson:",inline"`
	SyncInfo                        `bson:",inline"`
}

// connectionStateWriteAttempts bounds how often SetDevice and SetHub re-read a document whose connection state
// changed between their read and their replace.
const connectionStateWriteAttempts = 5

// beforeConnectionStateReplace runs between the read and the replace of SetDevice and SetHub; tests use it to
// place a concurrent write exactly there.
var beforeConnectionStateReplace = func(id string) {}

// connectionStateFilter matches a stored connection state; the unknown state also matches documents that lack
// the field, because those decode to the unknown state.
func connectionStateFilter(state models.ConnectionState) interface{} {
	if state == models.ConnectionStateUnknown {
		return bson.M{"$in": bson.A{models.ConnectionStateUnknown, nil}}
	}
	return state
}

func (this *Mongo) SetDevice(ctx context.Context, device model.DeviceWithConnectionState, syncHandler func(old model.DeviceWithConnectionState, new model.DeviceWithConnectionState, audit model.SyncAudit[model.DeviceWithConnectionState]) error) error {
	device.DisplayName = getDisplayName(device)
	timestamp := time.Now().Unix()
	collection := this.deviceCollection()

	// connection_state is owned by SetDeviceConnectionState(s): an existing document is replaced only while
	// its stored state is still the one written back, so a concurrent state change is never overwritten.
	requestedState := device.ConnectionState
	var oldDevice model.DeviceWithConnectionState
	var before bson.Raw
	var token string
	written := false
	for attempt := 0; attempt < connectionStateWriteAttempts && !written; attempt++ {
		old, exists, err := this.GetDevice(ctx, device.Id)
		if err != nil {
			return err
		}
		filter := bson.M{DeviceBson.Id: device.Id}
		upsert := true
		if exists {
			oldDevice = old
			device.ConnectionState = old.ConnectionState
			filter[NotDeletedFilterKey] = NotDeletedFilterValue
			filter[DeviceBson.ConnectionState] = connectionStateFilter(old.ConnectionState)
			// no upsert: a mismatch must lead to a retry, never to an insert
			upsert = false
		} else {
			oldDevice = model.DeviceWithConnectionState{}
			device.ConnectionState = requestedState
		}
		beforeConnectionStateReplace(device.Id)
		var replaced bson.Raw
		replaced, written, token, err = replaceWithAudit(ctx, collection, filter, DeviceWithSyncInfo{
			DeviceWithConnectionState: device,
			DeviceSortKeys:            getDeviceSortKeys(device),
			SyncInfo: SyncInfo{
				SyncTodo:          true,
				SyncDelete:        false,
				SyncUnixTimestamp: timestamp,
			},
		}, upsert)
		if err != nil {
			return err
		}
		if written {
			before = replaced
		}
	}
	if !written {
		return fmt.Errorf("unable to set device %v: connection_state changed concurrently in %v attempts", device.Id, connectionStateWriteAttempts)
	}
	err := this.SetLastUpdateTimestamp(ctx, this.config.MongoDeviceCollection, device.OwnerId)
	if err != nil {
		err = nil
	}
	err = syncHandler(oldDevice, device, syncAuditOfWrite[model.DeviceWithConnectionState](model.AuditInfoFromContext(ctx), before))
	if err != nil {
		this.config.GetLogger().Warn(fmt.Sprintf("error in SetDevice::syncHandler %v, will be retried later\n", err))
		return nil
	}
	err = this.setSynced(ctx, collection, DeviceBson.Id, device.Id, timestamp, token)
	if err != nil {
		this.config.GetLogger().Warn(fmt.Sprintf("error in SetDevice::setSynced %v, will be retried later\n", err))
		return nil
	}
	return nil
}

func (this *Mongo) RemoveDevice(ctx context.Context, id string, syncDeleteHandler func(model.DeviceWithConnectionState, model.SyncAudit[model.DeviceWithConnectionState]) error) (err error) {
	old, exists, err := this.GetDevice(ctx, id)
	if err != nil {
		return err
	}
	if !exists {
		return nil
	}
	collection := this.deviceCollection()
	err = this.setDeleted(ctx, collection, DeviceBson.Id, id)
	if err != nil {
		return err
	}
	err = this.SetLastUpdateTimestamp(ctx, this.config.MongoDeviceCollection, old.OwnerId)
	if err != nil {
		err = nil
	}
	err = syncDeleteHandler(old, syncAuditOfRemove(ctx, old))
	if err != nil {
		this.config.GetLogger().Warn(fmt.Sprintf("error in RemoveDevice::syncDeleteHandler %v, will be retried later\n", err))
		return nil
	}
	_, err = collection.DeleteOne(ctx, bson.M{DeviceBson.Id: id})
	if err != nil {
		this.config.GetLogger().Warn(fmt.Sprintf("error in RemoveDevice::DeleteOne %v, will be retried later\n", err))
		return nil
	}
	return nil
}

func (this *Mongo) RetryDeviceSync(lockduration time.Duration, syncDeleteHandler func(model.DeviceWithConnectionState, model.SyncAudit[model.DeviceWithConnectionState]) error, syncHandler func(model.DeviceWithConnectionState, model.SyncAudit[model.DeviceWithConnectionState]) error) error {
	collection := this.deviceCollection()
	jobs, err := FetchSyncJobs[DeviceWithSyncInfo](collection, lockduration, FetchSyncJobsDefaultBatchSize)
	if err != nil {
		return err
	}
	for _, job := range jobs {
		if job.SyncDelete {
			err = syncDeleteHandler(job.DeviceWithConnectionState, syncAuditOfDelete(job.SyncAudit, job.DeviceWithConnectionState))
			if err != nil {
				this.config.GetLogger().Warn(fmt.Sprintf("error in RetryDeviceSync::syncDeleteHandler %v, will be retried later\n", err))
				continue
			}
			ctx, _ := getTimeoutContext()
			_, err = collection.DeleteOne(ctx, bson.M{DeviceBson.Id: job.Id})
			if err != nil {
				this.config.GetLogger().Warn(fmt.Sprintf("error in RetryDeviceSync::DeleteOne %v, will be retried later\n", err))
				continue
			}
		} else if job.SyncTodo {
			err = syncHandler(job.DeviceWithConnectionState, syncAuditOfSet[model.DeviceWithConnectionState](job.SyncAudit))
			if err != nil {
				this.config.GetLogger().Warn(fmt.Sprintf("error in RetryDeviceSync::syncHandler %v, will be retried later\n", err))
				continue
			}
			ctx, _ := getTimeoutContext()
			err = this.setSynced(ctx, collection, DeviceBson.Id, job.Id, job.SyncUnixTimestamp, job.SyncToken)
			if err != nil {
				this.config.GetLogger().Warn(fmt.Sprintf("error in RetryDeviceSync::setSynced %v, will be retried later\n", err))
				continue
			}
		}
	}
	return nil
}

func getDisplayName(device model.DeviceWithConnectionState) string {
	displayName := device.Name
	for _, attr := range device.Attributes {
		if attr.Key == "shared/nickname" && attr.Value != "" {
			displayName = attr.Value
		}
	}
	return displayName
}

func (this *Mongo) GetDeviceByLocalId(ctx context.Context, ownerId string, localId string) (device model.DeviceWithConnectionState, exists bool, err error) {
	filter := bson.M{DeviceBson.LocalId: localId, NotDeletedFilterKey: NotDeletedFilterValue}
	if this.config.LocalIdUniqueForOwner {
		filter[DeviceBson.OwnerId] = ownerId
	}
	result := this.deviceCollection().FindOne(ctx, filter)
	err = result.Err()
	if errors.Is(err, mongo.ErrNoDocuments) {
		return device, false, nil
	}
	if err != nil {
		return
	}
	err = result.Decode(&device)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return device, false, nil
	}
	return device, true, err
}

func (this *Mongo) ListDevices(ctx context.Context, listOptions model.DeviceListOptions, withTotal bool) (result []model.DeviceWithConnectionState, total int64, err error) {
	opt := options.Find()
	if listOptions.Limit > 0 {
		opt.SetLimit(listOptions.Limit)
	}
	if listOptions.Offset > 0 {
		opt.SetSkip(listOptions.Offset)
	}

	if listOptions.SortBy == "" {
		listOptions.SortBy = DeviceBson.Name + ".asc"
	}

	sortby := listOptions.SortBy
	sortby = strings.TrimSuffix(sortby, ".asc")
	sortby = strings.TrimSuffix(sortby, ".desc")

	if key, ok := deviceSortFields[sortby]; ok {
		sortby = key
	}

	direction := int32(1)
	if strings.HasSuffix(listOptions.SortBy, ".desc") {
		direction = int32(-1)
	}
	opt.SetSort(bson.D{{sortby, direction}})

	andFilter := []interface{}{bson.M{NotDeletedFilterKey: NotDeletedFilterValue}}
	filter := bson.M{}
	if listOptions.Ids != nil {
		filter[DeviceBson.Id] = bson.M{"$in": listOptions.Ids}
	}
	if listOptions.Owner != "" {
		filter[DeviceBson.OwnerId] = listOptions.Owner
	}
	if listOptions.LocalIds != nil {
		filter[DeviceBson.LocalId] = bson.M{"$in": listOptions.LocalIds}
	}
	if listOptions.DeviceTypeIds != nil {
		filter[DeviceBson.DeviceTypeId] = bson.M{"$in": listOptions.DeviceTypeIds}
	}
	if listOptions.AttributeKeys != nil {
		filter[DeviceBson.Attributes[0].Key] = bson.M{"$in": listOptions.AttributeKeys}
	}
	if listOptions.AttributeValues != nil {
		filter[DeviceBson.Attributes[0].Value] = bson.M{"$in": listOptions.AttributeValues}
	}
	if listOptions.DeviceAttributeBlacklist != nil {
		for _, attr := range listOptions.DeviceAttributeBlacklist {
			attrFilter := bson.M{}
			attrFilter["key"] = attr.Key
			if attr.Value != "" {
				attrFilter["value"] = attr.Value
			}
			if attr.Origin != "" {
				attrFilter["origin"] = attr.Origin
			}
			andFilter = append(andFilter, bson.M{
				"$nor": []interface{}{
					bson.M{"attributes": bson.M{"$elemMatch": attrFilter}},
				},
			})
		}
	}
	search := strings.TrimSpace(listOptions.Search)
	if search != "" {
		escapedSearch := regexp.QuoteMeta(search)
		orFilter := bson.M{"$or": []interface{}{
			bson.M{DeviceBson.Name: bson.M{"$regex": escapedSearch, "$options": "i"}},
			bson.M{DeviceBson.DisplayName: bson.M{"$regex": escapedSearch, "$options": "i"}},
			bson.M{DeviceBson.LocalId: bson.M{"$regex": escapedSearch, "$options": "i"}},
			bson.M{DeviceBson.Id: bson.M{"$in": model.SearchIds(search, model.URN_DEVICE_PREFIX)}},
		}}
		andFilter = append(andFilter, orFilter)
	}
	if listOptions.ConnectionState != nil {
		filter[DeviceBson.ConnectionState] = listOptions.ConnectionState
	}

	filter["$and"] = andFilter

	cursor, err := this.deviceCollection().Find(ctx, filter, opt)
	if err != nil {
		return result, total, err
	}
	result, err, _ = readCursorResult[model.DeviceWithConnectionState](ctx, cursor)
	if err != nil {
		return result, total, err
	}
	if withTotal {
		total, err = this.deviceCollection().CountDocuments(ctx, filter)
		if err != nil {
			return result, total, err
		}
	}
	return result, total, err
}

func (this *Mongo) DeviceLocalIdsToIds(ctx context.Context, owner string, localIds []string) (ids []string, err error) {
	cursor, err := this.deviceCollection().Find(ctx, bson.M{
		DeviceBson.LocalId:  bson.M{"$in": localIds},
		DeviceBson.OwnerId:  owner,
		NotDeletedFilterKey: NotDeletedFilterValue,
	})
	if err != nil {
		return ids, err
	}
	defer cursor.Close(ctx)
	err = cursor.Err()
	if err != nil {
		return ids, err
	}
	ids = []string{}
	for cursor.Next(ctx) {
		err = cursor.Err()
		if err != nil {
			return ids, err
		}
		device := models.Device{}
		err = cursor.Decode(&device)
		if err != nil {
			return ids, err
		}
		ids = append(ids, device.Id)
	}
	err = cursor.Err()
	if err != nil {
		return ids, err
	}
	return ids, nil
}

func (this *Mongo) SetDeviceConnectionState(ctx context.Context, id string, state models.ConnectionState) error {
	_, err := this.deviceCollection().UpdateOne(ctx, bson.M{
		DeviceBson.Id: id,
	}, bson.M{
		"$set": bson.M{DeviceBson.ConnectionState: state},
	})
	return err
}

func (this *Mongo) SetDeviceConnectionStates(ctx context.Context, states map[string]string) error {
	if len(states) == 0 {
		return nil
	}
	var writeModels []mongo.WriteModel
	for id, state := range states {
		writeModels = append(writeModels, mongo.NewUpdateOneModel().SetFilter(bson.M{
			DeviceBson.Id: id,
		}).SetUpdate(bson.M{
			"$set": bson.M{DeviceBson.ConnectionState: state},
		}))
	}
	_, err := this.deviceCollection().BulkWrite(ctx, writeModels)
	return err
}

func (this *Mongo) DesyncUnknownDevices(ctx context.Context, knownDevices []string) (err error) {
	return this.desyncUnknown(ctx, this.deviceCollection(), DeviceBson.Id, knownDevices)
}

// RemoveDevices is the batch variant of the single remove method, see removeMany.
func (this *Mongo) RemoveDevices(ctx context.Context, ids []string, syncDeleteHandler func([]model.DeviceWithConnectionState, *models.AuditInfo) error) error {
	return removeMany(ctx, this.config.GetLogger(), "RemoveDevices", this.deviceCollection(), DeviceBson.Id, ids,
		func(elements []model.DeviceWithConnectionState, _ []string) error {
			owners := make([]string, 0, len(elements))
			for _, e := range elements {
				owners = append(owners, e.OwnerId)
			}
			_ = this.setLastUpdateTimestampForOwners(ctx, this.config.MongoDeviceCollection, owners)
			return nil
		},
		syncDeleteHandler)
}
