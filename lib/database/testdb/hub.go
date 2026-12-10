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
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/SENERGY-Platform/device-repository/v3/lib/model"
	"github.com/SENERGY-Platform/models/go/models"
)

func (db *DB) SetHub(ctx context.Context, hub model.HubWithConnectionState, syncHandler func(model.HubWithConnectionState, model.SyncAudit[model.HubWithConnectionState]) error) error {
	return set(ctx, hub.Id, db.hubs, hub, syncHandler)
}

func (db *DB) RemoveHub(ctx context.Context, id string, syncDeleteHandler func(model.HubWithConnectionState, model.SyncAudit[model.HubWithConnectionState]) error) error {
	return del(ctx, id, db.hubs, syncDeleteHandler)
}

func (db *DB) RetryHubSync(lockduration time.Duration, syncDeleteHandler func(model.HubWithConnectionState, model.SyncAudit[model.HubWithConnectionState]) error, syncHandler func(model.HubWithConnectionState, model.SyncAudit[model.HubWithConnectionState]) error) error {
	return nil
}

func (db *DB) GetHub(ctx context.Context, id string) (hub model.HubWithConnectionState, exists bool, err error) {
	return get(id, db.hubs)
}
func (db *DB) GetHubsByDeviceId(ctx context.Context, id string) (hubs []model.HubWithConnectionState, err error) {
	for i := range db.hubs {
		for j := range db.hubs[i].DeviceIds {
			if db.hubs[i].DeviceLocalIds[j] == id {
				hubs = append(hubs, db.hubs[i])
				break
			}
		}
	}
	return
}

func (db *DB) ListHubs(ctx context.Context, options model.HubListOptions, withTotal bool) (hubs []model.HubWithConnectionState, total int64, err error) {
	hubs = []model.HubWithConnectionState{}
	var r *regexp.Regexp
	if options.Search != "" {
		r, err = regexp.Compile("(?i)" + regexp.QuoteMeta(options.Search))
		if err != nil {
			return nil, total, err
		}

	}
	for _, hub := range db.hubs {
		if options.Ids != nil && !slices.Contains(options.Ids, hub.Id) {
			continue
		}
		if options.ConnectionState != nil && *options.ConnectionState != hub.ConnectionState {
			continue
		}
		if options.Search != "" && r != nil {
			if !r.MatchString(hub.Name) && !slices.Contains(model.SearchIds(options.Search, model.URN_HUB_PREFIX), hub.Id) {
				continue
			}
		}
		hubs = append(hubs, hub)
	}
	if options.SortBy == "" {
		options.SortBy = "name.asc"
	}
	sortby := options.SortBy
	sortby = strings.TrimSuffix(sortby, ".asc")
	sortby = strings.TrimSuffix(sortby, ".desc")

	direction := 1
	if strings.HasSuffix(options.SortBy, ".desc") {
		direction = -1
	}
	slices.SortFunc(hubs, func(a, b model.HubWithConnectionState) int {
		afield := a.Name
		bfield := b.Name
		if sortby == "id" {
			afield = a.Id
			bfield = b.Id
		}
		return strings.Compare(afield, bfield) * direction
	})

	total = int64(len(hubs))
	if options.Limit > 0 || options.Offset > 0 {
		if options.Offset >= int64(len(hubs)) {
			return []model.HubWithConnectionState{}, total, nil
		}
		if (options.Limit + options.Offset) >= int64(len(hubs)) {
			return hubs[options.Offset:], total, nil
		}
		return hubs[options.Offset : options.Limit+options.Offset], total, nil
	}

	return hubs, total, nil
}

func (db *DB) SetHubConnectionState(ctx context.Context, id string, state models.ConnectionState) error {
	hub, ok := db.hubs[id]
	if !ok {
		return nil
	}
	hub.ConnectionState = state
	return db.SetHub(ctx, hub, nil)
}

func (db *DB) SetHubConnectionStates(ctx context.Context, states map[string]string) error {
	return nil
}

func (db *DB) DesyncUnknownHubs(ctx context.Context, knownHubs []string) (err error) {
	return nil
}

func (db *DB) RemoveHubs(ctx context.Context, ids []string, syncDeleteHandler func([]model.HubWithConnectionState, *models.AuditInfo) error) error {
	return delMany(ctx, ids, db.hubs, syncDeleteHandler)
}
