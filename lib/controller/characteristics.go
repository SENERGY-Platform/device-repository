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

func (this *Controller) ListCharacteristics(ctx context.Context, listOptions model.CharacteristicListOptions) (result []models.Characteristic, total int64, err error, errCode int) {
	ctx, _ = getTimeoutContext(ctx)
	result, total, err = this.db.ListCharacteristics(ctx, listOptions)
	if err != nil {
		return result, total, err, http.StatusInternalServerError
	}
	return result, total, nil, http.StatusOK
}

func (this *Controller) setCharacteristicSyncHandler(ctx context.Context, c models.Characteristic, syncAudit model.SyncAudit[models.Characteristic]) (err error) {
	return this.publisher.PublishCharacteristic(c, this.auditOrSystem(syncAudit.Audit), syncAudit.Previous)
}

func (this *Controller) SetCharacteristic(ctx context.Context, token string, characteristic models.Characteristic) (result models.Characteristic, err error, code int) {
	ctx = this.withAudit(ctx, token)
	jwtToken, err := jwt.Parse(token)
	if err != nil {
		return result, err, http.StatusInternalServerError
	}
	if !jwtToken.IsAdmin() {
		return result, errors.New("token is not an admin"), http.StatusUnauthorized
	}
	//ensure ids
	characteristic.GenerateId()
	if !this.config.DisableStrictValidationForTesting {
		err, code = this.ValidateCharacteristics(ctx, characteristic)
		if err != nil {
			return result, err, code
		}
	}

	err = this.setCharacteristic(ctx, characteristic)
	if err != nil {
		return result, err, http.StatusInternalServerError
	}
	return characteristic, nil, http.StatusOK
}

func (this *Controller) setCharacteristic(ctx context.Context, characteristic models.Characteristic) (err error) {
	ctx, _ = getTimeoutContext(ctx)
	err = this.db.SetCharacteristic(ctx, characteristic, withContext2(ctx, this.setCharacteristicSyncHandler))
	return err
}

func (this *Controller) deleteCharacteristicSyncHandler(ctx context.Context, c models.Characteristic, syncAudit model.SyncAudit[models.Characteristic]) (err error) {
	return this.publisher.PublishCharacteristicDelete(c, this.auditOrSystem(syncAudit.Audit))
}

func (this *Controller) DeleteCharacteristic(ctx context.Context, token string, id string) (error, int) {
	ctx = this.withAudit(ctx, token)
	jwtToken, err := jwt.Parse(token)
	if err != nil {
		return err, http.StatusInternalServerError
	}
	if !jwtToken.IsAdmin() {
		return errors.New("token is not an admin"), http.StatusUnauthorized
	}
	err, code := this.ValidateCharacteristicDelete(ctx, id)
	if err != nil {
		return err, code
	}
	ctx, _ = getTimeoutContext(ctx)
	err = this.db.RemoveCharacteristic(ctx, id, withContext2(ctx, this.deleteCharacteristicSyncHandler))
	if err != nil {
		return err, http.StatusInternalServerError
	}
	return nil, http.StatusOK
}

func (this *Controller) GetCharacteristics(ctx context.Context, leafsOnly bool) (result []models.Characteristic, err error, code int) {
	ctx, _ = getTimeoutContext(ctx)
	result, err = this.db.ListAllCharacteristics(ctx)
	if err != nil {
		return result, err, http.StatusInternalServerError
	}
	if leafsOnly {
		result = getLeafCharacteristics(result)
	}
	return result, nil, http.StatusOK
}

func getLeafCharacteristics(list []models.Characteristic) (result []models.Characteristic) {
	for _, element := range list {
		if len(element.SubCharacteristics) == 0 {
			result = append(result, element)
		} else {
			result = append(result, getLeafCharacteristics(element.SubCharacteristics)...)
		}
	}
	return result
}

func (this *Controller) GetCharacteristic(ctx context.Context, id string) (result models.Characteristic, err error, errCode int) {
	ctx, _ = getTimeoutContext(ctx)
	result, exists, err := this.db.GetCharacteristic(ctx, id)
	if err != nil {
		return result, err, http.StatusInternalServerError
	}
	if !exists {
		return result, errors.New("not found"), http.StatusNotFound
	}
	return result, nil, http.StatusOK
}

func characteristicIdToBaseCharacteristic(characteristic models.Characteristic) (result map[string]models.Characteristic) {
	result = map[string]models.Characteristic{characteristic.Id: characteristic}
	for _, sub := range characteristic.SubCharacteristics {
		for key, _ := range characteristicIdToBaseCharacteristic(sub) {
			result[key] = characteristic
		}
	}
	return result
}

