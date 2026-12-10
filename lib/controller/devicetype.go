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
	"net/http"
	"runtime/debug"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/SENERGY-Platform/device-repository/v3/lib/idmodifier"
	"github.com/SENERGY-Platform/device-repository/v3/lib/model"
	"github.com/SENERGY-Platform/models/go/models"
	"github.com/SENERGY-Platform/service-commons/pkg/jwt"
	"github.com/SENERGY-Platform/service-commons/pkg/util"
)

func (this *Controller) ReadDeviceType(ctx context.Context, id string, token string) (result models.DeviceType, err error, errCode int) {
	return this.readDeviceType(ctx, id)
}

func (this *Controller) readDeviceType(ctx context.Context, id string) (result models.DeviceType, err error, errCode int) {
	ctx, _ = getTimeoutContext(ctx)
	pureId, modifier := idmodifier.SplitModifier(id)
	deviceType, exists, err := this.db.GetDeviceType(ctx, pureId)
	if err != nil {
		return result, err, http.StatusInternalServerError
	}
	if !exists {
		return result, errors.New("not found"), http.StatusNotFound
	}
	deviceType.Id = id
	if modifier != nil && len(modifier) > 0 {
		deviceType, err, errCode = this.modifyDeviceType(deviceType, modifier)
		if err != nil {
			return result, err, errCode
		}
	}
	setContentVariableAspectIdOnRead(&deviceType)
	return deviceType, nil, http.StatusOK
}

func (this *Controller) ListDeviceTypes(ctx context.Context, token string, limit int64, offset int64, sort string, filter []model.FilterCriteria, interactionsFilter []string, includeModified bool, includeUnmodified bool) (result []models.DeviceType, err error, errCode int) {
	setFilterCriteriaAspectIds(filter)
	ctx, _ = getTimeoutContext(ctx)
	temp, err := this.db.ListDeviceTypes(ctx, limit, offset, sort, filter, interactionsFilter, includeModified)
	if err != nil {
		return result, err, http.StatusInternalServerError
	}
	return this.modifyDeviceTypeList(temp, sort, includeModified, includeUnmodified)
}

func (this *Controller) ListDeviceTypesV2(ctx context.Context, token string, limit int64, offset int64, sort string, filter []model.FilterCriteria, includeModified bool, includeUnmodified bool) (result []models.DeviceType, err error, errCode int) {
	setFilterCriteriaAspectIds(filter)
	ctx, _ = getTimeoutContext(ctx)
	temp, err := this.db.ListDeviceTypesV2(ctx, limit, offset, sort, filter, includeModified)
	if err != nil {
		return result, err, http.StatusInternalServerError
	}
	return this.modifyDeviceTypeList(temp, sort, includeModified, includeUnmodified)
}

func (this *Controller) ListDeviceTypesV3(ctx context.Context, token string, listOptions model.DeviceTypeListOptions) (result []models.DeviceType, total int64, err error, errCode int) {
	setFilterCriteriaAspectIds(listOptions.Criteria)
	ctx, _ = getTimeoutContext(ctx)
	temp, total, err := this.db.ListDeviceTypesV3(ctx, listOptions)
	if err != nil {
		return result, 0, err, http.StatusInternalServerError
	}
	result, err, errCode = this.modifyDeviceTypeList(temp, listOptions.SortBy, listOptions.IncludeModified, !listOptions.IgnoreUnmodified)
	return result, total, err, errCode
}

