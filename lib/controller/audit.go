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

	"github.com/SENERGY-Platform/device-repository/v3/lib/model"
	"github.com/SENERGY-Platform/models/go/models"
	permmodel "github.com/SENERGY-Platform/permissions-v2/pkg/model"
	"github.com/google/uuid"
)

// withAudit attaches the audit information of a change that the holder of the token triggers to ctx.
// The database layer stores it together with the written document, the sync handlers publish it.
// The request id is the one of the incoming http request, a new one if the call does not come from one.
// A ctx that already carries the audit information of a cascade keeps it: the change is the consequence of another one.
func (this *Controller) withAudit(ctx context.Context, token string) context.Context {
	if existing := model.AuditInfoFromContext(ctx); existing != nil && existing.Cause == models.AuditCauseCascade {
		return ctx
	}
	requestId := model.RequestIdFromContext(ctx)
	if requestId == "" {
		requestId = uuid.NewString()
	}
	actor, err := models.AuditActorFromJwt(token)
	if err != nil {
		//the token is checked by the permission checks; the log never contains the token
		this.logger.Warn("unable to read the actor of an audit entry from the token", "error", err)
		actor = models.AuditActor{Type: models.AuditActorUnknown}
	}
	info := models.AuditInfo{Time: model.AuditTime(), Actor: actor, RequestId: requestId}
	return withRequestId(model.WithAuditInfo(ctx, info), requestId)
}

// cascadeContext is the context for changes that a sync handler causes in other resources: they carry the audit
// information of the change that caused them, marked as cascade. Without stored audit information, which is the case for
// documents written before the audit block existed, they are changes of the system.
func (this *Controller) cascadeContext(ctx context.Context, audit *models.AuditInfo) context.Context {
	info := this.auditOrSystem(audit).AsCascade()
	return withRequestId(model.WithAuditInfo(ctx, info), info.RequestId)
}

// auditOrSystem returns the audit information to publish: the stored one or, for a change without one, which is the
// retry of a change that was written before the audit block existed, a resync of the stored state.
// A handler calls it once and passes the result to cascadeContext and to the publisher, so that the change
// and its consequences carry the same request id.
func (this *Controller) auditOrSystem(audit *models.AuditInfo) *models.AuditInfo {
	if audit != nil {
		return audit
	}
	info := models.ResyncAuditInfo(uuid.NewString())
	info.Time = info.Time.Truncate(1e6)
	return &info
}

// withRequestId forwards the request id to the permissions-v2 client, which sends it as X-Request-Id.
func withRequestId(ctx context.Context, requestId string) context.Context {
	return permmodel.ContextWithRequestId(model.WithRequestId(ctx, requestId), requestId)
}