func (this *Controller) ValidateCharacteristics(ctx context.Context, characteristic models.Characteristic) (err error, code int) {
	ctx, _ = getTimeoutContext(ctx)
	knownCharacteristics, err := this.db.ListAllCharacteristics(ctx)
	if err != nil {
		return err, http.StatusInternalServerError
	}
	err, code = validateCharacteristicIdReuse(characteristic, knownCharacteristics)
	if err != nil {
		return err, code
	}
	return ValidateCharacteristicsWithoutDbAccess(characteristic)
}

func validateCharacteristicIdReuse(characteristic models.Characteristic, knownCharacteristics []models.Characteristic) (err error, code int) {
	usedCharacteristicIds := characteristicIdToBaseCharacteristic(characteristic)
	for _, e := range knownCharacteristics {
		existingSubCharacteristics := characteristicIdToBaseCharacteristic(e)
		for usedSubId, _ := range usedCharacteristicIds {
			if existingBaseCharacteristic, found := existingSubCharacteristics[usedSubId]; found && existingBaseCharacteristic.Id != characteristic.Id {
				return errors.New("characteristic references existing sub characteristic"), http.StatusBadRequest
			}
		}
	}
	return nil, http.StatusOK
}

func ValidateCharacteristicsWithoutDbAccess(characteristic models.Characteristic) (err error, code int) {
	if characteristic.Id == "" {
		return errors.New("missing characteristic id"), http.StatusBadRequest
	}
	if characteristic.Name == "" {
		return errors.New("missing characteristic name"), http.StatusBadRequest
	}

	if characteristic.Type != models.String &&
		characteristic.Type != models.Integer &&
		characteristic.Type != models.Float &&
		characteristic.Type != models.Boolean &&
		characteristic.Type != models.List &&
		characteristic.Type != models.Structure {
		return errors.New("wrong characteristic type"), http.StatusBadRequest
	}

	err, code = validateSubCharacteristics(characteristic.SubCharacteristics)
	if err != nil {
		return err, code
	}

	return nil, http.StatusOK
}

func validateSubCharacteristics(characteristics []models.Characteristic) (error, int) {
	knownName := map[string]bool{}
	for _, characteristic := range characteristics {
		if knownName[characteristic.Name] {
			return errors.New("duplicate sub characteristic name: " + characteristic.Name), http.StatusBadRequest
		}
		knownName[characteristic.Name] = true
		err, code := ValidateCharacteristicsWithoutDbAccess(characteristic)
		if err != nil {
			return err, code
		}
	}
	return nil, http.StatusOK
}

func (this *Controller) ValidateCharacteristicDelete(ctx context.Context, id string) (err error, code int) {
	ctx, _ = getTimeoutContext(ctx)
	isUsed, where, err := this.db.CharacteristicIsUsed(ctx, id)
	if err != nil {
		return err, http.StatusInternalServerError
	}
	if isUsed {
		return errors.New("still in use: " + strings.Join(where, ",")), http.StatusBadRequest
	}
	return nil, http.StatusOK
}

// DeleteCharacteristics is the batch variant of DeleteCharacteristic: all ids are checked before the first one is deleted.
func (this *Controller) DeleteCharacteristics(ctx context.Context, token string, ids []string) (err error, code int) {
	ctx = this.withAudit(ctx, token)
	ids = removeDuplicates(ids)
	if len(ids) == 0 {
		return nil, http.StatusOK
	}
	err, code = this.requireAdminForBatchDelete(token)
	if err != nil {
		return err, code
	}
	err, code = validateEachForBatchDelete(ctx, ids, this.ValidateCharacteristicDelete)
	if err != nil {
		return err, code
	}
	ctx, cancel := getBatchTimeoutContext(ctx)
	defer cancel()
	err = this.db.RemoveCharacteristics(ctx, ids, withContext2(ctx, this.deleteCharacteristicsSyncHandler))
	if err != nil {
		return err, http.StatusInternalServerError
	}
	return nil, http.StatusOK
}

func (this *Controller) deleteCharacteristicsSyncHandler(ctx context.Context, elements []models.Characteristic, audit *models.AuditInfo) error {
	ids := make([]string, 0, len(elements))
	for _, element := range elements {
		ids = append(ids, element.Id)
	}
	return this.publisher.PublishCharacteristicDeletes(elements, this.auditOrSystem(audit))
}
