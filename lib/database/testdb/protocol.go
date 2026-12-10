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
	"time"

	"maps"

	"github.com/SENERGY-Platform/device-repository/v3/lib/model"
	"github.com/SENERGY-Platform/models/go/models"
)

func (db *DB) SetProtocol(ctx context.Context, protocol models.Protocol, syncHandler func(models.Protocol, model.SyncAudit[models.Protocol]) error) error {
	return set(ctx, protocol.Id, db.protocols, protocol, syncHandler)
}

func (db *DB) RemoveProtocol(ctx context.Context, id string, syncDeleteHandler func(models.Protocol, model.SyncAudit[models.Protocol]) error) error {
	return del(ctx, id, db.protocols, syncDeleteHandler)
}

func (db *DB) RetryProtocolSync(lockduration time.Duration, syncDeleteHandler func(models.Protocol, model.SyncAudit[models.Protocol]) error, syncHandler func(models.Protocol, model.SyncAudit[models.Protocol]) error) error {
	return nil
}

func (db *DB) GetProtocol(ctx context.Context, id string) (result models.Protocol, exists bool, err error) {
	return get(id, db.protocols)
}
func (db *DB) ListProtocols(ctx context.Context, limit int64, offset int64, sort string) ([]models.Protocol, error) {
	return iterToSlice(maps.Values(db.protocols)), nil
}

func (db *DB) RemoveProtocols(ctx context.Context, ids []string, syncDeleteHandler func([]models.Protocol, *models.AuditInfo) error) error {
	return delMany(ctx, ids, db.protocols, syncDeleteHandler)
}