func (this *Controller) ListDeviceTypesUsedByUser(ctx context.Context, token string, listOptions model.DeviceTypeListOptions) (result []models.DeviceType, total int64, err error, errCode int) {
	setFilterCriteriaAspectIds(listOptions.Criteria)
	ctx, _ = getTimeoutContext(ctx)
	dtIds := []string{}
	for device, err := range util.IterBatch(200, func(limit int64, offset int64) ([]models.Device, error) {
		devices, err, _ := this.ListDevices(ctx, token, model.DeviceListOptions{Limit: limit, Offset: offset, DeviceTypeIds: listOptions.Ids})
		return devices, err
	}) {
		if err != nil {
			return result, 0, err, http.StatusInternalServerError
		}
		if !slices.Contains(dtIds, device.DeviceTypeId) {
			dtIds = append(dtIds, device.DeviceTypeId)
		}
	}
	listOptions.Ids = dtIds
	temp, total, err := this.db.ListDeviceTypesV3(ctx, listOptions)
	if err != nil {
		return result, 0, err, http.StatusInternalServerError
	}
	result, err, errCode = this.modifyDeviceTypeList(temp, listOptions.SortBy, listOptions.IncludeModified, !listOptions.IgnoreUnmodified)
	return result, total, err, errCode
}

func (this *Controller) ValidateDeviceType(ctx context.Context, dt models.DeviceType, options model.ValidationOptions) (err error, code int) {
	if dt.Id == "" {
		return errors.New("missing device-type id"), http.StatusBadRequest
	}
	if dt.Name == "" {
		return errors.New("missing device-type name"), http.StatusBadRequest
	}
	if len(dt.Services) == 0 {
		return errors.New("expect at least one service"), http.StatusBadRequest
	}
	//validation only looks at ContentVariable.AspectIds; device-types that still use the
	//deprecated ContentVariable.AspectId (dry-run requests, stored pre-migration data)
	//would otherwise pass unchecked
	SetContentVariableAspectIdsOnWrite(&dt)
	protocolCache := &map[string]models.Protocol{}
	for _, service := range dt.Services {
		ctx, _ := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		deviceTypes, err := this.db.GetDeviceTypesByServiceId(ctx, service.Id)
		if err != nil {
			return err, http.StatusInternalServerError
		}
		if len(deviceTypes) > 1 {
			return errors.New("reused service id"), http.StatusBadRequest
		}
		if len(deviceTypes) == 1 && deviceTypes[0].Id != dt.Id {
			return errors.New("reused service id"), http.StatusBadRequest
		}
		err, code = this.ValidateService(ctx, service, protocolCache, options)
		if err != nil {
			return err, code
		}
	}
	err = ValidateServiceGroups(dt.ServiceGroups, dt.Services)
	if err != nil {
		return err, http.StatusBadRequest
	}
	return nil, http.StatusOK
}

func ValidateServiceGroups(groups []models.ServiceGroup, services []models.Service) error {
	groupIndex := map[string]bool{}
	for _, g := range groups {
		if _, ok := groupIndex[g.Key]; ok {
			return errors.New("duplicate service-group key: " + g.Key)
		}
		groupIndex[g.Key] = true
	}
	for _, s := range services {
		if s.ServiceGroupKey != "" {
			_, ok := groupIndex[s.ServiceGroupKey]
			if !ok {
				return errors.New("unknown service-group key: " + s.ServiceGroupKey)
			}
		}
	}
	return nil
}

func (this *Controller) GetDeviceTypeSelectables(ctx context.Context, query []model.FilterCriteria, pathPrefix string, interactionsFilter []string, includeModified bool) (result []model.DeviceTypeSelectable, err error, code int) {
	code = http.StatusOK
	ctx, _ = getTimeoutContext(ctx)
	result, err = this.getDeviceTypeSelectables(ctx, query, pathPrefix, interactionsFilter, includeModified)
	if err != nil {
		code = http.StatusInternalServerError
	}
	return
}

func (this *Controller) GetDeviceTypeSelectablesV2(ctx context.Context, query []model.FilterCriteria, pathPrefix string, includeModified bool, servicesMustMatchAllCriteria bool) (result []model.DeviceTypeSelectable, err error, code int) {
	code = http.StatusOK
	ctx, _ = getTimeoutContext(ctx)
	result, err = this.getDeviceTypeSelectablesV2(ctx, query, pathPrefix, includeModified, servicesMustMatchAllCriteria)
	if err != nil {
		code = http.StatusInternalServerError
	}
	return
}

