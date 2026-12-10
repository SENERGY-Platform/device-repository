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

package testdb

import (
	"context"
	"slices"
	"testing"

	"github.com/SENERGY-Platform/device-repository/v3/lib/configuration"
	"github.com/SENERGY-Platform/device-repository/v3/lib/model"
	"github.com/SENERGY-Platform/models/go/models"
)

// the double has to answer a search like mongo does, see lib/database/mongo/search_test.go
func TestSearchMatchesLocalIdsAndIds(t *testing.T) {
	ctx := context.Background()
	db := NewTestDB(configuration.Config{})

	deviceId := model.URN_DEVICE_PREFIX + "0b0e1a5c-6f3d-4f5e-9a39-2a6f1c3b7d10"
	deviceShortId, err := models.ShortenId(deviceId)
	if err != nil {
		t.Fatal(err)
	}
	err = db.SetDevice(ctx, model.DeviceWithConnectionState{Device: models.Device{Id: deviceId, LocalId: "tamota_DF4842_", Name: "Steckdose"}, DisplayName: "Küche"}, func(_, _ model.DeviceWithConnectionState, _ model.SyncAudit[model.DeviceWithConnectionState]) error {
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	hubId := model.URN_HUB_PREFIX + "5e8f2a1b-3c4d-4e5f-8a9b-0c1d2e3f4a5b"
	hubShortId, err := models.ShortenId(hubId)
	if err != nil {
		t.Fatal(err)
	}
	err = db.SetHub(ctx, model.HubWithConnectionState{Hub: models.Hub{Id: hubId, Name: "Gateway", DeviceLocalIds: []string{"tamota_DF4842_"}}}, func(model.HubWithConnectionState, model.SyncAudit[model.HubWithConnectionState]) error { return nil })
	if err != nil {
		t.Fatal(err)
	}

	deviceTests := map[string][]string{
		"df4842":      {deviceId},
		"küche":       {deviceId},
		deviceId:      {deviceId},
		deviceShortId: {deviceId},
		"0b0e1a5c":    {},
		hubId:         {},
		hubShortId:    {},
	}
	for search, expected := range deviceTests {
		result, _, err := db.ListDevices(ctx, model.DeviceListOptions{Search: search, Limit: 10}, false)
		if err != nil {
			t.Fatal(err)
		}
		actual := []string{}
		for _, d := range result {
			actual = append(actual, d.Id)
		}
		if !slices.Equal(actual, expected) {
			t.Errorf("devices, search %q: expected %v, got %v", search, expected, actual)
		}
	}

	hubTests := map[string][]string{
		"gateway":     {hubId},
		"df4842":      {},
		hubId:         {hubId},
		hubShortId:    {hubId},
		"5e8f2a1b":    {},
		deviceId:      {},
		deviceShortId: {},
	}
	for search, expected := range hubTests {
		result, _, err := db.ListHubs(ctx, model.HubListOptions{Search: search, Limit: 10}, false)
		if err != nil {
			t.Fatal(err)
		}
		actual := []string{}
		for _, h := range result {
			actual = append(actual, h.Id)
		}
		if !slices.Equal(actual, expected) {
			t.Errorf("hubs, search %q: expected %v, got %v", search, expected, actual)
		}
	}
}
