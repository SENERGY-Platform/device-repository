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

package testdb

import (
	"context"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/SENERGY-Platform/device-repository/v3/lib/model"
	"github.com/SENERGY-Platform/models/go/models"
)

func (db *DB) SetDeviceClass(ctx context.Context, class models.DeviceClass, syncHandler func(models.DeviceClass, model.SyncAudit[models.DeviceClass]) error) error {
	return set(ctx, class.Id, db.deviceClasses, class, syncHandler)
}

func (db *DB) RemoveDeviceClass(ctx context.Context, id string, syncDeleteHandler func(models.DeviceClass, model.SyncAudit[models.DeviceClass]) error) error {
	return del(ctx, id, db.deviceClasses, syncDeleteHandler)
}

func (db *DB) RetryDeviceClassSync(lockduration time.Duration, syncDeleteHandler func(models.DeviceClass, model.SyncAudit[models.DeviceClass]) error, syncHandler func(models.DeviceClass, model.SyncAudit[models.DeviceClass]) error) error {
	return nil
}

func (db *DB) ListDeviceClasses(ctx context.Context, options model.DeviceClassListOptions) (result []models.DeviceClass, total int64, err error) {
	for _, dc := range db.deviceClasses {
		if (options.Search == "" || strings.Contains(strings.ToLower(dc.Name), strings.ToLower(options.Search))) &&
			(options.Ids == nil || slices.Contains(options.Ids, dc.Id)) {
			result = append(result, dc)
		}
	}
	limit := options.Limit
	offset := options.Offset
	if offset >= int64(len(result)) {
		return []models.DeviceClass{}, int64(len(result)), nil
	}
	return result[offset:min(len(result), int(offset+limit))], int64(len(result)), nil
}

func (db *DB) ListAllDeviceClasses(_ context.Context) ([]models.DeviceClass, error) {
	return iterToSlice(maps.Values(db.deviceClasses)), nil
}
func (db *DB) ListAllDeviceClassesUsedWithControllingFunctions(_ context.Context) ([]models.DeviceClass, error) {
	panic("not implemented")
}
func (db *DB) GetDeviceClass(ctx context.Context, id string) (result models.DeviceClass, exists bool, err error) {
	return get(id, db.deviceClasses)
}
func (db *DB) DeviceClassIsUsed(ctx context.Context, id string) (result bool, where []string, err error) {
	panic("implement me")
}

func (db *DB) RemoveDeviceClasses(ctx context.Context, ids []string, syncDeleteHandler func([]models.DeviceClass, *models.AuditInfo) error) error {
	return delMany(ctx, ids, db.deviceClasses, syncDeleteHandler)
}