func (this *Controller) getDeviceTypeSelectables(ctx context.Context, query []model.FilterCriteria, pathPrefix string, interactionsFilter []string, includeModified bool) (result []model.DeviceTypeSelectable, err error) {
	setFilterCriteriaAspectIds(query)
	if len(query) == 0 {
		query = append(query, model.FilterCriteria{})
	}

	result = []model.DeviceTypeSelectable{}

	//EVENT|REQUEST should also find EVENT_AND_REQUEST
	if (contains(interactionsFilter, string(models.EVENT)) || contains(interactionsFilter, string(models.REQUEST))) && !contains(interactionsFilter, string(models.EVENT_AND_REQUEST)) {
		interactionsFilter = append(interactionsFilter, string(models.EVENT_AND_REQUEST))
	}

	deviceTypes, err := this.db.GetDeviceTypeIdsByFilterCriteria(ctx, query, interactionsFilter, includeModified)
	if err != nil {
		return result, err
	}
	aspectCache := &map[string]models.AspectNode{}
	groupByDeviceType := map[string][]deviceTypeCriteriaMatch{}
	for _, criteria := range query {
		dtCriteria, err := this.db.GetDeviceTypeCriteriaForDeviceTypeIdsAndFilterCriteria(ctx, deviceTypes, criteria, includeModified)
		if err != nil {
			return result, err
		}
		for _, element := range dtCriteria {
			match, err := this.newDeviceTypeCriteriaMatch(ctx, aspectCache, element, criteria)
			if err != nil {
				return result, err
			}
			groupByDeviceType[element.DeviceTypeId] = append(groupByDeviceType[element.DeviceTypeId], match)
		}
	}
	for dtId, dtCriteria := range groupByDeviceType {
		dt, err, _ := this.readDeviceType(ctx, dtId)
		if err != nil {
			return result, err
		}
		element := model.DeviceTypeSelectable{
			DeviceTypeId:       dtId,
			Services:           []models.Service{},
			ServicePathOptions: map[string][]model.ServicePathOption{},
		}
		for _, match := range dtCriteria {
			criteria := match.criteria
			aspectNodes, deprecatedAspectNode, err := this.pathOptionAspectNodes(ctx, aspectCache, match.matchedAspectIds)
			if err != nil {
				return result, err
			}
			element.ServicePathOptions[criteria.ServiceId] = append(element.ServicePathOptions[criteria.ServiceId], model.ServicePathOption{
				ServiceId:             criteria.ServiceId,
				Path:                  pathPrefix + criteria.ContentVariablePath,
				CharacteristicId:      criteria.CharacteristicId,
				AspectNode:            deprecatedAspectNode,
				AspectNodes:           aspectNodes,
				FunctionId:            criteria.FunctionId,
				IsVoid:                criteria.IsVoid,
				Value:                 criteria.Value,
				Type:                  criteria.Type,
				IsControllingFunction: criteria.IsControllingFunction,
			})
		}
		for sid, options := range element.ServicePathOptions {
			configurablesCandidates, err := this.db.GetConfigurableCandidates(ctx, sid)
			if err != nil {
				return result, err
			}
			for i, option := range options {
				options[i].Configurables, err = this.getConfigurables(ctx, configurablesCandidates, option)
				if err != nil {
					return result, err
				}
			}
			for _, service := range dt.Services {
				if service.Id == sid {
					element.Services = append(element.Services, service)
				}
			}
			sort.Slice(options, func(i, j int) bool {
				return options[i].Path < options[j].Path
			})
			element.ServicePathOptions[sid] = options
		}
		result = append(result, element)
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].DeviceTypeId < result[j].DeviceTypeId
	})
	return result, nil
}

