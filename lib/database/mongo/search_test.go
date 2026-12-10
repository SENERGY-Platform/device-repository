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
)

func TestSearchMatchesLocalIdsAndIds(t *testing.T) {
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

	tasmotaId := model.URN_DEVICE_PREFIX + "0b0e1a5c-6f3d-4f5e-9a39-2a6f1c3b7d10"
	tasmotaShortId, err := models.ShortenId(tasmotaId)
	if err != nil {
		t.Fatal(err)
	}
	otherId := model.URN_DEVICE_PREFIX + "7c2d9e41-0a8b-4c6d-8e1f-3b5a7d9c1e20"
	noSync := func(old, new model.DeviceWithConnectionState, _ model.SyncAudit[model.DeviceWithConnectionState]) error {
		return nil
	}
	for _, d := range []models.Device{
		{Id: tasmotaId, LocalId: "tamota_DF4842_", Name: "Steckdose Küche", DeviceTypeId: "dt", OwnerId: "owner"},
		{Id: otherId, LocalId: "lid-other", Name: "Lampe", DeviceTypeId: "dt", OwnerId: "owner"},
	} {
		err = m.SetDevice(ctx, model.DeviceWithConnectionState{Device: d}, noSync)
		if err != nil {
			t.Fatal(err)
		}
	}

	hubId := model.URN_HUB_PREFIX + "5e8f2a1b-3c4d-4e5f-8a9b-0c1d2e3f4a5b"
	hubShortId, err := models.ShortenId(hubId)
	if err != nil {
		t.Fatal(err)
	}
	otherHubId := model.URN_HUB_PREFIX + "9a8b7c6d-5e4f-4a3b-8c2d-1e0f9a8b7c6d"
	noHubSync := func(model.HubWithConnectionState, model.SyncAudit[model.HubWithConnectionState]) error { return nil }
	for _, h := range []models.Hub{
		{Id: hubId, Name: "Gateway", DeviceLocalIds: []string{"lid-other", "tamota_DF4842_"}},
		{Id: otherHubId, Name: "Zweites Gateway", DeviceLocalIds: []string{"lid-other"}},
	} {
		err = m.SetHub(ctx, model.HubWithConnectionState{Hub: h}, noHubSync)
		if err != nil {
			t.Fatal(err)
		}
	}

	t.Run("devices", func(t *testing.T) {
		tests := []struct {
			search   string
			ids      []string
			expected []string
		}{
			{search: "DF4842", expected: []string{tasmotaId}},
			{search: "df4842", expected: []string{tasmotaId}},
			{search: "tamota_DF4842_", expected: []string{tasmotaId}},
			{search: "küche", expected: []string{tasmotaId}},
			{search: tasmotaId, expected: []string{tasmotaId}},
			{search: " " + tasmotaShortId + " ", expected: []string{tasmotaId}},
			// ids match exactly, not as substrings: every id shares the prefix
			{search: "device", expected: []string{}},
			{search: "0b0e1a5c", expected: []string{}},
			// the id filter the controller sets from the permissions still applies
			{search: "DF4842", ids: []string{otherId}, expected: []string{}},
			{search: tasmotaId, ids: []string{otherId}, expected: []string{}},
		}
		for _, test := range tests {
			result, total, err := m.ListDevices(ctx, model.DeviceListOptions{Search: test.search, Ids: test.ids}, true)
			if err != nil {
				t.Fatal(err)
			}
			actual := []string{}
			for _, d := range result {
				actual = append(actual, d.Id)
			}
			if !slices.Equal(actual, test.expected) || total != int64(len(test.expected)) {
				t.Errorf("search %q with ids %v: expected %v, got %v (total %v)", test.search, test.ids, test.expected, actual, total)
			}
		}
	})

	t.Run("hubs", func(t *testing.T) {
		tests := []struct {
			search   string
			ids      []string
			expected []string
		}{
			{search: "gateway", expected: []string{hubId, otherHubId}},
			{search: "zweites", expected: []string{otherHubId}},
			// the local ids of the hub's devices are not searched
			{search: "DF4842", expected: []string{}},
			{search: hubId, expected: []string{hubId}},
			{search: hubShortId, expected: []string{hubId}},
			{search: "hub", expected: []string{}},
			{search: "gateway", ids: []string{otherHubId}, expected: []string{otherHubId}},
		}
		for _, test := range tests {
			result, total, err := m.ListHubs(ctx, model.HubListOptions{Search: test.search, Ids: test.ids}, true)
			if err != nil {
				t.Fatal(err)
			}
			actual := []string{}
			for _, h := range result {
				actual = append(actual, h.Id)
			}
			if !slices.Equal(actual, test.expected) || total != int64(len(test.expected)) {
				t.Errorf("search %q with ids %v: expected %v, got %v (total %v)", test.search, test.ids, test.expected, actual, total)
			}
		}
	})
}
