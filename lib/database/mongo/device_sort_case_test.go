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
	"slices"
	"sync"
	"testing"

	"github.com/SENERGY-Platform/device-repository/v3/lib/configuration"
	"github.com/SENERGY-Platform/device-repository/v3/lib/model"
	"github.com/SENERGY-Platform/device-repository/v3/lib/tests/docker"
	"github.com/SENERGY-Platform/models/go/models"
	"go.mongodb.org/mongo-driver/bson"
)

func TestDeviceListSortIgnoresCase(t *testing.T) {
	wg := &sync.WaitGroup{}
	defer wg.Wait()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	conf, err := configuration.Load("../../../config.json")
	if err != nil {
		t.Fatal(err)
	}
	port, _, err := docker.MongoDB(ctx, wg)
	if err != nil {
		t.Fatal(err)
	}
	conf.MongoUrl = "mongodb://localhost:" + port
	m, err := New(conf)
	if err != nil {
		t.Fatal(err)
	}

	noSync := func(old, new model.DeviceWithConnectionState, _ model.SyncAudit[model.DeviceWithConnectionState]) error {
		return nil
	}
	for _, name := range []string{"beta", "Alpha", "Zeta"} {
		err = m.SetDevice(ctx, model.DeviceWithConnectionState{Device: models.Device{Id: name, LocalId: name, Name: name, DeviceTypeId: "dt", OwnerId: "owner"}}, noSync)
		if err != nil {
			t.Fatal(err)
		}
	}
	// stored with a nickname, so display_name and name sort differently
	err = m.SetDevice(ctx, model.DeviceWithConnectionState{Device: models.Device{Id: "nick", LocalId: "nick", Name: "AAA", DeviceTypeId: "dt", OwnerId: "owner",
		Attributes: []models.Attribute{{Key: "shared/nickname", Value: "delta"}}}}, noSync)
	if err != nil {
		t.Fatal(err)
	}
	// stored before the sort keys existed
	_, err = m.deviceCollection().InsertOne(ctx, bson.M{"id": "legacy", "local_id": "legacy", "name": "alpha2", "display_name": "alpha2", "device_type_id": "dt", "owner_id": "owner"})
	if err != nil {
		t.Fatal(err)
	}
	err = migrateDeviceSortKeys(m, m.deviceCollection())
	if err != nil {
		t.Fatal(err)
	}

	tests := map[string][]string{
		"display_name.asc":  {"Alpha", "alpha2", "beta", "delta", "Zeta"},
		"display_name.desc": {"Zeta", "delta", "beta", "alpha2", "Alpha"},
		"name.asc":          {"delta", "Alpha", "alpha2", "beta", "Zeta"}, // "AAA" is the name of "delta"
	}
	for sortBy, expected := range tests {
		result, _, err := m.ListDevices(ctx, model.DeviceListOptions{SortBy: sortBy}, false)
		if err != nil {
			t.Fatal(err)
		}
		actual := []string{}
		for _, d := range result {
			actual = append(actual, d.DisplayName)
		}
		if !slices.Equal(actual, expected) {
			t.Errorf("%v: expected %v, got %v", sortBy, expected, actual)
		}
	}
}