func (this *Controller) getDeviceTypeSelectablesV2(ctx context.Context, query []model.FilterCriteria, pathPrefix string, includeModified bool, servicesMustMatchAllCriteria bool) (result []model.DeviceTypeSelectable, err error) {
	setFilterCriteriaAspectIds(query)
	if len(query) == 0 {
		query = append(query, model.FilterCriteria{})
	}

	result = []model.DeviceTypeSelectable{}

	deviceTypes, err := this.db.GetDeviceTypeIdsByFilterCriteriaV2(ctx, query, includeModified)
	if err != nil {
		return result, err
	}
	aspectCache := &map[string]models.AspectNode{}
	groupByDeviceType := map[string][]deviceTypeCriteriaMatch{}
	serviceCriteriaCount := map[string]int{}
	for _, criteria := range query {
		dtCriteria, err := this.db.GetDeviceTypeCriteriaForDeviceTypeIdsAndFilterCriteria(ctx, deviceTypes, criteria, includeModified)
		if err != nil {
			return result, err
		}
		serviceIndex := map[string]bool{}
		for _, element := range dtCriteria {
			match, err := this.newDeviceTypeCriteriaMatch(ctx, aspectCache, element, criteria)
			if err != nil {
				return result, err
			}
			groupByDeviceType[element.DeviceTypeId] = append(groupByDeviceType[element.DeviceTypeId], match)
			serviceIndex[element.ServiceId] = true
		}
		for sid, _ := range serviceIndex {
			serviceCriteriaCount[sid] = serviceCriteriaCount[sid] + 1
		}
	}
	validService := map[string]bool{}
	for sid, count := range serviceCriteriaCount {
		if count == len(query) {
			validService[sid] = true
		}
	}

	for dtId, dtCriteria := range groupByDeviceType {
		dt, err, _ := this.readDeviceType(ctx, dtId)
		if err != nil {
			return result, err
		}
		element := model.DeviceTypeSelectable{
			DeviceTypeId:       dtId,
			Services:           []models.Service{},
			ServicePathOptions: map[string][]model.ServicePathOption{},
		}
		usedPaths := map[string]map[string]bool{}
		for _, match := range dtCriteria {
			criteria := match.criteria
			if !servicesMustMatchAllCriteria || validService[criteria.ServiceId] {
				if _, ok := usedPaths[criteria.ServiceId]; !ok {
					usedPaths[criteria.ServiceId] = map[string]bool{}
				}
				if !usedPaths[criteria.ServiceId][pathPrefix+criteria.ContentVariablePath] {
					usedPaths[criteria.ServiceId][pathPrefix+criteria.ContentVariablePath] = true
					aspectNodes, deprecatedAspectNode, err := this.pathOptionAspectNodes(ctx, aspectCache, match.matchedAspectIds)
					if err != nil {
						return result, err
					}
					element.ServicePathOptions[criteria.ServiceId] = append(element.ServicePathOptions[criteria.ServiceId], model.ServicePathOption{
						ServiceId:             criteria.ServiceId,
						Path:                  pathPrefix + criteria.ContentVariablePath,
						CharacteristicId:      criteria.CharacteristicId,
						AspectNode:            deprecatedAspectNode,
						AspectNodes:           aspectNodes,
						FunctionId:            criteria.FunctionId,
						IsVoid:                criteria.IsVoid,
						Value:                 criteria.Value,
						Type:                  criteria.Type,
						IsControllingFunction: criteria.IsControllingFunction,
						Interaction:           models.Interaction(criteria.Interaction),
					})
				}
			}
		}
		for sid, options := range element.ServicePathOptions {
			configurablesCandidates, err := this.db.GetConfigurableCandidates(ctx, sid)
			if err != nil {
				return result, err
			}
			for i, option := range options {
				options[i].Configurables, err = this.getConfigurables(ctx, configurablesCandidates, option)
				if err != nil {
					return result, err
				}
			}
			for _, service := range dt.Services {
				if service.Id == sid {
					element.Services = append(element.Services, service)
				}
			}
			sort.Slice(options, func(i, j int) bool {
				return options[i].Path < options[j].Path
			})
			element.ServicePathOptions[sid] = options
		}
		result = append(result, element)
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].DeviceTypeId < result[j].DeviceTypeId
	})
	return result, nil
}

func contains(s []string, e string) bool {
	return slices.Contains(s, e)
}

