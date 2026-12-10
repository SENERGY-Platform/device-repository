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
	"net/http"

	"github.com/SENERGY-Platform/device-repository/v3/lib/model"
	"github.com/SENERGY-Platform/models/go/models"
	"github.com/SENERGY-Platform/service-commons/pkg/jwt"
)

func (this *Controller) ReadProtocol(ctx context.Context, id string, token string) (result models.Protocol, err error, errCode int) {
	ctx, _ = getTimeoutContext(ctx)
	protocol, exists, err := this.db.GetProtocol(ctx, id)
	if err != nil {
		return result, err, http.StatusInternalServerError
	}
	if !exists {
		return result, errors.New("not found"), http.StatusNotFound
	}
	return protocol, nil, http.StatusOK
}

func (this *Controller) ListProtocols(ctx context.Context, token string, limit int64, offset int64, sort string) (result []models.Protocol, err error, errCode int) {
	ctx, _ = getTimeoutContext(ctx)
	result, err = this.db.ListProtocols(ctx, limit, offset, sort)
	return
}

func (this *Controller) ValidateProtocol(ctx context.Context, protocol models.Protocol) (err error, code int) {
	if protocol.Id == "" {
		return errors.New("missing protocol id"), http.StatusBadRequest
	}
	if protocol.Name == "" {
		return errors.New("missing protocol name"), http.StatusBadRequest
	}
	if protocol.Handler == "" {
		return errors.New("missing protocol handler"), http.StatusBadRequest
	}
	if len(protocol.ProtocolSegments) == 0 {
		return errors.New("expect at least one protocol-segment"), http.StatusBadRequest
	}
	exists := map[string]bool{}
	for _, segment := range protocol.ProtocolSegments {
		if segment.Id == "" {
			return errors.New("missing protocol-segment id"), http.StatusBadRequest
		}
		if segment.Name == "" {
			return errors.New("missing protocol-segment name"), http.StatusBadRequest
		}
		if _, found := exists[segment.Name]; found {
			return errors.New("repeated protocol-segment name"), http.StatusBadRequest
		}
		exists[segment.Name] = true
	}
	return nil, http.StatusOK
}

func (this *Controller) SetProtocol(ctx context.Context, token string, p models.Protocol) (result models.Protocol, err error, errCode int) {
	ctx = this.withAudit(ctx, token)
	jwtToken, err := jwt.Parse(token)
	if err != nil {
		return result, err, http.StatusInternalServerError
	}
	if !jwtToken.IsAdmin() {
		return result, errors.New("token is not an admin"), http.StatusUnauthorized
	}

	//ensure ids
	p.GenerateId()
	if !this.config.DisableStrictValidationForTesting {
		err, code := this.ValidateProtocol(ctx, p)
		if err != nil {
			return result, err, code
		}
	}
	err = this.setProtocol(ctx, p)
	if err != nil {
		return result, err, http.StatusInternalServerError
	}
	return p, nil, http.StatusOK
}

func (this *Controller) DeleteProtocol(ctx context.Context, token string, id string) (err error, code int) {
	ctx = this.withAudit(ctx, token)
	jwtToken, err := jwt.Parse(token)
	if err != nil {
		return err, http.StatusInternalServerError
	}
	if !jwtToken.IsAdmin() {
		return errors.New("token is not an admin"), http.StatusUnauthorized
	}
	err = this.deleteProtocol(ctx, id)
	if err != nil {
		return err, http.StatusInternalServerError
	}
	return nil, http.StatusOK
}

func (this *Controller) setProtocolSyncHandler(ctx context.Context, protocol models.Protocol, syncAudit model.SyncAudit[models.Protocol]) (err error) {
	return this.publisher.PublishProtocol(protocol, this.auditOrSystem(syncAudit.Audit), syncAudit.Previous)
}

func (this *Controller) setProtocol(ctx context.Context, protocol models.Protocol) (err error) {
	ctx, _ = getTimeoutContext(ctx)
	return this.db.SetProtocol(ctx, protocol, withContext2(ctx, this.setProtocolSyncHandler))
}

func (this *Controller) deleteProtocolSyncHandler(ctx context.Context, protocol models.Protocol, syncAudit model.SyncAudit[models.Protocol]) (err error) {
	return this.publisher.PublishProtocolDelete(protocol, this.auditOrSystem(syncAudit.Audit))
}

func (this *Controller) deleteProtocol(ctx context.Context, id string) error {
	ctx, _ = getTimeoutContext(ctx)
	return this.db.RemoveProtocol(ctx, id, withContext2(ctx, this.deleteProtocolSyncHandler))
}

// DeleteProtocols is the batch variant of DeleteProtocol: all ids are checked before the first one is deleted.
func (this *Controller) DeleteProtocols(ctx context.Context, token string, ids []string) (err error, code int) {
	ctx = this.withAudit(ctx, token)
	ids = removeDuplicates(ids)
	if len(ids) == 0 {
		return nil, http.StatusOK
	}
	err, code = this.requireAdminForBatchDelete(token)
	if err != nil {
		return err, code
	}
	ctx, cancel := getBatchTimeoutContext(ctx)
	defer cancel()
	err = this.db.RemoveProtocols(ctx, ids, withContext2(ctx, this.deleteProtocolsSyncHandler))
	if err != nil {
		return err, http.StatusInternalServerError
	}
	return nil, http.StatusOK
}

func (this *Controller) deleteProtocolsSyncHandler(ctx context.Context, elements []models.Protocol, audit *models.AuditInfo) error {
	ids := make([]string, 0, len(elements))
	for _, element := range elements {
		ids = append(ids, element.Id)
	}
	return this.publisher.PublishProtocolDeletes(elements, this.auditOrSystem(audit))
}
