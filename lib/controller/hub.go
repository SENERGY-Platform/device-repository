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

package controller

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"runtime/debug"
	"slices"
	"strings"
	"sync"

	"github.com/SENERGY-Platform/device-repository/v3/lib/model"
	"github.com/SENERGY-Platform/models/go/models"
	"github.com/SENERGY-Platform/permissions-v2/pkg/client"
	"github.com/SENERGY-Platform/service-commons/pkg/jwt"
)

func (this *Controller) ListHubs(ctx context.Context, token string, options model.HubListOptions) (result []models.Hub, err error, errCode int) {
	ids := []string{}
	permissionFlag := options.Permission
	if permissionFlag == models.UnsetPermissionFlag {
		permissionFlag = models.Read
	}
	jwtToken, err := jwt.Parse(token)
	if err != nil {
		return result, err, http.StatusBadRequest
	}
	if options.Ids == nil {
		if jwtToken.IsAdmin() {
			ids = nil //no auth check for admins -> no id filter
		} else {
			ids, err, _ = this.permissionsV2Client.ListAccessibleResourceIdsContext(ctx, token, this.config.HubTopic, client.ListOptions{}, client.Permission(permissionFlag))
			if err != nil {
				return result, err, http.StatusInternalServerError
			}
			if ids == nil {
				//nil would mean "no id filter" for the database: a caller who may read nothing gets nothing
				ids = []string{}
			}
		}
	} else {
		options.Limit = 0
		options.Offset = 0
		idMap, err, _ := this.permissionsV2Client.CheckMultiplePermissionsContext(ctx, token, this.config.HubTopic, options.Ids, client.Permission(permissionFlag))
		if err != nil {
			return result, err, http.StatusInternalServerError
		}
		for id, ok := range idMap {
			if ok {
				ids = append(ids, id)
			}
		}
	}
	options.Ids = ids

	if options.LocalDeviceId != "" && options.OwnerId == "" {
		options.OwnerId = jwtToken.GetUserId()
	}

	ctx, _ = getTimeoutContext(ctx)
	hubs, _, err := this.db.ListHubs(ctx, options, false)
	if err != nil {
		return result, err, http.StatusInternalServerError
	}
	result = []models.Hub{}
	for _, hub := range hubs {
		result = append(result, hub.Hub)
	}
	return result, nil, http.StatusOK
}

func (this *Controller) ListExtendedHubs(ctx context.Context, token string, options model.HubListOptions) (result []models.ExtendedHub, total int64, err error, errCode int) {
	ids := []string{}
	permissionFlag := options.Permission
	if permissionFlag == models.UnsetPermissionFlag {
		permissionFlag = models.Read
	}
	jwtToken, err := jwt.Parse(token)
	if err != nil {
		return result, total, err, http.StatusBadRequest
	}
	if options.Ids == nil {
		if jwtToken.IsAdmin() {
			ids = nil //no auth check for admins -> no id filter
		} else {
			ids, err, _ = this.permissionsV2Client.ListAccessibleResourceIdsContext(ctx, token, this.config.HubTopic, client.ListOptions{}, client.Permission(permissionFlag))
			if err != nil {
				return result, total, err, http.StatusInternalServerError
			}
			if ids == nil {
				//nil would mean "no id filter" for the database: a caller who may read nothing gets nothing
				ids = []string{}
			}
		}
	} else {
		options.Limit = 0
		options.Offset = 0
		idMap, err, _ := this.permissionsV2Client.CheckMultiplePermissionsContext(ctx, token, this.config.HubTopic, options.Ids, client.Permission(permissionFlag))
		if err != nil {
			return result, total, err, http.StatusInternalServerError
		}
		for id, ok := range idMap {
			if ok {
				ids = append(ids, id)
			}
		}
	}
	options.Ids = ids

	if options.LocalDeviceId != "" && options.OwnerId == "" {
		options.OwnerId = jwtToken.GetUserId()
	}

	ctx, _ = getTimeoutContext(ctx)
	hubs, total, err := this.db.ListHubs(ctx, options, true)
	if err != nil {
		return result, total, err, http.StatusInternalServerError
	}
	result = make([]models.ExtendedHub, len(hubs))
	wg := sync.WaitGroup{}
	mux := sync.Mutex{}
	for i, hub := range hubs {
		wg.Add(1)
		go func(h model.HubWithConnectionState, resultIndex int) {
			defer wg.Done()
			extended, temperr := this.extendHub(ctx, token, h)
			mux.Lock()
			defer mux.Unlock()
			err = errors.Join(err, temperr)
			result[resultIndex] = extended
		}(hub, i)
	}
	wg.Wait()
	if err != nil {
		return result, total, err, http.StatusInternalServerError
	}
	return result, total, nil, http.StatusOK
}