func (this *Controller) getAspectNodeForDeviceTypeSelectables(ctx context.Context, aspectCache *map[string]models.AspectNode, aspectId string) (aspectNode models.AspectNode, err error) {
	if aspectId == "" {
		return aspectNode, nil
	}
	var ok bool
	aspectNode, ok = (*aspectCache)[aspectId]
	if !ok {
		ctx, _ := getTimeoutContext(ctx)
		aspectNode, ok, err = this.db.GetAspectNode(ctx, aspectId)
		if err != nil {
			this.config.GetLogger().Warn("unable to load aspect node", "aspectId", aspectId, "error", err)
			return aspectNode, err
		}
		if !ok {
			this.config.GetLogger().Warn("unknown aspect node", "aspectId", aspectId)
			return aspectNode, err
		}
		(*aspectCache)[aspectId] = aspectNode
	}
	return aspectNode, nil
}

func (this *Controller) getConfigurables(ctx context.Context, candidates []model.DeviceTypeCriteria, pathOption model.ServicePathOption) (result []model.Configurable, err error) {
	for _, candidate := range candidates {
		if pathOption.IsControllingFunction && pathOptionIsAncestorOfConfigurableCandidate(pathOption, candidate) {
			continue
		}
		aspectNodes, deprecatedAspectNode, err := this.configurableAspectNodes(ctx, candidate.AspectIds)
		if err != nil {
			return result, err
		}
		result = append(result, model.Configurable{
			Path:             candidate.ContentVariablePath,
			CharacteristicId: candidate.CharacteristicId,
			AspectNode:       deprecatedAspectNode,
			AspectNodes:      aspectNodes,
			FunctionId:       candidate.FunctionId,
			Type:             candidate.Type,
			Value:            candidate.Value,
		})
	}
	return result, nil
}

func pathOptionIsAncestorOfConfigurableCandidate(option model.ServicePathOption, candidate model.DeviceTypeCriteria) bool {
	if candidate.ContentVariablePath == option.Path {
		return true
	}
	if strings.HasPrefix(candidate.ContentVariablePath, option.Path+".") {
		return true
	}
	return false
}

