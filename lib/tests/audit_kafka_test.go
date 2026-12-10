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

package tests

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SENERGY-Platform/device-repository/v3/lib"
	"github.com/SENERGY-Platform/device-repository/v3/lib/api"
	"github.com/SENERGY-Platform/device-repository/v3/lib/client"
	"github.com/SENERGY-Platform/device-repository/v3/lib/configuration"
	"github.com/SENERGY-Platform/device-repository/v3/lib/controller"
	"github.com/SENERGY-Platform/device-repository/v3/lib/controller/publisher"
	"github.com/SENERGY-Platform/device-repository/v3/lib/database/mongo"
	"github.com/SENERGY-Platform/device-repository/v3/lib/model"
	"github.com/SENERGY-Platform/device-repository/v3/lib/tests/docker"
	"github.com/SENERGY-Platform/models/go/models"
	permclient "github.com/SENERGY-Platform/permissions-v2/pkg/client"
	"github.com/segmentio/kafka-go"
	"go.mongodb.org/mongo-driver/bson"
	mongodriver "go.mongodb.org/mongo-driver/mongo"
	mongooptions "go.mongodb.org/mongo-driver/mongo/options"
)

const auditTestUserId = "audit-user"

// auditTestJwt is a token of auditTestUserId. The services do not validate the signature of tokens.
var auditTestJwt = "Bearer " + base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`)) + "." +
	base64.RawURLEncoding.EncodeToString([]byte(`{"sub":"`+auditTestUserId+`","preferred_username":"audit","roles":["user"],"realm_access":{"roles":["user"]}}`)) + "." +
	base64.RawURLEncoding.EncodeToString([]byte("signature"))

// auditMessage is the part of the commands of the device, thing, graph and device-group topics that the audit tests read
type auditMessage struct {
	Command  string            `json:"command"`
	Id       string            `json:"id"`
	Audit    *models.AuditInfo `json:"audit"`
	Previous *struct {
		Id         string             `json:"id"`
		Name       string             `json:"name"`
		Attributes []models.Attribute `json:"attributes"`
	} `json:"previous"`
	Device      struct{ Name string } `json:"device"`
	Thing       struct{ Name string } `json:"thing"`
	DeviceGroup struct {
		Name string `json:"name"`
	} `json:"device_group"`
}

// requestIdTransport sends the current request id as X-Request-Id, if one is set
type requestIdTransport struct {
	id atomic.Pointer[string]
}

func (this *requestIdTransport) set(id string) { this.id.Store(&id) }

func (this *requestIdTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if id := this.id.Load(); id != nil && *id != "" {
		req = req.Clone(req.Context())
		req.Header.Set("X-Request-Id", *id)
	}
	return http.DefaultTransport.RoundTrip(req)
}

func listenToAuditTopic(t *testing.T, ctx context.Context, wg *sync.WaitGroup, config configuration.Config, topic string) *commandBuffer[auditMessage] {
	buffer := &commandBuffer[auditMessage]{match: func(cmd auditMessage, id string, command string) bool {
		return cmd.Id == id && cmd.Command == command
	}}
	reader := kafka.NewReader(kafka.ReaderConfig{
		Brokers:     []string{config.KafkaUrl},
		Topic:       topic,
		Partition:   0,
		StartOffset: kafka.FirstOffset,
		MaxWait:     100 * time.Millisecond,
		Logger:      slog.NewLogLogger(config.GetLogger().Handler(), slog.LevelDebug),
	})
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer reader.Close()
		for {
			msg, err := reader.ReadMessage(ctx)
			if errors.Is(err, context.Canceled) || errors.Is(err, io.EOF) {
				return
			}
			if err != nil {
				t.Log("error while reading topic "+topic+":", err)
				return
			}
			cmd := auditMessage{}
			if err = json.Unmarshal(msg.Value, &cmd); err == nil {
				buffer.add(cmd)
			}
		}
	}()
	return buffer
}

func expectAudit(t *testing.T, msg auditMessage, cause string) {
	t.Helper()
	if msg.Audit == nil {
		t.Fatalf("message has no audit: %#v", msg)
	}
	if msg.Audit.Actor.Id != auditTestUserId || msg.Audit.Actor.Type != models.AuditActorUser {
		t.Errorf("unexpected actor: %#v", msg.Audit.Actor)
	}
	if msg.Audit.RequestId == "" || msg.Audit.Time.IsZero() || msg.Audit.Cause != cause {
		t.Errorf("unexpected audit: %#v", msg.Audit)
	}
}

func TestAuditKafka(t *testing.T) {
	wg := &sync.WaitGroup{}
	defer wg.Wait()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	config, err := configuration.Load("./../../config.json")
	if err != nil {
		t.Fatal(err)
	}
	config.SyncLockDuration = time.Second.String()
	config.Debug = true
	config, err = docker.NewEnv(ctx, wg, config)
	if err != nil {
		t.Fatal(err)
	}

	//consume from the start, before the repository produces anything
	devices := listenToAuditTopic(t, ctx, wg, config, config.DeviceTopic)
	things := listenToAuditTopic(t, ctx, wg, config, config.ThingTopic)
	graphs := listenToAuditTopic(t, ctx, wg, config, config.GraphTopic)
	groups := listenToAuditTopic(t, ctx, wg, config, config.DeviceGroupTopic)

	if err = lib.Start(ctx, wg, config); err != nil {
		t.Fatal(err)
	}

	transport := &requestIdTransport{}
	c := client.NewClient("http://localhost:"+config.ServerPort, client.Options{HttpClient: &http.Client{Transport: transport}})
	bg := context.Background()

	protocol, err, _ := c.SetProtocol(bg, client.InternalAdminToken, models.Protocol{Name: "p", Handler: "p", ProtocolSegments: []models.ProtocolSegment{{Id: "ps", Name: "ps"}}})
	if err != nil {
		t.Fatal(err)
	}
	deviceType, err, _ := c.SetDeviceType(bg, client.InternalAdminToken, models.DeviceType{
		Name:     "dt",
		Services: []models.Service{{LocalId: "s1", Name: "s1", Interaction: models.REQUEST, ProtocolId: protocol.Id}},
	}, client.DeviceTypeUpdateOptions{})
	if err != nil {
		t.Fatal(err)
	}

	t.Run("device", func(t *testing.T) {
		transport.set("device-create-1")
		device, err, _ := c.CreateDevice(bg, auditTestJwt, models.Device{LocalId: "d1", Name: "d1", DeviceTypeId: deviceType.Id})
		if err != nil {
			t.Fatal(err)
		}
		generatedGroupId := model.DeviceIdToGeneratedDeviceGroupId(device.Id)

		t.Run("create has the actor, the request id and no previous", func(t *testing.T) {
			msg, err := devices.wait(device.Id, "PUT")
			if err != nil {
				t.Fatal(err)
			}
			expectAudit(t, msg, "")
			if msg.Previous != nil {
				t.Errorf("create must not have a previous state: %#v", msg.Previous)
			}
			if msg.Audit.RequestId != "device-create-1" {
				t.Errorf("the X-Request-Id of the request is not used: %v", msg.Audit.RequestId)
			}
		})

		t.Run("generated device-group of the create is a cascade of the same request", func(t *testing.T) {
			msg, err := groups.wait(generatedGroupId, "PUT")
			if err != nil {
				t.Fatal(err)
			}
			expectAudit(t, msg, models.AuditCauseCascade)
			if msg.Audit.RequestId != "device-create-1" || msg.Previous != nil {
				t.Errorf("%#v", msg)
			}
		})

		t.Run("update has the old state as previous", func(t *testing.T) {
			transport.set("device-update-1")
			device.Name = "d1-renamed"
			if _, err, _ = c.SetDevice(bg, auditTestJwt, device, model.DeviceUpdateOptions{}); err != nil {
				t.Fatal(err)
			}
			msg, err := devices.wait(device.Id, "PUT")
			if err != nil {
				t.Fatal(err)
			}
			expectAudit(t, msg, "")
			if msg.Previous == nil || msg.Previous.Name != "d1" || msg.Device.Name != "d1-renamed" || msg.Audit.RequestId != "device-update-1" {
				t.Errorf("%#v", msg)
			}
		})

		t.Run("delete has the deleted device as previous and cascades to the generated device-group", func(t *testing.T) {
			transport.set("device-delete-1")
			if err, _ = c.DeleteDevice(bg, auditTestJwt, device.Id); err != nil {
				t.Fatal(err)
			}
			msg, err := devices.wait(device.Id, "DELETE")
			if err != nil {
				t.Fatal(err)
			}
			expectAudit(t, msg, "")
			if msg.Previous == nil || msg.Previous.Id != device.Id || msg.Previous.Name != "d1-renamed" || msg.Audit.RequestId != "device-delete-1" {
				t.Errorf("%#v", msg)
			}
			//the group is changed by PUT while the device still exists in it; the last message of the device removal is the group delete
			groupMsg, err := groups.wait(generatedGroupId, "DELETE")
			if err != nil {
				t.Fatal(err)
			}
			expectAudit(t, groupMsg, models.AuditCauseCascade)
			if groupMsg.Audit.RequestId != "device-delete-1" || groupMsg.Previous == nil || groupMsg.Previous.Id != generatedGroupId {
				t.Errorf("%#v", groupMsg)
			}
		})
	})

	t.Run("device-group", func(t *testing.T) {
		device, err, _ := c.CreateDevice(bg, auditTestJwt, models.Device{LocalId: "d2", Name: "d2", DeviceTypeId: deviceType.Id})
		if err != nil {
			t.Fatal(err)
		}
		group, err, _ := c.SetDeviceGroup(bg, auditTestJwt, models.DeviceGroup{Name: "g1", DeviceIds: []string{device.Id}})
		if err != nil {
			t.Fatal(err)
		}
		msg, err := groups.wait(group.Id, "PUT")
		if err != nil {
			t.Fatal(err)
		}
		expectAudit(t, msg, "")
		if msg.Previous != nil {
			t.Errorf("create must not have a previous state: %#v", msg.Previous)
		}

		group.Name = "g1-renamed"
		if _, err, _ = c.SetDeviceGroup(bg, auditTestJwt, group); err != nil {
			t.Fatal(err)
		}
		msg, err = groups.wait(group.Id, "PUT")
		if err != nil {
			t.Fatal(err)
		}
		expectAudit(t, msg, "")
		if msg.Previous == nil || msg.Previous.Name != "g1" || msg.DeviceGroup.Name != "g1-renamed" {
			t.Errorf("%#v", msg)
		}

		if err, _ = c.DeleteDeviceGroup(bg, auditTestJwt, group.Id); err != nil {
			t.Fatal(err)
		}
		msg, err = groups.wait(group.Id, "DELETE")
		if err != nil {
			t.Fatal(err)
		}
		expectAudit(t, msg, "")
		if msg.Previous == nil || msg.Previous.Name != "g1-renamed" {
			t.Errorf("%#v", msg)
		}
	})

	t.Run("thing", func(t *testing.T) {
		thing, err, _ := c.SetThing(bg, auditTestJwt, models.Thing{Name: "t1"})
		if err != nil {
			t.Fatal(err)
		}
		msg, err := things.wait(thing.Id, "PUT")
		if err != nil {
			t.Fatal(err)
		}
		expectAudit(t, msg, "")
		if msg.Previous != nil {
			t.Errorf("create must not have a previous state: %#v", msg.Previous)
		}

		thing.Name = "t1-renamed"
		if thing, err, _ = c.SetThing(bg, auditTestJwt, thing); err != nil {
			t.Fatal(err)
		}
		msg, err = things.wait(thing.Id, "PUT")
		if err != nil {
			t.Fatal(err)
		}
		expectAudit(t, msg, "")
		if msg.Previous == nil || msg.Previous.Name != "t1" || msg.Thing.Name != "t1-renamed" {
			t.Errorf("%#v", msg)
		}

		if err, _ = c.DeleteThing(bg, auditTestJwt, thing.Id); err != nil {
			t.Fatal(err)
		}
		msg, err = things.wait(thing.Id, "DELETE")
		if err != nil {
			t.Fatal(err)
		}
		expectAudit(t, msg, "")
		if msg.Previous == nil || msg.Previous.Name != "t1-renamed" {
			t.Errorf("%#v", msg)
		}
	})

	t.Run("graph", func(t *testing.T) {
		graphName := func(attributes []models.Attribute) string {
			for _, a := range attributes {
				if a.Key == "name" {
					return a.Value
				}
			}
			return ""
		}
		graph, err, _ := c.SetGraph(bg, auditTestJwt, models.Graph{
			Attributes: []models.Attribute{{Key: "name", Value: "g1"}},
			Nodes:      []models.Node{{Id: "1"}, {Id: "2"}},
			Edges:      []models.Edge{{Id: "1->2", FromNodeId: "1", ToNodeId: "2", Weight: 100}},
		})
		if err != nil {
			t.Fatal(err)
		}
		msg, err := graphs.wait(graph.Id, "PUT")
		if err != nil {
			t.Fatal(err)
		}
		expectAudit(t, msg, "")
		if msg.Previous != nil {
			t.Errorf("create must not have a previous state: %#v", msg.Previous)
		}

		graph.Attributes = []models.Attribute{{Key: "name", Value: "g1-renamed"}}
		if graph, err, _ = c.SetGraph(bg, auditTestJwt, graph); err != nil {
			t.Fatal(err)
		}
		msg, err = graphs.wait(graph.Id, "PUT")
		if err != nil {
			t.Fatal(err)
		}
		expectAudit(t, msg, "")
		if msg.Previous == nil || graphName(msg.Previous.Attributes) != "g1" {
			t.Errorf("%#v", msg)
		}

		if err, _ = c.DeleteGraph(bg, auditTestJwt, graph.Id); err != nil {
			t.Fatal(err)
		}
		msg, err = graphs.wait(graph.Id, "DELETE")
		if err != nil {
			t.Fatal(err)
		}
		expectAudit(t, msg, "")
		if msg.Previous == nil || graphName(msg.Previous.Attributes) != "g1-renamed" {
			t.Errorf("%#v", msg)
		}
	})
}

// flakyPublisher fails the publishing of things and device-groups while failing is set
type flakyPublisher struct {
	*publisher.Publisher
	failing atomic.Bool
}

func (this *flakyPublisher) PublishThing(element models.Thing, audit *models.AuditInfo, previous *models.Thing) error {
	if this.failing.Load() {
		return errors.New("publish failed")
	}
	return this.Publisher.PublishThing(element, audit, previous)
}

func (this *flakyPublisher) PublishThingDelete(old models.Thing, audit *models.AuditInfo) error {
	if this.failing.Load() {
		return errors.New("publish failed")
	}
	return this.Publisher.PublishThingDelete(old, audit)
}

func (this *flakyPublisher) PublishThingDeletes(olds []models.Thing, audit *models.AuditInfo) error {
	if this.failing.Load() {
		return errors.New("publish failed")
	}
	return this.Publisher.PublishThingDeletes(olds, audit)
}

func (this *flakyPublisher) PublishDeviceGroup(element models.DeviceGroup, audit *models.AuditInfo, previous *models.DeviceGroup) error {
	if this.failing.Load() {
		return errors.New("publish failed")
	}
	return this.Publisher.PublishDeviceGroup(element, audit, previous)
}

// TestAuditKafkaRetry: a change whose publish fails is published by the sync loop later, with the audit information
// and the previous state of the change and not with those of the loop
func TestAuditKafkaRetry(t *testing.T) {
	wg := &sync.WaitGroup{}
	defer wg.Wait()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	config, err := configuration.Load("./../../config.json")
	if err != nil {
		t.Fatal(err)
	}
	config.SyncLockDuration = time.Second.String()
	config.Debug = true
	config, err = docker.NewEnv(ctx, wg, config)
	if err != nil {
		t.Fatal(err)
	}

	things := listenToAuditTopic(t, ctx, wg, config, config.ThingTopic)
	groups := listenToAuditTopic(t, ctx, wg, config, config.DeviceGroupTopic)

	//lib.Start with a publisher that can be made to fail
	db, err := mongo.New(config)
	if err != nil {
		t.Fatal(err)
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		<-ctx.Done()
		db.Disconnect()
	}()
	realPublisher, err := publisher.New(config, ctx)
	if err != nil {
		t.Fatal(err)
	}
	flaky := &flakyPublisher{Publisher: realPublisher}
	ctrl, err := controller.New(config, db, flaky, permclient.New(config.PermissionsV2Url))
	if err != nil {
		t.Fatal(err)
	}
	ctrl.StartSyncLoop(ctx, time.Second, time.Second)
	if err = api.Start(ctx, config, ctrl); err != nil {
		t.Fatal(err)
	}

	transport := &requestIdTransport{}
	c := client.NewClient("http://localhost:"+config.ServerPort, client.Options{HttpClient: &http.Client{Transport: transport}})
	bg := context.Background()

	t.Run("thing update", func(t *testing.T) {
		thing, err, _ := c.SetThing(bg, auditTestJwt, models.Thing{Name: "t1"})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = things.wait(thing.Id, "PUT"); err != nil {
			t.Fatal(err)
		}

		flaky.failing.Store(true)
		transport.set("thing-retry-1")
		thing.Name = "t1-renamed"
		if thing, err, _ = c.SetThing(bg, auditTestJwt, thing); err != nil {
			t.Fatal(err)
		}
		time.Sleep(3 * time.Second) //at least two runs of the sync loop fail
		flaky.failing.Store(false)

		msg, err := things.wait(thing.Id, "PUT")
		if err != nil {
			t.Fatal(err)
		}
		expectAudit(t, msg, "")
		if msg.Audit.RequestId != "thing-retry-1" || msg.Previous == nil || msg.Previous.Name != "t1" || msg.Thing.Name != "t1-renamed" {
			t.Errorf("%#v %#v", msg, msg.Audit)
		}
	})

	t.Run("device-group update", func(t *testing.T) {
		transport.set("")
		group, err, _ := c.SetDeviceGroup(bg, auditTestJwt, models.DeviceGroup{Name: "g1"})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = groups.wait(group.Id, "PUT"); err != nil {
			t.Fatal(err)
		}
		flaky.failing.Store(true)
		transport.set("group-retry-1")
		group.Name = "g1-renamed"
		if _, err, _ = c.SetDeviceGroup(bg, auditTestJwt, group); err != nil {
			t.Fatal(err)
		}
		time.Sleep(3 * time.Second)
		flaky.failing.Store(false)

		msg, err := groups.wait(group.Id, "PUT")
		if err != nil {
			t.Fatal(err)
		}
		expectAudit(t, msg, "")
		if msg.Audit.RequestId != "group-retry-1" || msg.Previous == nil || msg.Previous.Name != "g1" || msg.DeviceGroup.Name != "g1-renamed" {
			t.Errorf("%#v %#v", msg, msg.Audit)
		}
	})

	t.Run("thing batch delete", func(t *testing.T) {
		transport.set("")
		var ids []string
		for _, name := range []string{"b1", "b2", "b3"} {
			thing, err, _ := c.SetThing(bg, auditTestJwt, models.Thing{Name: name})
			if err != nil {
				t.Fatal(err)
			}
			if _, err = things.wait(thing.Id, "PUT"); err != nil {
				t.Fatal(err)
			}
			ids = append(ids, thing.Id)
		}
		flaky.failing.Store(true)
		transport.set("batch-retry-1")
		if err, _ := c.DeleteThings(bg, auditTestJwt, ids); err != nil {
			t.Fatal(err)
		}
		time.Sleep(3 * time.Second)
		flaky.failing.Store(false)

		for i, id := range ids {
			msg, err := things.wait(id, "DELETE")
			if err != nil {
				t.Fatal(err)
			}
			expectAudit(t, msg, "")
			if msg.Audit.RequestId != "batch-retry-1" || msg.Previous == nil || msg.Previous.Id != id || msg.Previous.Name != []string{"b1", "b2", "b3"}[i] {
				t.Errorf("%#v %#v %#v", msg, msg.Audit, msg.Previous)
			}
		}
	})

	t.Run("retry of a change without stored audit is a resync", func(t *testing.T) {
		transport.set("")
		thing := models.Thing{Id: "urn:infai:ses:thing:legacy", Name: "legacy", OwnerId: auditTestUserId}
		//written like before the audit block existed: unsynced, without sync_audit
		if err := db.SetThing(context.Background(), thing, func(models.Thing, model.SyncAudit[models.Thing]) error { return errors.New("publish failed") }); err != nil {
			t.Fatal(err)
		}
		driver, err := mongodriver.Connect(ctx, mongooptions.Client().ApplyURI(config.MongoUrl))
		if err != nil {
			t.Fatal(err)
		}
		defer driver.Disconnect(ctx)
		_, err = driver.Database(config.MongoDatabase).Collection(config.MongoThingCollection).UpdateOne(ctx,
			bson.M{"id": thing.Id}, bson.M{"$unset": bson.M{mongo.SyncAuditBson: "", mongo.SyncTokenBson: ""}})
		if err != nil {
			t.Fatal(err)
		}

		msg, err := things.wait(thing.Id, "PUT")
		if err != nil {
			t.Fatal(err)
		}
		if msg.Audit == nil || msg.Audit.Actor.Type != models.AuditActorSystem || msg.Audit.Cause != models.AuditCauseResync || msg.Audit.RequestId == "" {
			t.Errorf("a retry without stored audit must be a system resync: %#v", msg.Audit)
		}
		if msg.Previous != nil {
			t.Errorf("%#v", msg.Previous)
		}
	})
}
