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

func (db *DB) SetAspect(ctx context.Context, aspect models.Aspect, syncHandler func(models.Aspect, model.SyncAudit[models.Aspect]) error) error {
	return set(ctx, aspect.Id, db.aspects, aspect, syncHandler)
}

func (db *DB) RemoveAspect(ctx context.Context, id string, syncDeleteHandler func(models.Aspect, model.SyncAudit[models.Aspect]) error) error {
	return del(ctx, id, db.aspects, syncDeleteHandler)
}

func (db *DB) RetryAspectSync(lockduration time.Duration, syncDeleteHandler func(models.Aspect, model.SyncAudit[models.Aspect]) error, syncHandler func(models.Aspect, model.SyncAudit[models.Aspect]) error) error {
	return nil
}

func (db *DB) ListAspects(ctx context.Context, options model.AspectListOptions) (result []models.Aspect, total int64, err error) {
	for _, aspect := range db.aspects {
		if (options.Search == "" || strings.Contains(strings.ToLower(aspect.Name), strings.ToLower(options.Search))) &&
			(options.Ids == nil || slices.Contains(options.Ids, aspect.Id)) &&
			(options.AspectClassIds == nil || slices.Contains(options.AspectClassIds, aspect.AspectClassId)) {
			result = append(result, aspect)
		}
	}
	limit := options.Limit
	offset := options.Offset
	if offset >= int64(len(result)) {
		return []models.Aspect{}, int64(len(result)), nil
	}
	return result[offset:min(len(result), int(offset+limit))], int64(len(result)), nil
}

func (db *DB) GetAspect(ctx context.Context, id string) (result models.Aspect, exists bool, err error) {
	return get(id, db.aspects)
}
func (db *DB) ListAllAspects(_ context.Context) ([]models.Aspect, error) {
	return iterToSlice(maps.Values(db.aspects)), nil
}
func (db *DB) ListAspectsWithMeasuringFunction(ctx context.Context, ancestors bool, descendants bool) ([]models.Aspect, error) {
	panic("not implemented")
}
func (db *DB) ListAspectsWithControllingFunction(ctx context.Context, ancestors bool, descendants bool) ([]models.Aspect, error) {
	panic("not implemented")
}

func (db *DB) AspectIsUsed(ctx context.Context, id string) (result bool, where []string, err error) {

	panic("implement me")
}

func (db *DB) RemoveAspects(ctx context.Context, ids []string, syncDeleteHandler func([]models.Aspect, *models.AuditInfo) error) error {
	return delMany(ctx, ids, db.aspects, syncDeleteHandler)
}