func (this *Controller) GetUsedInDeviceType(ctx context.Context, query model.UsedInDeviceTypeQuery) (result model.UsedInDeviceTypeResponse, err error, errCode int) {
	result = model.UsedInDeviceTypeResponse{}
	if query.Resource == "" {
		return result, errors.New("unknown resource"), http.StatusBadRequest
	}
	if query.With == "" {
		query.With = "device-type"
	}
	if query.CountBy == "" {
		query.CountBy = "device-type"
	}

	ctx, _ = getTimeoutContext(ctx)

	criteria := []model.DeviceTypeCriteria{}

	switch query.Resource {
	case "aspects":
		criteria, err = this.db.GetDeviceTypeCriteriaByAspectIds(ctx, query.Ids, false)
	case "device-classes":
		criteria, err = this.db.GetDeviceTypeCriteriaByDeviceClassIds(ctx, query.Ids, false)
	case "functions":
		criteria, err = this.db.GetDeviceTypeCriteriaByFunctionIds(ctx, query.Ids, false)
	case "characteristics":
		criteria, err = this.db.GetDeviceTypeCriteriaByCharacteristicIds(ctx, query.Ids, false)
	default:
		return result, fmt.Errorf("unknown resource=\"%v\"", query.Resource), http.StatusBadRequest
	}

	for _, id := range query.Ids {
		result[id] = model.RefInDeviceTypeResponseElement{UsedIn: []model.DeviceTypeReference{}}
	}

	//collect ids
	for _, c := range criteria {
		if query.Resource == "aspects" {
			//a criteria carries every aspect of its content variable, only the asked for count
			for _, aspectId := range c.AspectIds {
				if !slices.Contains(query.Ids, aspectId) {
					continue
				}
				temp := result[aspectId]
				temp.UsedIn = addDeviceTypeCriteriaToDeviceTypeRefs(temp.UsedIn, c)
				result[aspectId] = temp
			}
			continue
		}
		id := ""
		switch query.Resource {
		case "device-classes":
			id = c.DeviceClassId
		case "functions":
			id = c.FunctionId
		case "characteristics":
			id = c.CharacteristicId
		default:
			return result, fmt.Errorf("unknown resource=\"%v\"", query.Resource), http.StatusBadRequest
		}
		temp := result[id]
		temp.UsedIn = addDeviceTypeCriteriaToDeviceTypeRefs(temp.UsedIn, c)
		result[id] = temp
	}

	//collect count
	for key, value := range result {
		switch query.CountBy {
		case "device-type":
			value.Count = len(value.UsedIn)
		case "service":
			for _, dt := range value.UsedIn {
				value.Count = value.Count + len(dt.UsedIn)
			}
		case "variable":
			for _, dt := range value.UsedIn {
				for _, s := range dt.UsedIn {
					value.Count = value.Count + len(s.UsedIn)
				}
			}
		default:
			return result, fmt.Errorf("unknown count_by=\"%v\"", query.CountBy), http.StatusBadRequest
		}
		result[key] = value
	}

	//remove unwanted used-in lists
	for key, value := range result {
		switch query.With {
		case "device-type":
			for i, dtRef := range value.UsedIn {
				dtRef.UsedIn = []model.ServiceReference{}
				value.UsedIn[i] = dtRef
			}
		case "service":
			for i, dtRef := range value.UsedIn {
				for j, sRef := range dtRef.UsedIn {
					sRef.UsedIn = []model.VariableReference{}
					dtRef.UsedIn[j] = sRef
				}
				value.UsedIn[i] = dtRef
			}
		case "variable":
			//nothing to do here
		default:
			return result, fmt.Errorf("unknown with=\"%v\"", query.With), http.StatusBadRequest
		}
		result[key] = value
	}

	//add names
	for key, value := range result {
		for i, dtRef := range value.UsedIn {
			dt, _, err := this.db.GetDeviceType(ctx, dtRef.Id)
			if err != nil {
				return result, err, http.StatusInternalServerError
			}
			dtRef.Name = dt.Name
			for j, sRef := range dtRef.UsedIn {
				for _, s := range dt.Services {
					if s.Id == sRef.Id {
						sRef.Name = s.Name
						break
					}
				}
				dtRef.UsedIn[j] = sRef
			}
			value.UsedIn[i] = dtRef
		}
		result[key] = value
	}

	return result, nil, 200
}

func addDeviceTypeCriteriaToDeviceTypeRefs(list []model.DeviceTypeReference, criteria model.DeviceTypeCriteria) []model.DeviceTypeReference {
	found := false
	for i, e := range list {
		if e.Id == criteria.DeviceTypeId {
			e.UsedIn = addDeviceTypeCriteriaToServiceRefs(e.UsedIn, criteria)
			list[i] = e
			found = true
		}
	}
	if !found {
		list = append(list, model.DeviceTypeReference{
			Id:     criteria.DeviceTypeId,
			UsedIn: addDeviceTypeCriteriaToServiceRefs([]model.ServiceReference{}, criteria),
		})
	}
	return list
}

func addDeviceTypeCriteriaToServiceRefs(list []model.ServiceReference, criteria model.DeviceTypeCriteria) []model.ServiceReference {
	found := false
	for i, e := range list {
		if e.Id == criteria.ServiceId {
			e.UsedIn = addDeviceTypeCriteriaToVariableRefs(e.UsedIn, criteria)
			list[i] = e
			found = true
		}
	}
	if !found {
		list = append(list, model.ServiceReference{
			Id:     criteria.ServiceId,
			UsedIn: addDeviceTypeCriteriaToVariableRefs([]model.VariableReference{}, criteria),
		})
	}
	return list
}

func addDeviceTypeCriteriaToVariableRefs(list []model.VariableReference, criteria model.DeviceTypeCriteria) []model.VariableReference {
	ref := model.VariableReference{
		Id:   criteria.ContentVariableId,
		Path: criteria.ContentVariablePath,
	}
	//a variable with multiple aspects produces one criteria per aspect but is still one variable
	if slices.Contains(list, ref) {
		return list
	}
	return append(list, ref)
}

