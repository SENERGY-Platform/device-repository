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

	"github.com/SENERGY-Platform/device-repository/v3/lib/model"
	"github.com/SENERGY-Platform/models/go/models"
	"github.com/SENERGY-Platform/permissions-v2/pkg/client"
	"github.com/SENERGY-Platform/service-commons/pkg/jwt"
	"github.com/SENERGY-Platform/service-commons/pkg/util"
)

const FilterDevicesOfGroupByAccess = true

// checkPermissionsChunkSize limits the device ids per permissions-v2 check; 100 ids keep the URL below 8 KB
const checkPermissionsChunkSize = 100

func (this *Controller) ListDeviceGroups(ctx context.Context, token string, options model.DeviceGroupListOptions) (result []models.DeviceGroup, total int64, err error, errCode int) {
	setFilterCriteriaAspectIds(options.Criteria)
	ids := []string{}
	permissionFlag := options.Permission
	if permissionFlag == models.UnsetPermissionFlag {
		permissionFlag = models.Read
	}
	jwtToken, err := jwt.Parse(token)
	if err != nil {
		return result, total, err, http.StatusBadRequest
	}

	//check permissions
	if options.Ids == nil {
		if jwtToken.IsAdmin() {
			ids = nil //no auth check for admins -> no id filter
		} else {
			ids, err, _ = this.permissionsV2Client.ListAccessibleResourceIdsContext(ctx, token, this.config.DeviceGroupTopic, client.ListOptions{}, client.Permission(permissionFlag))
			if err != nil {
				return result, total, err, http.StatusInternalServerError
			}
			if len(ids) == 0 {
				ids = []string{}
			}
		}
	} else {
		options.Limit = 0
		options.Offset = 0
		idMap, err, _ := this.permissionsV2Client.CheckMultiplePermissionsContext(ctx, token, this.config.DeviceGroupTopic, options.Ids, client.Permission(permissionFlag))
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

	ctx, _ = getTimeoutContext(ctx)
	result, total, err = this.db.ListDeviceGroups(ctx, options)
	if err != nil {
		return result, total, err, http.StatusInternalServerError
	}
	setDeviceGroupCriteriaAspectIdsOnReadList(result)

	if options.FilterGenericDuplicateCriteria {
		for i, group := range result {
			group, err = DeviceGroupFilterGenericDuplicateCriteria(group, this.db)
			if err != nil {
				return result, total, err, http.StatusInternalServerError
			}
			result[i] = group
		}

	}

	if FilterDevicesOfGroupByAccess {
		result, err, errCode = this.filterDevicesOfGroupsByAccess(ctx, token, result)
		if err != nil {
			return result, total, err, errCode
		}
	}
	return result, total, nil, http.StatusOK
}

func (this *Controller) ReadDeviceGroup(ctx context.Context, id string, token string, filterGenericDuplicateCriteria bool) (result models.DeviceGroup, err error, errCode int) {
	ctx, _ = getTimeoutContext(ctx)
	result, exists, err := this.db.GetDeviceGroup(ctx, id)
	if err != nil {
		return result, err, http.StatusInternalServerError
	}
	if !exists {
		return result, errors.New("not found"), http.StatusNotFound
	}
	setDeviceGroupCriteriaAspectIdsOnRead(&result)
	ok, err, _ := this.permissionsV2Client.CheckPermissionContext(ctx, token, this.config.DeviceGroupTopic, id, client.Read)
	if err != nil {
		result = models.DeviceGroup{}
		return result, err, http.StatusInternalServerError
	}
	if !ok {
		result = models.DeviceGroup{}
		return result, errors.New("access denied"), http.StatusForbidden
	}

	//ref https://bitnify.atlassian.net/browse/SNRGY-3027
	if filterGenericDuplicateCriteria {
		result, err = DeviceGroupFilterGenericDuplicateCriteria(result, this.db)
		if err != nil {
			result = models.DeviceGroup{}
			return result, err, http.StatusInternalServerError
		}
	}

	if FilterDevicesOfGroupByAccess {
		return this.FilterDevicesOfGroupByAccess(ctx, token, result)
	} else {
		return result, nil, http.StatusOK
	}
}

func (this *Controller) FilterDevicesOfGroupByAccess(ctx context.Context, token string, group models.DeviceGroup) (result models.DeviceGroup, err error, code int) {
	groups, err, code := this.filterDevicesOfGroupsByAccess(ctx, token, []models.DeviceGroup{group})
	if err != nil {
		return result, err, code
	}
	return groups[0], nil, http.StatusOK
}

// filterDevicesOfGroupsByAccess removes the devices from the groups, on which the user has no execute right.
// The rights of all devices of all groups are checked with a single request.
// The given slice and its groups are not modified.
func (this *Controller) filterDevicesOfGroupsByAccess(ctx context.Context, token string, groups []models.DeviceGroup) (result []models.DeviceGroup, err error, code int) {
	seen := map[string]bool{}
	deviceIds := []string{}
	for _, group := range groups {
		for _, id := range group.DeviceIds {
			if !seen[id] {
				seen[id] = true
				deviceIds = append(deviceIds, id)
			}
		}
	}
	if len(deviceIds) == 0 {
		return groups, nil, http.StatusOK
	}
	// the ids travel in the query of a GET request; a page of a list can hold thousands of them
	access := map[string]bool{}
	for chunk := range slices.Chunk(deviceIds, checkPermissionsChunkSize) {
		chunkAccess, err, _ := this.permissionsV2Client.CheckMultiplePermissionsContext(ctx, token, this.config.DeviceTopic, chunk, client.Execute)
		if err != nil {
			return result, err, http.StatusInternalServerError
		}
		maps.Copy(access, chunkAccess)
	}

	result = make([]models.DeviceGroup, len(groups))
	for i, group := range groups {
		result[i] = group
		if len(group.DeviceIds) == 0 {
			continue
		}
		result[i].DeviceIds = []string{}
		for _, id := range group.DeviceIds {
			if access[id] {
				result[i].DeviceIds = append(result[i].DeviceIds, id)
			} else {
				this.config.GetLogger().Debug("filtered " + id + " from result, because user lost execution access to the device")
			}
		}
	}
	return result, nil, http.StatusOK
}

func (this *Controller) checkAccessToDevicesOfGroup(ctx context.Context, token string, group models.DeviceGroup) (err error, code int) {
	if len(group.DeviceIds) == 0 {
		return nil, http.StatusOK
	}
	access, err, _ := this.permissionsV2Client.CheckMultiplePermissionsContext(ctx, token, this.config.DeviceTopic, group.DeviceIds, client.Execute)
	if err != nil {
		return err, http.StatusInternalServerError
	}
	//looping one element of group.Devices is enough because ValidateDeviceGroup() ensures that every used device is referenced in each group.Devices element
	for _, id := range group.DeviceIds {
		if !access[id] {
			return errors.New("no execution access to device " + id), http.StatusBadRequest
		}
	}
	return nil, http.StatusOK
}

func (this *Controller) ValidateDeviceGroup(ctx context.Context, token string, group models.DeviceGroup) (err error, code int) {
	if group.Id == "" {
		return errors.New("missing device-group id"), http.StatusBadRequest
	}
	if group.Name == "" {
		return errors.New("missing device-group name"), http.StatusBadRequest
	}
	ctx, _ = getTimeoutContext(ctx)
	old, exists, err := this.db.GetDeviceGroup(ctx, group.Id)
	if err != nil {
		return err, http.StatusInternalServerError
	}
	if !exists && group.AutoGeneratedByDevice != "" {
		return errors.New("manually created device groups may not fill auto_generated_by_device"), http.StatusBadRequest
	}
	if exists && old.AutoGeneratedByDevice != group.AutoGeneratedByDevice {
		return fmt.Errorf("user may not change auto_generated_by_device (from '%v' to '%v')", old.AutoGeneratedByDevice, group.AutoGeneratedByDevice), http.StatusBadRequest
	}
	err, code = this.checkAccessToDevicesOfGroup(ctx, token, group)
	if err != nil {
		return err, code
	}
	return this.ValidateDeviceGroupSelection(ctx, group.Criteria, group.DeviceIds)
}

func (this *Controller) ValidateDeviceGroupSelection(ctx context.Context, criteria []models.DeviceGroupFilterCriteria, devices []string) (error, int) {
	setDeviceGroupFilterCriteriaAspectIds(criteria)
	deviceCache := map[string]models.Device{}
	deviceTypeCache := map[string]models.DeviceType{}
	deviceUsageCount := map[string]int{}
	for _, c := range criteria {
		deviceUsedInMapping := map[string]bool{}
		for _, deviceId := range devices {
			if deviceUsedInMapping[deviceId] {
				return errors.New("multiple uses of device-id " + deviceId + " for the same filter-criteria"), http.StatusBadRequest
			}
			deviceUsedInMapping[deviceId] = true
			deviceUsageCount[deviceId] = deviceUsageCount[deviceId] + 1
			err, code := this.selectionMatchesCriteria(ctx, &deviceCache, &deviceTypeCache, c, deviceId)
			if err != nil {
				return err, code
			}
		}
	}
	return nil, http.StatusOK
}

type AspectNodeProvider interface {
	ListAspectNodesByIdList(ctx context.Context, ids []string) ([]models.AspectNode, error)
}

// DeviceGroupFilterGenericDuplicateCriteria removes criteria without aspect, that are already present with an aspect
// ref: https://bitnify.atlassian.net/browse/SNRGY-3027
func DeviceGroupFilterGenericDuplicateCriteria(dg models.DeviceGroup, aspectNodeProvider AspectNodeProvider) (result models.DeviceGroup, err error) {
	result = dg
	//exported and callable with a device-group that never passed a controller read, so the
	//aspects are folded here as well; on a copy, to leave the argument untouched
	result.Criteria = slices.Clone(dg.Criteria)
	setDeviceGroupFilterCriteriaAspectIds(result.Criteria)

	//get used aspect ids
	aspectIds := []string{}
	for _, criteria := range result.Criteria {
		for _, aspectId := range criteria.AspectIds {
			if !slices.Contains(aspectIds, aspectId) {
				aspectIds = append(aspectIds, aspectId)
			}
		}
	}

	//get used aspect nodes
	aspectNodes, err := aspectNodeProvider.ListAspectNodesByIdList(context.Background(), aspectIds)
	if err != nil {
		return result, err
	}

	//prepare index of descendents of aspects
	descendents := map[string][]string{}
	for _, aspect := range aspectNodes {
		descendents[aspect.Id] = append(descendents[aspect.Id], aspect.DescendentIds...)
	}

	//function to check if every candidate aspect is descendent of a criteria aspect
	candidateUsesDescendentAspect := func(criteria models.DeviceGroupFilterCriteria, candidate models.DeviceGroupFilterCriteria) bool {
		if len(criteria.AspectIds) == 0 {
			return len(candidate.AspectIds) > 0
		}
		if len(candidate.AspectIds) == 0 {
			return false
		}
		if models.AspectIdsShort("", criteria.AspectIds) == models.AspectIdsShort("", candidate.AspectIds) {
			return false
		}
		for _, candidateAspect := range candidate.AspectIds {
			isDescendent := slices.ContainsFunc(criteria.AspectIds, func(criteriaAspect string) bool {
				return slices.Contains(descendents[criteriaAspect], candidateAspect)
			})
			if !isDescendent {
				return false
			}
		}
		return true
	}

	//function to check if the candidate is a more specialized variant of criteria
	isDuplicateCriteriaWithDescendentAspect := func(criteria models.DeviceGroupFilterCriteria, candidate models.DeviceGroupFilterCriteria) bool {
		return candidateUsesDescendentAspect(criteria, candidate) &&
			candidate.FunctionId == criteria.FunctionId &&
			candidate.DeviceClassId == criteria.DeviceClassId &&
			candidate.Interaction == criteria.Interaction
	}

	//filter criteria where more specialized variants exist
	newCriteriaList := []models.DeviceGroupFilterCriteria{}
	for _, criteria := range result.Criteria {
		duplicateWithAspectExists := slices.ContainsFunc(result.Criteria, func(element models.DeviceGroupFilterCriteria) bool {
			return isDuplicateCriteriaWithDescendentAspect(criteria, element)
		})
		if !duplicateWithAspectExists {
			newCriteriaList = append(newCriteriaList, criteria)
			continue
		}
	}
	result.Criteria = newCriteriaList
	result.SetShortCriteria()
	return result, nil
}

func (this *Controller) selectionMatchesCriteria(ctx context.Context,
	dcache *map[string]models.Device,
	dtcache *map[string]models.DeviceType,
	criteria models.DeviceGroupFilterCriteria,
	deviceId string) (err error, code int) {

	ctx, _ = getTimeoutContext(ctx)

	aspectNodes := []models.AspectNode{}
	for _, aspectId := range criteria.AspectIds {
		aspectNode, exists, err := this.db.GetAspectNode(ctx, aspectId)
		if err != nil {
			return err, http.StatusInternalServerError
		}
		if !exists {
			return errors.New("unknown aspect-node-id: " + aspectId), http.StatusBadRequest
		}
		aspectNodes = append(aspectNodes, aspectNode)
	}

	device, ok := (*dcache)[deviceId]
	if !ok {
		temp, err, code := this.readDevice(ctx, deviceId, true)
		if err != nil {
			return fmt.Errorf("unable to read device %v: %w", deviceId, err), code
		}
		device = temp.Device
		(*dcache)[deviceId] = device
	}

	deviceType, ok := (*dtcache)[device.DeviceTypeId]
	if !ok {
		deviceType, err, code = this.readDeviceType(ctx, device.DeviceTypeId)
		if err != nil {
			return fmt.Errorf("unable to read device-type %v: %w", device.DeviceTypeId, err), code
		}
		(*dtcache)[device.DeviceTypeId] = deviceType
	}

	deviceClassMatches := criteria.DeviceClassId == "" || criteria.DeviceClassId == deviceType.DeviceClassId
	if !deviceClassMatches {
		return errors.New("device " + deviceId + " does not match device-class of filter-criteria"), http.StatusBadRequest
	}

	serviceMatches := false
	for _, service := range deviceType.Services {
		interactionMatches := service.Interaction == criteria.Interaction
		if service.Interaction == models.EVENT_AND_REQUEST {
			interactionMatches = true
		}
		contentMatches := false
		for _, content := range service.Inputs {
			if contentVariableContainsCriteria(content.ContentVariable, criteria, aspectNodes) {
				contentMatches = true
				break
			}
		}
		for _, content := range service.Outputs {
			if contentVariableContainsCriteria(content.ContentVariable, criteria, aspectNodes) {
				contentMatches = true
				break
			}
		}
		if interactionMatches && contentMatches {
			serviceMatches = true
			break
		}
	}
	if !serviceMatches {
		return errors.New("no service of the device " + deviceId + " matches filter-criteria"), http.StatusBadRequest
	}
	return nil, http.StatusOK
}

// variableAspectsContainCriteria checks the aspects of a criteria against one content
// variable. Every aspect of the criteria has to be matched by the variable, either exactly
// or by a descendant of it.
func variableAspectsContainCriteria(variable models.ContentVariable, aspectNodes []models.AspectNode) bool {
	for _, aspectNode := range aspectNodes {
		matched := false
		for _, aspectId := range variable.AspectIds {
			if aspectId == aspectNode.Id || listContains(aspectNode.DescendentIds, aspectId) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	return true
}

func contentVariableContainsCriteria(variable models.ContentVariable, criteria models.DeviceGroupFilterCriteria, aspectNodes []models.AspectNode) bool {
	if variable.FunctionId == criteria.FunctionId && variableAspectsContainCriteria(variable, aspectNodes) {
		return true
	}
	for _, sub := range variable.SubContentVariables {
		if contentVariableContainsCriteria(sub, criteria, aspectNodes) {
			return true
		}
	}
	return false
}

func listContains(list []string, search string) bool {
	for _, element := range list {
		if element == search {
			return true
		}
	}
	return false
}

func (this *Controller) ValidateDeviceGroupDelete(ctx context.Context, token string, id string) (err error, code int) {
	ctx, _ = getTimeoutContext(ctx)
	dg, exists, err := this.db.GetDeviceGroup(ctx, id)
	if err != nil {
		return err, http.StatusInternalServerError
	}
	if exists {
		ok, err, _ := this.permissionsV2Client.CheckPermissionContext(ctx, token, this.config.DeviceGroupTopic, id, client.Administrate)
		if err != nil {
			return err, http.StatusInternalServerError
		}
		if !ok {
			return errors.New("access denied"), http.StatusForbidden
		}
	}
	if exists {
		return validateDeviceGroupNotGenerated(dg)
	}
	return nil, http.StatusOK
}

// validateDeviceGroupNotGenerated is the precondition of ValidateDeviceGroupDelete that does not need the token
func validateDeviceGroupNotGenerated(dg models.DeviceGroup) (error, int) {
	if dg.AutoGeneratedByDevice != "" {
		return errors.New("device-group is auto generated by device " + dg.AutoGeneratedByDevice), http.StatusBadRequest
	}
	return nil, http.StatusOK
}

func (this *Controller) SetDeviceGroup(ctx context.Context, token string, dg models.DeviceGroup) (result models.DeviceGroup, err error, errCode int) {
	ctx = this.withAudit(ctx, token)
	jwtToken, err := jwt.Parse(token)
	if err != nil {
		return result, err, http.StatusInternalServerError
	}

	dg.GenerateId()
	SetDeviceGroupCriteriaAspectIdsOnWrite(&dg)
	dg.SetShortCriteria()
	if !this.config.DisableStrictValidationForTesting {
		dg.DeviceIds, err = this.filterInvalidDeviceIds(ctx, token, dg.DeviceIds, "r")
		if err != nil {
			return dg, err, http.StatusInternalServerError
		}
	}

	ctx, _ = getTimeoutContext(ctx)
	old, exists, err := this.db.GetDeviceGroup(ctx, dg.Id)
	if err != nil {
		return dg, err, http.StatusInternalServerError
	}

	if exists && !jwtToken.IsAdmin() && !this.config.DisableStrictValidationForTesting {
		ok, err, code := this.permissionsV2Client.CheckPermissionContext(ctx, token, this.config.DeviceGroupTopic, dg.Id, client.Write)
		if err != nil {
			debug.PrintStack()
			return dg, err, code
		}
		if !ok {
			return dg, errors.New("access denied"), http.StatusForbidden
		}
	}

	if dg.AutoGeneratedByDevice == "" && exists {
		dg.AutoGeneratedByDevice = old.AutoGeneratedByDevice
	}

	if !this.config.DisableStrictValidationForTesting {
		err, code := this.ValidateDeviceGroup(ctx, token, dg)
		if err != nil {
			debug.PrintStack()
			return dg, err, code
		}
	}

	err = this.setDeviceGroup(ctx, dg, jwtToken.GetUserId())
	if err != nil {
		debug.PrintStack()
		return dg, err, http.StatusInternalServerError
	}

	return dg, nil, http.StatusOK
}

func (this *Controller) filterInvalidDeviceIds(ctx context.Context, token string, ids []string, rights string) (result []string, err error) {
	deviceIsAccessible, err, _ := this.permissionCheckForDeviceList(ctx, token, ids, rights)
	if err != nil {
		return result, err
	}
	result = []string{}
	for _, id := range ids {
		if deviceIsAccessible[id] {
			result = append(result, id)
		} else {
			this.config.GetLogger().Warn("remove device from device-group because its inaccessible", "id", id)
		}
	}
	return result, nil
}

func (this *Controller) permissionCheckForDeviceList(ctx context.Context, token string, ids []string, rights string) (result map[string]bool, err error, code int) {
	ids = append(ids, removeIdModifiers(ids)...)
	ids = removeDuplicates(ids)
	permissions, err := permissionListFromString(rights)
	if err != nil {
		return result, err, http.StatusInternalServerError
	}
	return this.permissionsV2Client.CheckMultiplePermissionsContext(ctx, token, this.config.DeviceTopic, ids, permissions...)
}

func permissionListFromString(str string) (result client.PermissionList, err error) {
	for _, p := range str {
		switch client.Permission(p) {
		case client.Read, client.Write, client.Execute, client.Administrate:
			result = append(result, client.Permission(p))
		default:
			return result, fmt.Errorf("unknown permission '%v'", p)
		}
	}
	return result, nil
}

func (this *Controller) setDeviceGroupSyncHandler(ctx context.Context, dg models.DeviceGroup, user string, syncAudit model.SyncAudit[models.DeviceGroup]) error {
	if user != "" {
		err := this.EnsureInitialRights(ctx, this.config.DeviceGroupTopic, dg.Id, user)
		if err != nil {
			return err
		}
	}
	return this.publisher.PublishDeviceGroup(dg, this.auditOrSystem(syncAudit.Audit), syncAudit.Previous)
}

func (this *Controller) setDeviceGroup(ctx context.Context, deviceGroup models.DeviceGroup, owner string) (err error) {
	ctx, _ = getTimeoutContext(ctx)
	return this.db.SetDeviceGroup(ctx, deviceGroup, withContext3(ctx, this.setDeviceGroupSyncHandler), owner)
}

func (this *Controller) DeleteDeviceGroup(ctx context.Context, token string, id string) (err error, code int) {
	ctx = this.withAudit(ctx, token)
	err = preventIdModifier(id)
	if err != nil {
		return err, http.StatusBadRequest
	}
	ctx, _ = getTimeoutContext(ctx)
	_, exists, err := this.db.GetDeviceGroup(ctx, id)
	if err != nil {
		return err, http.StatusInternalServerError
	}
	if !exists {
		return nil, http.StatusOK
	}
	ok, err, code := this.permissionsV2Client.CheckPermissionContext(ctx, token, this.config.DeviceGroupTopic, id, client.Administrate)
	if err != nil {
		return err, code
	}
	if !ok {
		return errors.New("access denied"), http.StatusForbidden
	}

	err, code = this.ValidateDeviceGroupDelete(ctx, token, id)
	if err != nil {
		return err, code
	}

	err = this.deleteDeviceGroup(ctx, id)
	if err != nil {
		return err, http.StatusInternalServerError
	}
	return nil, http.StatusOK
}

func (this *Controller) deleteDeviceGroupSyncHandler(ctx context.Context, dg models.DeviceGroup, syncAudit model.SyncAudit[models.DeviceGroup]) (err error) {
	err = this.RemoveRights(ctx, this.config.DeviceGroupTopic, dg.Id)
	if err != nil {
		return err
	}
	return this.publisher.PublishDeviceGroupDelete(dg, this.auditOrSystem(syncAudit.Audit))
}

func (this *Controller) deleteDeviceGroup(ctx context.Context, id string) error {
	ctx, _ = getTimeoutContext(ctx)
	err := this.db.RemoveDeviceGroup(ctx, id, withContext2(ctx, this.deleteDeviceGroupSyncHandler))
	if err != nil {
		return err
	}
	return nil
}

func (this *Controller) UpdateDeviceGroupCriteria(ctx context.Context, dg models.DeviceGroup) (err error) {
	user, exists, err := this.db.GetDeviceGroupSyncUser(context.WithoutCancel(ctx), dg.Id)
	if err != nil {
		return err
	}
	if !exists {
		this.config.GetLogger().Warn("tried to update unknown device-group criteria")
		return nil
	}
	dg, err = this.withCurrentDeviceGroupCriteria(ctx, dg)
	if err != nil {
		return err
	}
	return this.setDeviceGroup(ctx, dg, user)
}

func (this *Controller) withCurrentDeviceGroupCriteria(ctx context.Context, dg models.DeviceGroup) (result models.DeviceGroup, err error) {
	dg.Criteria, err, _ = this.GetDeviceGroupCriteria(ctx, dg.DeviceIds)
	if err != nil {
		return dg, err
	}
	slices.SortFunc(dg.Criteria, func(a, b models.DeviceGroupFilterCriteria) int {
		return strings.Compare(a.Short(), b.Short())
	})
	dg.SetShortCriteria()
	return dg, nil
}

// RecomputeDeviceGroupCriteria rebuilds the criteria of the device-groups with the given ids,
// or of every device-group if ids is nil, from the current device-types of their devices.
// A device-type write already does this for the groups that contain one of its devices; this
// is the manual trigger for criteria that went stale without such a write (ref SNRGY-4861).
// It runs in the background because the generated groups alone are one per device, and
// answers with 202 once started. Progress and result are only logged.
func (this *Controller) RecomputeDeviceGroupCriteria(ctx context.Context, token string, ids []string) (err error, code int) {
	ctx = this.withAudit(ctx, token)
	jwtToken, err := jwt.Parse(token)
	if err != nil {
		return err, http.StatusBadRequest
	}
	if !jwtToken.IsAdmin() {
		return errors.New("only admins may recompute device-group criteria"), http.StatusForbidden
	}
	//guards this instance only; a second instance would do the same writes once more, which
	//is harmless because a run writes nothing that is already current
	if !this.deviceGroupCriteriaRecomputeRunning.CompareAndSwap(false, true) {
		return errors.New("a recompute of device-group criteria is already running"), http.StatusConflict
	}
	go func() {
		defer this.deviceGroupCriteriaRecomputeRunning.Store(false)
		this.recomputeDeviceGroupCriteria(ctx, ids)
	}()
	return nil, http.StatusAccepted
}

func (this *Controller) recomputeDeviceGroupCriteria(ctx context.Context, ids []string) {
	logger := this.config.GetLogger()
	logger.Info("start device-group criteria recompute", "ids", ids)
	checked, updated, failed := 0, 0, 0
	for dg, err := range util.IterBatch(500, func(limit int64, offset int64) ([]models.DeviceGroup, error) {
		ctx, cancel := getTimeoutContext(ctx)
		defer cancel()
		list, _, err := this.db.ListDeviceGroups(ctx, model.DeviceGroupListOptions{
			Ids:    ids,
			Limit:  limit,
			Offset: offset,
			SortBy: "id.asc",
		})
		return list, err
	}) {
		if err != nil {
			logger.Error("unable to list device-groups for criteria recompute", "error", err, "checked", checked, "updated", updated, "failed", failed)
			return
		}
		checked++
		changed, err := this.recomputeCriteriaOfDeviceGroup(ctx, dg)
		if err != nil {
			failed++
			logger.Warn("unable to recompute device-group criteria", "error", err, "deviceGroupId", dg.Id)
			continue
		}
		if changed {
			updated++
		}
	}
	if failed > 0 {
		logger.Error("device-group criteria recompute finished with failures", "checked", checked, "updated", updated, "failed", failed)
		return
	}
	logger.Info("device-group criteria recompute finished", "checked", checked, "updated", updated)
}

// recomputeCriteriaOfDeviceGroup writes the group only if its criteria changed, so a repeated
// run publishes nothing for the groups an earlier one already brought up to date.
func (this *Controller) recomputeCriteriaOfDeviceGroup(ctx context.Context, dg models.DeviceGroup) (changed bool, err error) {
	user, exists, err := this.db.GetDeviceGroupSyncUser(context.WithoutCancel(ctx), dg.Id)
	if err != nil {
		return false, err
	}
	if !exists {
		return false, nil
	}
	current, err := this.withCurrentDeviceGroupCriteria(ctx, dg)
	if err != nil {
		return false, err
	}
	if slices.Equal(sortedCriteriaShorts(dg.Criteria), current.CriteriaShort) && slices.Equal(slices.Sorted(slices.Values(dg.CriteriaShort)), current.CriteriaShort) {
		return false, nil
	}
	return true, this.setDeviceGroup(ctx, current, user)
}

func sortedCriteriaShorts(criteria []models.DeviceGroupFilterCriteria) []string {
	result := make([]string, len(criteria))
	for i, c := range criteria {
		result[i] = c.Short()
	}
	slices.Sort(result)
	return result
}

// DeleteDeviceGroups is the batch variant of DeleteDeviceGroup: the rights of all existing ids are checked before the first one is deleted.
// Unknown ids are ignored.
func (this *Controller) DeleteDeviceGroups(ctx context.Context, token string, ids []string) (err error, code int) {
	ctx = this.withAudit(ctx, token)
	ids = removeDuplicates(ids)
	if len(ids) == 0 {
		return nil, http.StatusOK
	}
	for _, id := range ids {
		err = preventIdModifier(id)
		if err != nil {
			return err, http.StatusBadRequest
		}
	}
	ctx, cancel := getBatchTimeoutContext(ctx)
	defer cancel()
	list, _, err := this.db.ListDeviceGroups(ctx, model.DeviceGroupListOptions{Ids: ids, Limit: int64(len(ids))})
	if err != nil {
		return err, http.StatusInternalServerError
	}
	existing := existingIds(list, ids, func(e models.DeviceGroup) string { return e.Id })
	if len(existing) == 0 {
		return nil, http.StatusOK
	}
	err, code = this.checkAdministrateForBatchDelete(ctx, token, this.config.DeviceGroupTopic, existing)
	if err != nil {
		return err, code
	}
	for _, dg := range list {
		if !slices.Contains(existing, dg.Id) {
			continue
		}
		err, code = validateDeviceGroupNotGenerated(dg)
		if err != nil {
			return fmt.Errorf("unable to delete %v: %w", dg.Id, err), code
		}
	}
	err = this.db.RemoveDeviceGroups(ctx, existing, withContext2(ctx, this.deleteDeviceGroupsSyncHandler))
	if err != nil {
		return err, http.StatusInternalServerError
	}
	return nil, http.StatusOK
}

func (this *Controller) deleteDeviceGroupsSyncHandler(ctx context.Context, olds []models.DeviceGroup, audit *models.AuditInfo) (err error) {
	ids := make([]string, 0, len(olds))
	for _, old := range olds {
		ids = append(ids, old.Id)
	}
	err = this.RemoveRightsOfMany(ctx, this.config.DeviceGroupTopic, ids)
	if err != nil {
		return err
	}
	return this.publisher.PublishDeviceGroupDeletes(olds, this.auditOrSystem(audit))
}
