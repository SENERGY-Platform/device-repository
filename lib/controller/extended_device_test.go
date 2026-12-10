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

package controller

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"testing"

	"github.com/SENERGY-Platform/device-repository/v3/lib/model"
	"github.com/SENERGY-Platform/models/go/models"
	"github.com/SENERGY-Platform/permissions-v2/pkg/client"
)

// extendedDeviceTestDeviceType carries content variables in the stored pre-migration shape: AspectId set, AspectIds
// empty, also in sub content variables. The last output variable carries only AspectIds, unsorted.
func extendedDeviceTestDeviceType(id string) models.DeviceType {
	legacy := func(name string, aspect string, subs ...models.ContentVariable) models.ContentVariable {
		return models.ContentVariable{Id: id + "_" + name, Name: name, AspectId: aspect, SubContentVariables: subs}
	}
	service := func(name string) models.Service {
		return models.Service{
			Id:   id + "_" + name,
			Name: name,
			Inputs: []models.Content{{Id: name + "_in", ContentVariable: legacy(name+"_in", "aspect-in",
				legacy(name+"_in_sub1", "aspect-sub1"),
				legacy(name+"_in_sub2", "aspect-sub2", legacy(name+"_in_sub2_sub", "aspect-subsub")),
			)}},
			Outputs: []models.Content{{Id: name + "_out", ContentVariable: legacy(name+"_out", "",
				legacy(name+"_out_sub", "aspect-out-sub"),
				models.ContentVariable{Id: id + "_" + name + "_out_multi", Name: "multi", AspectIds: []string{"aspect-z", "aspect-b"}},
			)}},
		}
	}
	return models.DeviceType{Id: id, Name: id, Services: []models.Service{service("s1"), service("s2")}}
}

// expectNormalizedExtendedDeviceType checks that both aspect fields of every content variable are consistent.
func expectNormalizedExtendedDeviceType(t *testing.T, dt *models.DeviceType) {
	t.Helper()
	if dt == nil {
		t.Fatal("missing device type in extended device")
	}
	if len(dt.Services) != 2 {
		t.Fatalf("unexpected services: %#v", dt.Services)
	}
	expected := map[string][]string{
		"aspect-in":      {"aspect-in"},
		"aspect-sub1":    {"aspect-sub1"},
		"aspect-sub2":    {"aspect-sub2"},
		"aspect-subsub":  {"aspect-subsub"},
		"aspect-out-sub": {"aspect-out-sub"},
		"aspect-b":       {"aspect-z", "aspect-b"},
		"":               nil,
	}
	forEachDeviceTypeContentVariable(dt, func(variable *models.ContentVariable) {
		want, ok := expected[variable.AspectId]
		if !ok {
			t.Errorf("%v: unexpected aspect_id %q", variable.Id, variable.AspectId)
			return
		}
		if !slices.Equal(variable.AspectIds, want) {
			t.Errorf("%v: expected aspect_ids %v, got %v", variable.Id, want, variable.AspectIds)
		}
	})
}

func extendedDeviceTestSetDevice(t *testing.T, ctrl *Controller, permClient client.Client, id string, deviceTypeId string) {
	t.Helper()
	err := ctrl.db.SetDevice(context.Background(), model.DeviceWithConnectionState{Device: models.Device{Id: id, LocalId: id, Name: id, OwnerId: graphTestUserId, DeviceTypeId: deviceTypeId}}, func(old, new model.DeviceWithConnectionState, _ model.SyncAudit[model.DeviceWithConnectionState]) error {
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	permissions := client.ResourcePermissions{UserPermissions: map[string]client.PermissionsMap{
		graphTestUserId: {Read: true, Write: true, Execute: true, Administrate: true},
	}}
	if _, err, _ = permClient.SetPermission(client.InternalAdminToken, "devices", id, permissions); err != nil {
		t.Fatal(err)
	}
}

// TestListExtendedDevicesFullDtSharedDeviceType lists many devices of one device type with fullDt. The devices are
// extended concurrently from one shared device type, which must not be written to during that phase (run with -race).
func TestListExtendedDevicesFullDtSharedDeviceType(t *testing.T) {
	ctrl, permClient, _ := newThingTestController(t)
	ctx := context.Background()
	if err := ctrl.db.SetDeviceType(ctx, extendedDeviceTestDeviceType("dt1"), nil); err != nil {
		t.Fatal(err)
	}
	if err := ctrl.db.SetDeviceType(ctx, extendedDeviceTestDeviceType("dt2"), nil); err != nil {
		t.Fatal(err)
	}
	const count = 32
	for i := range count {
		dtId := "dt1"
		if i%4 == 0 {
			dtId = "dt2"
		}
		extendedDeviceTestSetDevice(t, ctrl, permClient, "d"+strconv.Itoa(i), dtId)
	}

	result, _, err, code := ctrl.ListExtendedDevices(ctx, graphTestUserJwt, model.ExtendedDeviceListOptions{Limit: 100, FullDt: true})
	expectCode(t, err, code, http.StatusOK)
	if len(result) != count {
		t.Fatalf("expected %v devices, got %v", count, len(result))
	}
	for _, device := range result {
		if device.DeviceTypeName != device.DeviceTypeId {
			t.Errorf("%v: expected device type name %q, got %q", device.Id, device.DeviceTypeId, device.DeviceTypeName)
		}
		expectNormalizedExtendedDeviceType(t, device.DeviceType)
	}
}

// TestReadExtendedDeviceFullDtIsNormalized pins the single-device reads, which pass their device type to extendDevice
// themselves and must normalize it before.
func TestReadExtendedDeviceFullDtIsNormalized(t *testing.T) {
	ctrl, permClient, _ := newThingTestController(t)
	ctx := context.Background()
	if err := ctrl.db.SetDeviceType(ctx, extendedDeviceTestDeviceType("dt1"), nil); err != nil {
		t.Fatal(err)
	}
	extendedDeviceTestSetDevice(t, ctrl, permClient, "d1", "dt1")

	byId, err, code := ctrl.ReadExtendedDevice(ctx, "d1", graphTestUserJwt, models.Read, true)
	expectCode(t, err, code, http.StatusOK)
	expectNormalizedExtendedDeviceType(t, byId.DeviceType)

	byLocalId, err, code := ctrl.ReadExtendedDeviceByLocalId(ctx, graphTestUserId, "d1", graphTestUserJwt, models.Read, true)
	expectCode(t, err, code, http.StatusOK)
	expectNormalizedExtendedDeviceType(t, byLocalId.DeviceType)

	withoutDt, err, code := ctrl.ReadExtendedDevice(ctx, "d1", graphTestUserJwt, models.Read, false)
	expectCode(t, err, code, http.StatusOK)
	if withoutDt.DeviceType != nil || withoutDt.DeviceTypeName != "dt1" {
		t.Errorf("without fullDt expected only the device type name, got %q %#v", withoutDt.DeviceTypeName, withoutDt.DeviceType)
	}
}