func (this *Controller) SetDeviceType(ctx context.Context, token string, dt models.DeviceType, options model.DeviceTypeUpdateOptions) (models.DeviceType, error, int) {
	ctx = this.withAudit(ctx, token)
	if !this.config.DisableStrictValidationForTesting {
		dt.GenerateId() //ensure ids
	}
	SetContentVariableAspectIdsOnWrite(&dt)

	jwtToken, err := jwt.Parse(token)
	if err != nil {
		return dt, err, http.StatusInternalServerError
	}
	ctx, _ = getTimeoutContext(ctx)
	_, exists, err := this.db.GetDeviceType(ctx, dt.Id)
	if err != nil {
		return dt, err, http.StatusInternalServerError
	}
	if !jwtToken.IsAdmin() && exists {
		return dt, errors.New("only admins may update existing device-types"), http.StatusForbidden
	}

	if options.DistinctAttributes != nil {
		err = this.ValidateDistinctDeviceTypeAttributes(ctx, dt, options.DistinctAttributes)
		if err != nil {
			return dt, err, http.StatusBadRequest
		}
	}

	if !this.config.DisableStrictValidationForTesting {
		err, code := this.ValidateDeviceType(ctx, dt, model.ValidationOptions{})
		if err != nil {
			debug.PrintStack()
			return dt, err, code
		}
	}

	err = this.setDeviceType(ctx, dt)
	if err != nil {
		debug.PrintStack()
		return dt, err, http.StatusInternalServerError
	}

	return dt, nil, http.StatusOK
}

func (this *Controller) setDeviceTypeSyncHandler(ctx context.Context, dt models.DeviceType, syncAudit model.SyncAudit[models.DeviceType]) (err error) {
	audit := this.auditOrSystem(syncAudit.Audit)
	devices, _, err := this.db.ListDevices(context.WithoutCancel(ctx), model.DeviceListOptions{DeviceTypeIds: []string{dt.Id}}, false)
	if err != nil {
		return err
	}
	deviceIds := []string{}
	for _, device := range devices {
		deviceIds = append(deviceIds, device.Id)
	}
	if len(deviceIds) > 0 {
		dgList, _, err := this.db.ListDeviceGroups(context.WithoutCancel(ctx), model.DeviceGroupListOptions{
			DeviceIds: deviceIds,
		})
		if err != nil {
			return err
		}
		//the criteria updates are consequences of this device-type change
		cascadeCtx := this.cascadeContext(ctx, audit)
		for _, dg := range dgList {
			err = this.UpdateDeviceGroupCriteria(cascadeCtx, dg)
			if err != nil {
				return err
			}
		}
	}

	return this.publisher.PublishDeviceType(dt, audit, syncAudit.Previous)
}

func (this *Controller) setDeviceType(ctx context.Context, deviceType models.DeviceType) (err error) {
	ctx, _ = getTimeoutContext(ctx)
	return this.db.SetDeviceType(ctx, deviceType, withContext2(ctx, this.setDeviceTypeSyncHandler))
}

func (this *Controller) deleteDeviceTypeSyncHandler(ctx context.Context, dt models.DeviceType, syncAudit model.SyncAudit[models.DeviceType]) (err error) {
	return this.publisher.PublishDeviceTypeDelete(dt, this.auditOrSystem(syncAudit.Audit))
}

func (this *Controller) DeleteDeviceType(ctx context.Context, token string, id string) (err error, code int) {
	ctx = this.withAudit(ctx, token)
	jwtToken, err := jwt.Parse(token)
	if err != nil {
		return err, http.StatusBadRequest
	}
	if !jwtToken.IsAdmin() {
		return errors.New("only admins may delete device-types"), http.StatusForbidden
	}
	ctx, _ = getTimeoutContext(ctx)
	err, code = this.validateDeviceTypeDelete(ctx, id)
	if err != nil {
		return err, code
	}
	err = this.db.RemoveDeviceType(ctx, id, withContext2(ctx, this.deleteDeviceTypeSyncHandler))
	if err != nil {
		return err, http.StatusInternalServerError
	}
	return nil, http.StatusOK
}