func (this *Controller) ReadExtendedHub(ctx context.Context, id string, token string, action model.AuthAction) (result models.ExtendedHub, err error, errCode int) {
	ctx, _ = getTimeoutContext(ctx)
	hub, exists, err := this.db.GetHub(ctx, id)
	if err != nil {
		return result, err, http.StatusInternalServerError
	}
	if !exists {
		return result, errors.New("not found"), http.StatusNotFound
	}
	ok, err, _ := this.permissionsV2Client.CheckPermissionContext(ctx, token, this.config.HubTopic, id, client.Permission(action))
	if err != nil {
		return result, err, http.StatusInternalServerError
	}
	if !ok {
		return result, errors.New("access denied"), http.StatusForbidden
	}
	result, err = this.extendHub(ctx, token, hub)
	if err != nil {
		return result, err, http.StatusInternalServerError
	}
	return result, nil, http.StatusOK
}

func (this *Controller) extendHub(ctx context.Context, token string, hub model.HubWithConnectionState) (models.ExtendedHub, error) {
	jwtToken, err := jwt.Parse(token)
	if err != nil {
		return models.ExtendedHub{}, err
	}
	requestingUser := jwtToken.GetUserId()
	computedPermList, err, _ := this.permissionsV2Client.ListComputedPermissionsContext(ctx, token, this.config.HubTopic, []string{hub.Id})
	if err != nil {
		return models.ExtendedHub{}, err
	}
	if len(computedPermList) == 0 {
		return models.ExtendedHub{}, errors.New("no computation permissions")
	}
	permissions := models.Permissions{
		Read:         computedPermList[0].Read,
		Write:        computedPermList[0].Write,
		Execute:      computedPermList[0].Execute,
		Administrate: computedPermList[0].Administrate,
	}
	return models.ExtendedHub{
		Hub:             hub.Hub,
		ConnectionState: hub.ConnectionState,
		Shared:          requestingUser != hub.OwnerId,
		Permissions:     permissions,
	}, nil
}

func (this *Controller) ReadHub(ctx context.Context, id string, token string, action model.AuthAction) (result models.Hub, err error, errCode int) {
	ctx, _ = getTimeoutContext(ctx)
	hub, exists, err := this.db.GetHub(ctx, id)
	if err != nil {
		return result, err, http.StatusInternalServerError
	}
	if !exists {
		return result, errors.New("not found"), http.StatusNotFound
	}
	ok, err, _ := this.permissionsV2Client.CheckPermissionContext(ctx, token, this.config.HubTopic, id, client.Permission(action))
	if err != nil {
		return result, err, http.StatusInternalServerError
	}
	if !ok {
		return result, errors.New("access denied"), http.StatusForbidden
	}
	return hub.Hub, nil, http.StatusOK
}

func (this *Controller) ListHubDeviceIds(ctx context.Context, id string, token string, action model.AuthAction, asLocalId bool) (result []string, err error, errCode int) {
	ctx, _ = getTimeoutContext(ctx)
	hub, exists, err := this.db.GetHub(ctx, id)
	if err != nil {
		return result, err, http.StatusInternalServerError
	}
	if !exists {
		return result, errors.New("not found"), http.StatusNotFound
	}
	ok, err, _ := this.permissionsV2Client.CheckPermissionContext(ctx, token, this.config.HubTopic, id, client.Permission(action))
	if err != nil {
		return result, err, http.StatusInternalServerError
	}
	if !ok {
		return result, errors.New("access denied"), http.StatusForbidden
	}
	if asLocalId {
		return hub.DeviceLocalIds, nil, http.StatusOK
	} else {
		return hub.DeviceIds, nil, http.StatusOK
	}
}

