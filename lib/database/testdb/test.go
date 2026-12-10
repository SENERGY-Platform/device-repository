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
	"iter"
	"sync"

	"github.com/SENERGY-Platform/device-repository/v3/lib/configuration"
	"github.com/SENERGY-Platform/device-repository/v3/lib/database"
	"github.com/SENERGY-Platform/device-repository/v3/lib/database/mongo"
	"github.com/SENERGY-Platform/device-repository/v3/lib/model"
	"github.com/SENERGY-Platform/models/go/models"
)

type DB struct {
	config                  configuration.Config
	defaultDeviceAttributes map[string][]models.Attribute
	devices                 map[string]model.DeviceWithConnectionState
	hubs                    map[string]model.HubWithConnectionState
	deviceTypes             map[string]models.DeviceType
	deviceGroups            map[string]models.DeviceGroup
	protocols               map[string]models.Protocol
	aspects                 map[string]models.Aspect
	aspectClasses           map[string]models.AspectClass
	aspectNodes             map[string]models.AspectNode
	characteristics         map[string]models.Characteristic
	concepts                map[string]models.Concept
	deviceClasses           map[string]models.DeviceClass
	functions               map[string]models.Function
	locations               map[string]models.Location
	graphs                  map[string]models.Graph
	graphRevisions          map[string]int64
	things                  map[string]models.Thing
	thingRevisions          map[string]int64
	permissions             []Resource
	mux                     sync.Mutex
}

type Resource struct {
	Id      string `json:"id"`
	TopicId string `json:"topic_id"`
	model.ResourceRights
}

func NewTestDB(config configuration.Config) database.Database {
	return &DB{
		config:                  config,
		defaultDeviceAttributes: make(map[string][]models.Attribute),
		devices:                 make(map[string]model.DeviceWithConnectionState),
		hubs:                    make(map[string]model.HubWithConnectionState),
		deviceTypes:             make(map[string]models.DeviceType),
		deviceGroups:            make(map[string]models.DeviceGroup),
		protocols:               make(map[string]models.Protocol),
		aspects:                 make(map[string]models.Aspect),
		aspectClasses:           make(map[string]models.AspectClass),
		aspectNodes:             make(map[string]models.AspectNode),
		characteristics:         make(map[string]models.Characteristic),
		concepts:                make(map[string]models.Concept),
		deviceClasses:           make(map[string]models.DeviceClass),
		functions:               make(map[string]models.Function),
		locations:               make(map[string]models.Location),
		graphs:                  make(map[string]models.Graph),
		graphRevisions:          make(map[string]int64),
		things:                  make(map[string]models.Thing),
		thingRevisions:          make(map[string]int64),
	}
}

func (db *DB) Disconnect() {}

func (db *DB) RunStartupMigrations(methods mongo.MigrationMethods) error {
	return nil
}

func get[T any](id string, m map[string]T) (T, bool, error) {
	resp, ok := m[id]
	return resp, ok, nil
}

func set[T any](ctx context.Context, id string, m map[string]T, t T, syncHandler func(T, model.SyncAudit[T]) error) error {
	old, existed := m[id]
	m[id] = t
	if syncHandler == nil {
		return nil
	}
	return syncHandler(t, writeAudit(ctx, old, existed))
}

func setWithOld[T any](ctx context.Context, id string, m map[string]T, t T, syncHandler func(T, T, model.SyncAudit[T]) error) error {
	old, existed := m[id]
	m[id] = t
	if syncHandler == nil {
		return nil
	}
	return syncHandler(old, t, writeAudit(ctx, old, existed))
}

// writeAudit is the audit block the mongo database stores with a write: audit information of ctx and the replaced element.
func writeAudit[T any](ctx context.Context, old T, existed bool) model.SyncAudit[T] {
	result := model.SyncAudit[T]{Audit: model.AuditInfoFromContext(ctx)}
	if existed {
		result.Previous = &old
	}
	return result
}

func del[T any](ctx context.Context, id string, m map[string]T, syncDeleteHandler func(T, model.SyncAudit[T]) error) error {
	var err error
	e, ok := m[id]
	delete(m, id)
	if ok && syncDeleteHandler != nil {
		err = syncDeleteHandler(e, model.SyncAudit[T]{Audit: model.AuditInfoFromContext(ctx), Previous: &e})
	}
	return err
}

// delMany removes all known ids and calls the sync handler once with the removed elements, in the order of ids.
func delMany[T any](ctx context.Context, ids []string, m map[string]T, syncDeleteHandler func([]T, *models.AuditInfo) error) error {
	removed := []T{}
	for _, id := range ids {
		e, ok := m[id]
		if !ok {
			continue
		}
		delete(m, id)
		removed = append(removed, e)
	}
	if len(removed) == 0 || syncDeleteHandler == nil {
		return nil
	}
	return syncDeleteHandler(removed, model.AuditInfoFromContext(ctx))
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func iterToSlice[T any](seq iter.Seq[T]) (result []T) {
	for e := range seq {
		result = append(result, e)
	}
	return
}