// validateDeviceTypeDelete is the in-use check of DeleteDeviceType
func (this *Controller) validateDeviceTypeDelete(ctx context.Context, id string) (error, int) {
	_, total, err := this.db.ListDevices(ctx, model.DeviceListOptions{DeviceTypeIds: []string{id}, Limit: 1}, true)
	if err != nil {
		return err, http.StatusInternalServerError
	}
	if total > 0 {
		return errors.New("device-type is still in use"), http.StatusBadRequest
	}
	return nil, http.StatusOK
}

func (this *Controller) ValidateDistinctDeviceTypeAttributes(ctx context.Context, devicetype models.DeviceType, attributeKeys []string) error {
	dtAttr := map[string]string{}
	for _, attr := range devicetype.Attributes {
		dtAttr[strings.TrimSpace(attr.Key)] = strings.TrimSpace(attr.Value)
	}

	options := model.DeviceTypeListOptions{
		Limit:           9999,
		AttributeKeys:   nil,
		AttributeValues: nil,
	}

	for _, attrKey := range attributeKeys {
		attrKey = strings.TrimSpace(attrKey)
		if value, ok := dtAttr[attrKey]; ok {
			options.AttributeKeys = append(options.AttributeKeys, attrKey)
			options.AttributeValues = append(options.AttributeValues, strings.TrimSpace(value))
		} else {
			return errors.New("distinct attribute not in device-type attributes found")
		}
	}
	ctx, _ = getTimeoutContext(ctx)
	list, _, err := this.db.ListDeviceTypesV3(ctx, options)
	if err != nil {
		return err
	}
	for _, element := range list {
		eAttr := map[string]string{}
		for _, attr := range element.Attributes {
			eAttr[attr.Key] = strings.TrimSpace(attr.Value)
		}
		if element.Id != devicetype.Id && attributesMatch(dtAttr, eAttr, attributeKeys) {
			return errors.New("find matching distinct attributes in " + element.Id)
		}
	}
	return nil
}

func attributesMatch(a, b map[string]string, attributes []string) bool {
	for _, attrKey := range attributes {
		attrKey = strings.TrimSpace(attrKey)
		aValue, ok := a[attrKey]
		if !ok {
			return false
		}
		bValue, ok := b[attrKey]
		if !ok {
			return false
		}
		if strings.TrimSpace(aValue) != strings.TrimSpace(bValue) {
			return false
		}
	}
	return true
}

// DeleteDeviceTypes is the batch variant of DeleteDeviceType: all ids are checked before the first one is deleted.
func (this *Controller) DeleteDeviceTypes(ctx context.Context, token string, ids []string) (err error, code int) {
	ctx = this.withAudit(ctx, token)
	ids = removeDuplicates(ids)
	if len(ids) == 0 {
		return nil, http.StatusOK
	}
	jwtToken, err := jwt.Parse(token)
	if err != nil {
		return err, http.StatusBadRequest
	}
	if !jwtToken.IsAdmin() {
		return errors.New("only admins may delete device-types"), http.StatusForbidden
	}
	err, code = validateEachForBatchDelete(ctx, ids, func(ctx context.Context, id string) (error, int) {
		ctx, _ = getTimeoutContext(ctx)
		return this.validateDeviceTypeDelete(ctx, id)
	})
	if err != nil {
		return err, code
	}
	ctx, cancel := getBatchTimeoutContext(ctx)
	defer cancel()
	err = this.db.RemoveDeviceTypes(ctx, ids, withContext2(ctx, this.deleteDeviceTypesSyncHandler))
	if err != nil {
		return err, http.StatusInternalServerError
	}
	return nil, http.StatusOK
}

func (this *Controller) deleteDeviceTypesSyncHandler(ctx context.Context, deviceTypes []models.DeviceType, audit *models.AuditInfo) error {
	ids := make([]string, 0, len(deviceTypes))
	for _, dt := range deviceTypes {
		ids = append(ids, dt.Id)
	}
	return this.publisher.PublishDeviceTypeDeletes(deviceTypes, this.auditOrSystem(audit))
}
