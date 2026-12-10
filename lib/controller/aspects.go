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

package controller

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/SENERGY-Platform/device-repository/v3/lib/model"
	"github.com/SENERGY-Platform/models/go/models"
	"github.com/SENERGY-Platform/service-commons/pkg/jwt"
)

func (this *Controller) setAspectSyncHandler(ctx context.Context, aspect models.Aspect, syncAudit model.SyncAudit[models.Aspect]) (err error) {
	descendentNodeIds := getDescendentNodeIds(aspect)
	err = this.handleMovedSubAspects(ctx, aspect, descendentNodeIds)
	if err != nil {
		return err
	}
	err = this.setAspectNodes(ctx, aspect)
	if err != nil {
		return err
	}
	err = this.publisher.PublishAspect(aspect, this.auditOrSystem(syncAudit.Audit), syncAudit.Previous)
	if err != nil {
		return err
	}
	return nil
}

func (this *Controller) setAspect(ctx context.Context, aspect models.Aspect) error {
	ctx, _ = getTimeoutContext(ctx)
	err := this.db.SetAspect(ctx, aspect, withContext2(ctx, this.setAspectSyncHandler))
	if err != nil {
		return err
	}
	return nil
}

func getDescendentNodeIds(aspect models.Aspect) (result []string) {
	result = []string{aspect.Id}
	for _, sub := range aspect.SubAspects {
		result = append(result, getDescendentNodeIds(sub)...)
	}
	return result
}