func (this *Controller) ValidateHub(ctx context.Context, token string, hub models.Hub) (err error, code int) {
	if hub.Id == "" {
		return errors.New("missing hub id"), http.StatusBadRequest
	}
	if hub.Name == "" {
		return errors.New("missing hub name"), http.StatusBadRequest
	}
	if hub.OwnerId == "" {
		return errors.New("missing hub owner_id"), http.StatusBadRequest
	}
	for _, deviceId := range hub.DeviceIds {
		ctx, _ := getTimeoutContext(ctx)
		device, exists, err := this.db.GetDevice(ctx, deviceId)
		if err != nil {
			return err, http.StatusInternalServerError
		}
		if !exists {
			return errors.New("unknown device id: " + deviceId), http.StatusBadRequest
		}
		if device.OwnerId != hub.OwnerId {
			return errors.New("all devices in the hub must have the same owner_id as the hub"), http.StatusBadRequest
		}
	}
	ctx, _ = getTimeoutContext(ctx)
	original, exists, err := this.db.GetHub(ctx, hub.Id)
	if err != nil {
		return err, http.StatusInternalServerError
	}
	if exists {
		if hub.OwnerId != original.OwnerId {
			resource, err, code := this.permissionsV2Client.GetResourceContext(ctx, client.InternalAdminToken, this.config.HubTopic, hub.Id)
			if err != nil {
				return err, code
			}
			admins := []string{}
			for user, perm := range resource.UserPermissions {
				if perm.Administrate {
					admins = append(admins, user)
				}
			}
			if len(admins) == 0 {
				//o admins indicates the requesting user has not the needed admin rights to see other admins
				return errors.New("requesting user must have admin rights to change owner"), http.StatusBadRequest
			}
			//new device owner-id must be existing admin user (ignore for new devices or devices with unchanged owner)
			if !slices.Contains(admins, hub.OwnerId) {
				return errors.New("new owner must have existing user admin rights"), http.StatusBadRequest
			}
		}
	}
	return this.ValidateHubDevices(ctx, hub)
}

func (this *Controller) ValidateHubDevices(ctx context.Context, hub models.Hub) (err error, code int) {
	for _, localId := range hub.DeviceLocalIds {
		//device exists?
		ctx, _ := getTimeoutContext(ctx)
		device, exists, err := this.db.GetDeviceByLocalId(ctx, hub.OwnerId, localId)
		if err != nil {
			return err, http.StatusInternalServerError
		}
		if !exists {
			return errors.New("unknown device local id: " + localId + "for owner " + hub.OwnerId), http.StatusBadRequest
		}
		if !slices.Contains(hub.DeviceIds, device.Id) {
			return fmt.Errorf("missing device.id %s in device_ids (found by device_local_ids %s)", device.Id, localId), http.StatusBadRequest
		}
	}
	for _, id := range hub.DeviceIds {
		//device exists?
		ctx, _ := getTimeoutContext(ctx)
		device, exists, err := this.db.GetDevice(ctx, id)
		if err != nil {
			return err, http.StatusInternalServerError
		}
		if !exists {
			return errors.New("unknown device id: " + id), http.StatusBadRequest
		}
		if !slices.Contains(hub.DeviceIds, device.Id) {
			return fmt.Errorf("missing device.local_id %s in device_local_ids (found by device_ids %s)", device.LocalId, id), http.StatusBadRequest
		}
	}
	if len(hub.DeviceIds) != len(hub.DeviceLocalIds) {
		return errors.New("hub.device_ids length does not match hub.device_local_ids length"), http.StatusBadRequest
	}
	return nil, http.StatusOK
}

