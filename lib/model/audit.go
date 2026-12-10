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

package model

import (
	"context"
	"time"

	"github.com/SENERGY-Platform/models/go/models"
)

// SyncAudit is what a sync handler publishes next to the resource: who triggered the change and the state before it.
// For deletes Previous is the deleted element itself. Audit is nil for documents that were written without audit
// information (before the audit block existed, migrations, mirror); the handlers then publish a system actor.
type SyncAudit[T any] struct {
	Audit    *models.AuditInfo
	Previous *T
}

type auditContextKey struct{}
type requestIdContextKey struct{}

// WithAuditInfo attaches the audit information of the running change to ctx. The database layer stores it
// together with the written document.
func WithAuditInfo(ctx context.Context, info models.AuditInfo) context.Context {
	return context.WithValue(ctx, auditContextKey{}, &info)
}

// AuditInfoFromContext returns the audit information attached with WithAuditInfo or nil.
func AuditInfoFromContext(ctx context.Context) *models.AuditInfo {
	info, _ := ctx.Value(auditContextKey{}).(*models.AuditInfo)
	return info
}

// WithRequestId attaches the id of the incoming http request (header X-Request-Id or a generated one) to ctx.
func WithRequestId(ctx context.Context, requestId string) context.Context {
	return context.WithValue(ctx, requestIdContextKey{}, requestId)
}

// RequestIdFromContext returns the id attached with WithRequestId or an empty string.
func RequestIdFromContext(ctx context.Context) string {
	id, _ := ctx.Value(requestIdContextKey{}).(string)
	return id
}

// AuditTime is the time stamp of audit information. Mongo stores milliseconds, a retry of the publish
// reads the stored block; truncating here keeps the first and the repeated message identical.
func AuditTime() time.Time {
	return time.Now().UTC().Truncate(time.Millisecond)
}
