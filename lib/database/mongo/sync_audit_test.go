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
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/SENERGY-Platform/device-repository/v3/lib/configuration"
	"github.com/SENERGY-Platform/device-repository/v3/lib/model"
	"github.com/SENERGY-Platform/device-repository/v3/lib/tests/docker"
	"github.com/SENERGY-Platform/models/go/models"
	"go.mongodb.org/mongo-driver/bson"
)

func TestSyncAudit(t *testing.T) {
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

	auditCtx := func(requestId string) context.Context {
		return model.WithAuditInfo(ctx, models.AuditInfo{
			Time:      model.AuditTime(),
			Actor:     models.AuditActor{Type: models.AuditActorUser, Id: "user-1"},
			RequestId: requestId,
		})
	}
	type call struct {
		protocol models.Protocol
		audit    model.SyncAudit[models.Protocol]
	}
	var calls []call
	record := func(p models.Protocol, a model.SyncAudit[models.Protocol]) error {
		calls = append(calls, call{p, a})
		return nil
	}
	fail := func(models.Protocol, model.SyncAudit[models.Protocol]) error { return errors.New("kafka down") }
	rawDoc := func(id string) bson.M {
		doc := bson.M{}
		if err := m.protocolCollection().FindOne(ctx, bson.M{ProtocolBson.Id: id}).Decode(&doc); err != nil {
			t.Fatal(err)
		}
		return doc
	}

	t.Run("create has an audit and no previous", func(t *testing.T) {
		calls = nil
		if err := m.SetProtocol(auditCtx("r-create"), models.Protocol{Id: "p1", Name: "n1", Handler: "h"}, record); err != nil {
			t.Fatal(err)
		}
		if len(calls) != 1 {
			t.Fatal(calls)
		}
		a := calls[0].audit
		if a.Previous != nil {
			t.Errorf("create must not have a previous state: %#v", a.Previous)
		}
		if a.Audit == nil || a.Audit.RequestId != "r-create" || a.Audit.Actor.Id != "user-1" {
			t.Errorf("%#v", a.Audit)
		}
		if _, ok := rawDoc("p1")[SyncAuditBson]; ok {
			t.Error("sync_audit must be removed once the document is synced")
		}
	})

	t.Run("update has the replaced document as previous and keeps the _id", func(t *testing.T) {
		calls = nil
		idBefore := rawDoc("p1")["_id"]
		if err := m.SetProtocol(auditCtx("r-update"), models.Protocol{Id: "p1", Name: "n2", Handler: "h"}, record); err != nil {
			t.Fatal(err)
		}
		if len(calls) != 1 {
			t.Fatal(calls)
		}
		a := calls[0].audit
		if a.Previous == nil || a.Previous.Name != "n1" || a.Previous.Id != "p1" {
			t.Errorf("%#v", a.Previous)
		}
		if a.Audit == nil || a.Audit.RequestId != "r-update" {
			t.Errorf("%#v", a.Audit)
		}
		doc := rawDoc("p1")
		if doc["_id"] != idBefore {
			t.Errorf("_id changed: %v %v", idBefore, doc["_id"])
		}
		if doc[ProtocolBson.Name] != "n2" {
			t.Error(doc)
		}
	})

	t.Run("failed publish keeps audit and previous for the retry", func(t *testing.T) {
		calls = nil
		if err := m.SetProtocol(auditCtx("r-retry"), models.Protocol{Id: "p1", Name: "n3", Handler: "h"}, fail); err != nil {
			t.Fatal(err)
		}
		if _, ok := rawDoc("p1")[SyncAuditBson]; !ok {
			t.Fatal("sync_audit was dropped although the publish failed")
		}
		time.Sleep(2 * time.Second)
		if err := m.RetryProtocolSync(time.Second, record, record); err != nil {
			t.Fatal(err)
		}
		if len(calls) != 1 {
			t.Fatal(calls)
		}
		a := calls[0].audit
		if calls[0].protocol.Name != "n3" || a.Previous == nil || a.Previous.Name != "n2" || a.Audit == nil || a.Audit.RequestId != "r-retry" {
			t.Errorf("%#v %#v %#v", calls[0].protocol, a.Previous, a.Audit)
		}
		if _, ok := rawDoc("p1")[SyncAuditBson]; ok {
			t.Error("sync_audit must be removed after the retry")
		}
	})

	t.Run("delete has the deleted document as previous, also in the retry", func(t *testing.T) {
		calls = nil
		if err := m.RemoveProtocol(auditCtx("r-delete"), "p1", fail); err != nil {
			t.Fatal(err)
		}
		time.Sleep(2 * time.Second)
		if err := m.RetryProtocolSync(time.Second, record, record); err != nil {
			t.Fatal(err)
		}
		if len(calls) != 1 {
			t.Fatal(calls)
		}
		a := calls[0].audit
		if a.Previous == nil || a.Previous.Name != "n3" || a.Audit == nil || a.Audit.RequestId != "r-delete" {
			t.Errorf("%#v %#v", a.Previous, a.Audit)
		}
		_, exists, err := m.GetProtocol(ctx, "p1")
		if err != nil || exists {
			t.Error(err, exists)
		}
	})

	t.Run("write after a delete mark does not take the deleted document as previous", func(t *testing.T) {
		calls = nil
		if err := m.SetProtocol(auditCtx("r-a"), models.Protocol{Id: "p2", Name: "x", Handler: "h"}, record); err != nil {
			t.Fatal(err)
		}
		if err := m.RemoveProtocol(auditCtx("r-b"), "p2", fail); err != nil {
			t.Fatal(err)
		}
		calls = nil
		if err := m.SetProtocol(auditCtx("r-c"), models.Protocol{Id: "p2", Name: "y", Handler: "h"}, record); err != nil {
			t.Fatal(err)
		}
		if len(calls) != 1 || calls[0].audit.Previous != nil {
			t.Errorf("%#v %#v", calls, calls[0].audit.Previous)
		}
	})

	t.Run("write without audit in the context has no audit block", func(t *testing.T) {
		calls = nil
		if err := m.SetProtocol(ctx, models.Protocol{Id: "p3", Name: "z", Handler: "h"}, record); err != nil {
			t.Fatal(err)
		}
		if len(calls) != 1 || calls[0].audit.Audit != nil || calls[0].audit.Previous != nil {
			t.Errorf("%#v", calls)
		}
	})

	t.Run("the sync of a write does not mark a later write of the same second as synced", func(t *testing.T) {
		calls = nil
		//the second write happens while the sync handler of the first one runs, so that both have the same sync_unix_timestamp
		err := m.SetProtocol(auditCtx("r-first"), models.Protocol{Id: "p4", Name: "first", Handler: "h"}, func(models.Protocol, model.SyncAudit[models.Protocol]) error {
			return m.SetProtocol(auditCtx("r-second"), models.Protocol{Id: "p4", Name: "second", Handler: "h"}, fail)
		})
		if err != nil {
			t.Fatal(err)
		}
		doc := rawDoc("p4")
		if todo, _ := doc[SyncTodoBson].(bool); !todo {
			t.Fatalf("the later write was marked as synced: %v", doc)
		}
		stored, ok := doc[SyncAuditBson].(bson.M)
		if !ok {
			t.Fatalf("sync_audit of the later write was removed: %v", doc)
		}
		if audit, _ := stored["audit"].(bson.M); audit["requestid"] != "r-second" {
			t.Errorf("%v", stored)
		}
		time.Sleep(2 * time.Second)
		if err = m.RetryProtocolSync(time.Second, record, record); err != nil {
			t.Fatal(err)
		}
		if len(calls) != 1 || calls[0].protocol.Name != "second" || calls[0].audit.Audit == nil || calls[0].audit.Audit.RequestId != "r-second" ||
			calls[0].audit.Previous == nil || calls[0].audit.Previous.Name != "first" {
			t.Errorf("%#v", calls)
		}
	})
}