func (this *Controller) SetHub(ctx context.Context, token string, hub models.Hub, options model.HubUpdateOptions) (result models.Hub, err error, code int) {
	ctx = this.withAudit(ctx, token)
	hub, err, code = this.completeHub(ctx, token, hub)
	if err != nil {
		return hub, err, code
	}
	if hub.Id == "" {
		hub.GenerateId()
	}
	ctx, _ = getTimeoutContext(ctx)
	old, exists, err := this.db.GetHub(ctx, hub.Id)
	if err != nil {
		return result, err, http.StatusInternalServerError
	}
	jwtToken, err := jwt.Parse(token)
	if err != nil {
		return result, err, http.StatusInternalServerError
	}
	if !exists && hub.OwnerId != "" && hub.OwnerId != jwtToken.GetUserId() {
		return hub, errors.New("new hub must be initialised with the requesting user as owner-id"), http.StatusBadRequest
	}
	if !jwtToken.IsAdmin() && exists {
		ok, err, _ := this.permissionsV2Client.CheckPermissionContext(ctx, token, this.config.HubTopic, hub.Id, client.Write)
		if err != nil {
			return result, err, http.StatusInternalServerError
		}
		if !ok {
			return result, errors.New("access denied"), http.StatusForbidden
		}
	}

	//set device owner-id if none is given
	//prefer existing owner, fallback to requesting user
	if hub.OwnerId == "" {
		hub.OwnerId = old.OwnerId //may be empty for new devices
	}
	if hub.OwnerId == "" {
		hub.OwnerId = jwtToken.GetUserId()
	}

	if exists && old.OwnerId != hub.OwnerId && !jwtToken.IsAdmin() {
		ok, err, _ := this.permissionsV2Client.CheckPermissionContext(ctx, token, this.config.HubTopic, hub.Id, client.Administrate)
		if err != nil {
			return result, err, http.StatusInternalServerError
		}
		if !ok {
			return hub, fmt.Errorf("only admins may set new owner: %w", err), http.StatusBadRequest
		}
	}

	permissions, err, code := this.permissionsV2Client.GetResourceContext(ctx, client.InternalAdminToken, this.config.HubTopic, hub.Id)
	if err != nil && code != http.StatusNotFound {
		this.config.GetLogger().Error("unable to get hub permission resource", "error", err, "code", code, "hubId", hub.Id)
		debug.PrintStack()
		return hub, err, code
	}

	//new device owner-id must be existing admin user (ignore for new devices or devices with unchanged owner)
	if code != http.StatusNotFound && hub.OwnerId != old.OwnerId && !permissions.UserPermissions[hub.OwnerId].Administrate {
		return hub, errors.New("new owner must have existing user admin permissions"), http.StatusBadRequest
	}

	if hub.Attributes == nil {
		hub.Attributes = old.Attributes
	} else if exists && len(options.UpdateOnlySameOriginAttributes) > 0 {
		hub.Attributes = updateSameOriginAttributes(old.Attributes, hub.Attributes, options.UpdateOnlySameOriginAttributes)
	}

	err, code = this.ValidateHub(ctx, token, hub)
	if err != nil {
		return hub, err, code
	}
	err = this.setHub(ctx, model.HubWithConnectionState{
		Hub:             hub,
		ConnectionState: old.ConnectionState,
	})
	if err != nil {
		return hub, err, http.StatusInternalServerError
	}
	return hub, nil, http.StatusOK
}

func (this *Controller) completeHub(ctx context.Context, token string, edit models.Hub) (result models.Hub, err error, code int) {
	result = edit
	if result.DeviceLocalIds == nil {
		result.DeviceLocalIds = []string{}
	}
	if result.DeviceIds == nil {
		result.DeviceIds = []string{}
	}

	if len(edit.DeviceLocalIds) > 0 {
		devices, err, code := this.ListDevices(ctx, token, model.DeviceListOptions{LocalIds: edit.DeviceLocalIds, Owner: edit.OwnerId})
		if err != nil {
			return result, err, code
		}
		if len(devices) != len(edit.DeviceLocalIds) {
			missing := []string{}
			foundLocalIds := []string{}
			for _, d := range devices {
				foundLocalIds = append(foundLocalIds, d.LocalId)
			}
			for _, localId := range edit.DeviceLocalIds {
				if !slices.Contains(foundLocalIds, localId) {
					missing = append(missing, localId)
				}
			}
			return result, fmt.Errorf("not all local device ids found (missing %v)", strings.Join(missing, ",")), http.StatusBadRequest
		}
		for _, device := range devices {
			if !slices.Contains(result.DeviceLocalIds, device.LocalId) {
				result.DeviceLocalIds = append(result.DeviceLocalIds, device.LocalId)
			}
			if !slices.Contains(result.DeviceIds, device.Id) {
				result.DeviceIds = append(result.DeviceIds, device.Id)
			}
		}
	}

	if len(edit.DeviceIds) > 0 {
		devices, err, code := this.ListDevices(ctx, token, model.DeviceListOptions{Ids: edit.DeviceIds})
		if err != nil {
			return result, err, code
		}
		if len(devices) != len(edit.DeviceIds) {
			return result, errors.New("not all device ids found"), http.StatusBadRequest
		}
		for _, device := range devices {
			if !slices.Contains(result.DeviceLocalIds, device.LocalId) {
				result.DeviceLocalIds = append(result.DeviceLocalIds, device.LocalId)
			}
			if !slices.Contains(result.DeviceIds, device.Id) {
				result.DeviceIds = append(result.DeviceIds, device.Id)
			}
		}
	}

	if len(result.DeviceLocalIds) != len(result.DeviceIds) {
		return result, errors.New("DeviceLocalIds DeviceIds count mismatch"), http.StatusBadRequest
	}
	return result, err, code
}