func (this *Controller) handleMovedSubAspects(ctx context.Context, aspect models.Aspect, descendentNodesIds []string) error {
	ctx, _ = getTimeoutContext(ctx)
	nodes, err := this.db.ListAspectNodesByIdList(ctx, descendentNodesIds)
	if err != nil {
		return err
	}
	movedFrom := map[string][]string{}
	deletedAspect := map[string]bool{}
	for _, node := range nodes {
		//is moved aspect
		if node.RootId != aspect.Id {
			movedFrom[node.RootId] = append(movedFrom[node.RootId], node.Id)
		}
		//sub aspect is moved root aspect
		if node.Id == node.RootId && node.Id != aspect.Id {
			deletedAspect[node.Id] = true
			err = this.deleteAspect(ctx, node.Id)
			if err != nil {
				return err
			}
		}
	}
	for rootId, movedIds := range movedFrom {
		if !deletedAspect[rootId] {
			sourceAspect, exists, err := this.db.GetAspect(ctx, rootId)
			if err != nil {
				return err
			}
			if exists {
				changedAspect := filterSubAspects(sourceAspect, movedIds)
				err = this.setAspect(ctx, changedAspect)
				if err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func filterSubAspects(aspect models.Aspect, ids []string) models.Aspect {
	filterSubAspect := map[string]bool{}
	for _, id := range ids {
		filterSubAspect[id] = true
	}
	subAspects := []models.Aspect{}
	for _, sub := range aspect.SubAspects {
		if !filterSubAspect[sub.Id] {
			subAspects = append(subAspects, filterSubAspects(sub, ids))
		}
	}
	aspect.SubAspects = subAspects
	return aspect
}

func (this *Controller) SetAspect(ctx context.Context, token string, aspect models.Aspect) (result models.Aspect, err error, code int) {
	ctx = this.withAudit(ctx, token)
	jwtToken, err := jwt.Parse(token)
	if err != nil {
		return result, err, http.StatusInternalServerError
	}
	if !jwtToken.IsAdmin() {
		return result, errors.New("token is not an admin"), http.StatusUnauthorized
	}

	//ensure ids
	aspect.GenerateId()
	//resolve before validating, so that validation and storage see the same tree
	err, code = ResolveAspectClassIds(&aspect)
	if err != nil {
		return aspect, err, code
	}
	if !this.config.DisableStrictValidationForTesting {
		err, code = this.ValidateAspect(ctx, aspect)
		if err != nil {
			return aspect, err, code
		}
	}

	err = this.setAspect(ctx, aspect)
	if err != nil {
		return aspect, err, http.StatusInternalServerError
	}
	return aspect, nil, http.StatusOK
}

func (this *Controller) DeleteAspect(ctx context.Context, token string, id string) (err error, code int) {
	ctx = this.withAudit(ctx, token)
	jwtToken, err := jwt.Parse(token)
	if err != nil {
		return err, http.StatusInternalServerError
	}
	if !jwtToken.IsAdmin() {
		return errors.New("token is not an admin"), http.StatusUnauthorized
	}
	err, code = this.ValidateAspectDelete(ctx, id)
	if err != nil {
		return err, code
	}
	err = this.deleteAspect(ctx, id)
	if err != nil {
		return err, http.StatusInternalServerError
	}
	return nil, http.StatusOK
}

func (this *Controller) deleteAspectSyncHandler(ctx context.Context, aspect models.Aspect, syncAudit model.SyncAudit[models.Aspect]) (err error) {
	ctx, _ = getTimeoutContext(ctx)
	err = this.db.RemoveAspectNodesByRootId(ctx, aspect.Id)
	if err != nil {
		return err
	}
	err = this.publisher.PublishAspectDelete(aspect, this.auditOrSystem(syncAudit.Audit))
	if err != nil {
		return err
	}
	return nil
}

func (this *Controller) deleteAspect(ctx context.Context, id string) (err error) {
	ctx, _ = getTimeoutContext(ctx)
	err = this.db.RemoveAspect(ctx, id, withContext2(ctx, this.deleteAspectSyncHandler))
	if err != nil {
		return err
	}
	return nil
}

func (this *Controller) GetAspects(ctx context.Context) (result []models.Aspect, err error, code int) {
	code = http.StatusOK
	ctx, _ = getTimeoutContext(ctx)
	result, err = this.db.ListAllAspects(ctx)
	if err != nil {
		code = http.StatusInternalServerError
	}
	return
}

func (this *Controller) ListAspects(ctx context.Context, listOptions model.AspectListOptions) (result []models.Aspect, total int64, err error, errCode int) {
	ctx, _ = getTimeoutContext(ctx)
	result, total, err = this.db.ListAspects(ctx, listOptions)
	if err != nil {
		return result, total, err, http.StatusInternalServerError
	}
	return result, total, nil, http.StatusOK
}

func (this *Controller) GetAspect(ctx context.Context, id string) (result models.Aspect, err error, code int) {
	ctx, _ = getTimeoutContext(ctx)
	result, exists, err := this.db.GetAspect(ctx, id)
	if err != nil {
		return result, err, http.StatusInternalServerError
	}
	if !exists {
		return result, errors.New("not found"), http.StatusNotFound
	}
	return result, nil, http.StatusOK
}

func (this *Controller) GetAspectsWithMeasuringFunction(ctx context.Context, ancestors bool, descendants bool) (result []models.Aspect, err error, code int) {
	code = http.StatusOK
	ctx, _ = getTimeoutContext(ctx)
	result, err = this.db.ListAspectsWithMeasuringFunction(ctx, ancestors, descendants)
	if err != nil {
		code = http.StatusInternalServerError
	}
	return
}

func (this *Controller) GetAspectsWithControllingFunction(ctx context.Context, ancestors bool, descendants bool) (result []models.Aspect, err error, code int) {
	code = http.StatusOK
	ctx, _ = getTimeoutContext(ctx)
	result, err = this.db.ListAspectsWithControllingFunction(ctx, ancestors, descendants)
	if err != nil {
		code = http.StatusInternalServerError
	}
	return
}

func (this *Controller) ValidateAspect(ctx context.Context, aspect models.Aspect) (err error, code int) {
	//the hierarchy's aspect-class has to be resolved before it can be checked; dry-run
	//requests and imports reach this without passing SetAspect
	err, code = ResolveAspectClassIds(&aspect)
	if err != nil {
		return err, code
	}
	err, code = this.validateAspectClassOfHierarchy(ctx, aspect)
	if err != nil {
		return err, code
	}
	return this.validateAspect(ctx, aspect, true)
}

// validateAspectClassOfHierarchy checks the root's aspect-class, which after
// ResolveAspectClassIds is the aspect-class of every aspect in the hierarchy.
func (this *Controller) validateAspectClassOfHierarchy(ctx context.Context, aspect models.Aspect) (err error, code int) {
	if aspect.AspectClassId == "" {
		if this.config.AspectClassIdRequired {
			return errors.New("missing aspect class id in " + aspect.Id), http.StatusBadRequest
		}
		return nil, http.StatusOK
	}
	ctx, _ = getTimeoutContext(ctx)
	_, exists, err := this.db.GetAspectClass(ctx, aspect.AspectClassId)
	if err != nil {
		return err, http.StatusInternalServerError
	}
	if !exists {
		return errors.New("unknown aspect class id: " + aspect.AspectClassId), http.StatusBadRequest
	}
	return nil, http.StatusOK
}

func (this *Controller) validateAspect(ctx context.Context, aspect models.Aspect, checkDelete bool) (err error, code int) {
	if aspect.Id == "" {
		return errors.New("missing aspect id"), http.StatusBadRequest
	}
	if !strings.HasPrefix(aspect.Id, model.URN_PREFIX) {
		return errors.New("invalid aspect id"), http.StatusBadRequest
	}
	if aspect.Name == "" {
		return errors.New("missing aspect name"), http.StatusBadRequest
	}
	for _, sub := range aspect.SubAspects {
		err, code = this.validateAspect(ctx, sub, false)
		if err != nil {
			return err, code
		}
	}

	//check for deleted sub aspects; but only for the root aspect, to prevent errors when moving sub aspect
	if checkDelete {
		ctx, _ := getTimeoutContext(ctx)
		old, exists, err := this.db.GetAspectNode(ctx, aspect.Id)
		if err != nil {
			return err, http.StatusInternalServerError
		}
		if !exists {
			return nil, http.StatusOK
		}
		newDescendentNodesIds := getDescendentNodeIds(aspect)
		newDescendentsSet := map[string]bool{}
		for _, id := range newDescendentNodesIds {
			newDescendentsSet[id] = true
		}
		for _, id := range old.DescendentIds {
			if !newDescendentsSet[id] {
				isUsed, where, err := this.db.AspectIsUsed(ctx, id)
				if err != nil {
					return err, http.StatusInternalServerError
				}
				if isUsed {
					return errors.New("sub aspect " + id + " is still in use: " + strings.Join(where, ",")), http.StatusBadRequest
				}
			}
		}
	}
	return nil, http.StatusOK
}

func (this *Controller) ValidateAspectDelete(ctx context.Context, id string) (err error, code int) {
	ctx, _ = getTimeoutContext(ctx)
	aspect, exists, err := this.db.GetAspectNode(ctx, id)
	if !exists {
		//deleting nothing is ok
		return nil, http.StatusOK
	}
	if err != nil {
		return err, http.StatusInternalServerError
	}
	isUsed, where, err := this.db.AspectIsUsed(ctx, id)
	if isUsed {
		return errors.New("still in use: " + strings.Join(where, ",")), http.StatusBadRequest
	}
	for _, sub := range aspect.DescendentIds {
		isUsed, where, err = this.db.AspectIsUsed(ctx, sub)
		if isUsed {
			return errors.New("sub aspect " + sub + " is still in use: " + strings.Join(where, ",")), http.StatusBadRequest
		}
	}
	return nil, http.StatusOK
}

// DeleteAspects is the batch variant of DeleteAspect: all ids are checked before the first one is deleted.
func (this *Controller) DeleteAspects(ctx context.Context, token string, ids []string) (err error, code int) {
	ctx = this.withAudit(ctx, token)
	ids = removeDuplicates(ids)
	if len(ids) == 0 {
		return nil, http.StatusOK
	}
	err, code = this.requireAdminForBatchDelete(token)
	if err != nil {
		return err, code
	}
	err, code = validateEachForBatchDelete(ctx, ids, this.ValidateAspectDelete)
	if err != nil {
		return err, code
	}
	ctx, cancel := getBatchTimeoutContext(ctx)
	defer cancel()
	err = this.db.RemoveAspects(ctx, ids, withContext2(ctx, this.deleteAspectsSyncHandler))
	if err != nil {
		return err, http.StatusInternalServerError
	}
	return nil, http.StatusOK
}

func (this *Controller) deleteAspectsSyncHandler(ctx context.Context, aspects []models.Aspect, audit *models.AuditInfo) (err error) {
	ids := make([]string, 0, len(aspects))
	for _, aspect := range aspects {
		ctx, _ := getTimeoutContext(ctx)
		err = this.db.RemoveAspectNodesByRootId(ctx, aspect.Id)
		if err != nil {
			return err
		}
		ids = append(ids, aspect.Id)
	}
	return this.publisher.PublishAspectDeletes(aspects, this.auditOrSystem(audit))
}