func (this *Controller) setHubSyncHandler(ctx context.Context, hub model.HubWithConnectionState, syncAudit model.SyncAudit[model.HubWithConnectionState]) (err error) {
	//other hubs that lose devices to this one are consequences of this change
	audit := this.auditOrSystem(syncAudit.Audit)
	ctx = this.cascadeContext(ctx, audit)
	err = this.EnsureInitialRights(ctx, this.config.HubTopic, hub.Id, hub.OwnerId)
	if err != nil {
		return err
	}

	//remove devices fom other hubs
	hubIndex := map[string]model.HubWithConnectionState{}
	for _, id := range hub.DeviceIds {
		ctx, _ := getTimeoutContext(ctx)
		hubs, err := this.db.GetHubsByDeviceId(ctx, id)
		if err != nil {
			return err
		}
		for _, otherHub := range hubs {
			if otherHub.Id != hub.Id {
				hubIndex[otherHub.Id] = otherHub
			}
		}
	}
	for _, lid := range hub.DeviceLocalIds {
		for _, otherHub := range hubIndex {
			otherHub.DeviceLocalIds = filter(otherHub.DeviceLocalIds, lid)
			hubIndex[otherHub.Id] = otherHub
		}
	}
	for _, id := range hub.DeviceIds {
		for _, otherHub := range hubIndex {
			otherHub.DeviceIds = filter(otherHub.DeviceIds, id)
			hubIndex[otherHub.Id] = otherHub
		}
	}
	for _, otherHub := range hubIndex {
		err := this.setHub(ctx, otherHub)
		if err != nil {
			return err
		}
	}
	return this.publisher.PublishHub(hub.Hub, audit, previousHub(syncAudit.Previous))
}

func (this *Controller) setHub(ctx context.Context, hub model.HubWithConnectionState) (err error) {
	if hub.Id == "" {
		this.config.GetLogger().Error("received hub without id")
		return nil
	}
	ctx, _ = getTimeoutContext(ctx)
	err = this.db.SetHub(ctx, hub, withContext2(ctx, this.setHubSyncHandler))
	if err != nil {
		return err
	}
	return nil
}

func (this *Controller) DeleteHub(ctx context.Context, token string, id string) (err error, code int) {
	ctx = this.withAudit(ctx, token)
	ctx, _ = getTimeoutContext(ctx)
	_, exists, err := this.db.GetHub(ctx, id)
	if err != nil {
		return err, http.StatusInternalServerError
	}
	if !exists {
		return nil, http.StatusOK
	}
	ok, err, _ := this.permissionsV2Client.CheckPermissionContext(ctx, token, this.config.HubTopic, id, client.Administrate)
	if err != nil {
		return err, http.StatusInternalServerError
	}
	if !ok {
		return errors.New("access denied"), http.StatusForbidden
	}
	err = this.deleteHub(ctx, id)
	if err != nil {
		return err, http.StatusInternalServerError
	}
	return nil, http.StatusOK
}

func (this *Controller) deleteHubSyncHandler(ctx context.Context, hub model.HubWithConnectionState, syncAudit model.SyncAudit[model.HubWithConnectionState]) (err error) {
	err = this.RemoveRights(ctx, this.config.HubTopic, hub.Id)
	if err != nil {
		return err
	}
	return this.publisher.PublishHubDelete(hub.Hub, this.auditOrSystem(syncAudit.Audit))
}

func (this *Controller) deleteHub(ctx context.Context, id string) (err error) {
	ctx, _ = getTimeoutContext(ctx)
	err = this.db.RemoveHub(ctx, id, withContext2(ctx, this.deleteHubSyncHandler))
	if err != nil {
		return err
	}
	return nil
}

func (this *Controller) SetHubConnectionState(ctx context.Context, token string, id string, connected bool) (error, int) {
	jwtToken, err := jwt.Parse(token)
	if err != nil {
		return err, http.StatusBadRequest
	}
	if !jwtToken.IsAdmin() {
		ok, err, _ := this.permissionsV2Client.CheckPermissionContext(ctx, token, this.config.DeviceTopic, id, client.Write)
		if err != nil {
			return err, http.StatusInternalServerError
		}
		if !ok {
			return errors.New("access denied"), http.StatusForbidden
		}
	}
	state := models.ConnectionStateOffline
	if connected {
		state = models.ConnectionStateOnline
	}
	ctx, _ = getTimeoutContext(ctx)
	err = this.db.SetHubConnectionState(ctx, id, state)
	if err != nil {
		return err, http.StatusInternalServerError
	}
	return nil, http.StatusOK
}

func (this *Controller) SetHubConnectionStates(ctx context.Context, token string, states map[string]bool) (error, int) {
	jwtToken, err := jwt.Parse(token)
	if err != nil {
		return err, http.StatusBadRequest
	}
	if len(states) == 0 {
		return nil, http.StatusOK
	}
	if !jwtToken.IsAdmin() {
		res, err, _ := this.permissionsV2Client.CheckMultiplePermissionsContext(ctx,
			token,
			this.config.DeviceTopic,
			slices.Collect(maps.Keys(states)),
			client.Write,
		)
		if err != nil {
			return err, http.StatusInternalServerError
		}
		var denied []string
		for id, ok := range res {
			if !ok {
				denied = append(denied, id)
			}
		}
		if len(denied) > 0 {
			return errors.New(fmt.Sprintf("access denied: %v", denied)), http.StatusForbidden
		}
	}
	convertedStates := make(map[string]string)
	for id, boolSate := range states {
		state := models.ConnectionStateOffline
		if boolSate {
			state = models.ConnectionStateOnline
		}
		convertedStates[id] = state
	}
	ctx, _ = getTimeoutContext(ctx)
	err = this.db.SetHubConnectionStates(ctx, convertedStates)
	if err != nil {
		return err, http.StatusInternalServerError
	}
	return nil, http.StatusOK
}

// DeleteHubs is the batch variant of DeleteHub: the rights of all existing ids are checked before the first one is deleted.
// Unknown ids are ignored.
func (this *Controller) DeleteHubs(ctx context.Context, token string, ids []string) (err error, code int) {
	ctx = this.withAudit(ctx, token)
	ids = removeDuplicates(ids)
	if len(ids) == 0 {
		return nil, http.StatusOK
	}
	ctx, cancel := getBatchTimeoutContext(ctx)
	defer cancel()
	list, _, err := this.db.ListHubs(ctx, model.HubListOptions{Ids: ids, Limit: int64(len(ids))}, false)
	if err != nil {
		return err, http.StatusInternalServerError
	}
	existing := existingIds(list, ids, func(e model.HubWithConnectionState) string { return e.Id })
	if len(existing) == 0 {
		return nil, http.StatusOK
	}
	err, code = this.checkAdministrateForBatchDelete(ctx, token, this.config.HubTopic, existing)
	if err != nil {
		return err, code
	}
	err = this.db.RemoveHubs(ctx, existing, withContext2(ctx, this.deleteHubsSyncHandler))
	if err != nil {
		return err, http.StatusInternalServerError
	}
	return nil, http.StatusOK
}

func (this *Controller) deleteHubsSyncHandler(ctx context.Context, olds []model.HubWithConnectionState, audit *models.AuditInfo) (err error) {
	ids := make([]string, 0, len(olds))
	for _, old := range olds {
		ids = append(ids, old.Id)
	}
	err = this.RemoveRightsOfMany(ctx, this.config.HubTopic, ids)
	if err != nil {
		return err
	}
	hubs := make([]models.Hub, 0, len(olds))
	for _, old := range olds {
		hubs = append(hubs, old.Hub)
	}
	return this.publisher.PublishHubDeletes(hubs, this.auditOrSystem(audit))
}

func previousHub(previous *model.HubWithConnectionState) *models.Hub {
	if previous == nil {
		return nil
	}
	return &previous.Hub
}
