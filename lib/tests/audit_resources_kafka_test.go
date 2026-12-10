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
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/SENERGY-Platform/device-repository/v3/lib"
	"github.com/SENERGY-Platform/device-repository/v3/lib/client"
	"github.com/SENERGY-Platform/device-repository/v3/lib/configuration"
	"github.com/SENERGY-Platform/device-repository/v3/lib/model"
	"github.com/SENERGY-Platform/device-repository/v3/lib/tests/docker"
	"github.com/SENERGY-Platform/models/go/models"
)

// TestAuditKafkaResources: the create, update and delete messages of the remaining resources carry audit and previous.
func TestAuditKafkaResources(t *testing.T) {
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

	type resource struct {
		name  string
		topic string
		token string
		//set creates the resource if id is empty; it answers the id
		set func(c client.Interface, token string, id string, name string) (string, error)
		del func(c client.Interface, token string, id string) error
	}
	bg := context.Background()
	var protocolId string //set before the device-types are created
	resources := []resource{
		{"hub", config.HubTopic, auditTestJwt,
			func(c client.Interface, token string, id string, name string) (string, error) {
				r, err, _ := c.SetHub(bg, token, models.Hub{Id: id, Name: name}, client.HubUpdateOptions{})
				return r.Id, err
			},
			func(c client.Interface, token string, id string) error {
				err, _ := c.DeleteHub(bg, token, id)
				return err
			}},
		{"location", config.LocationTopic, auditTestJwt,
			func(c client.Interface, token string, id string, name string) (string, error) {
				r, err, _ := c.SetLocation(bg, token, models.Location{Id: id, Name: name})
				return r.Id, err
			},
			func(c client.Interface, token string, id string) error {
				err, _ := c.DeleteLocation(bg, token, id)
				return err
			}},
		{"protocol", config.ProtocolTopic, client.InternalAdminToken,
			func(c client.Interface, token string, id string, name string) (string, error) {
				r, err, _ := c.SetProtocol(bg, token, models.Protocol{Id: id, Name: name, Handler: "h", ProtocolSegments: []models.ProtocolSegment{{Id: "ps", Name: "ps"}}})
				return r.Id, err
			},
			func(c client.Interface, token string, id string) error {
				err, _ := c.DeleteProtocol(bg, token, id)
				return err
			}},
		{"device-type", config.DeviceTypeTopic, client.InternalAdminToken,
			func(c client.Interface, token string, id string, name string) (string, error) {
				r, err, _ := c.SetDeviceType(bg, token, models.DeviceType{Id: id, Name: name, Services: []models.Service{{LocalId: "s1", Name: "s1", Interaction: models.REQUEST, ProtocolId: protocolId}}}, client.DeviceTypeUpdateOptions{})
				return r.Id, err
			},
			func(c client.Interface, token string, id string) error {
				err, _ := c.DeleteDeviceType(bg, token, id)
				return err
			}},
		{"characteristic", config.CharacteristicTopic, client.InternalAdminToken,
			func(c client.Interface, token string, id string, name string) (string, error) {
				if id == "" {
					id = "urn:infai:ses:characteristic:audit-test"
				}
				r, err, _ := c.SetCharacteristic(bg, token, models.Characteristic{Id: id, Name: name, Type: models.String})
				return r.Id, err
			},
			func(c client.Interface, token string, id string) error {
				err, _ := c.DeleteCharacteristic(bg, token, id)
				return err
			}},
		{"concept", config.ConceptTopic, client.InternalAdminToken,
			func(c client.Interface, token string, id string, name string) (string, error) {
				if id == "" {
					id = "urn:infai:ses:concept:audit-test"
				}
				r, err, _ := c.SetConcept(bg, token, models.Concept{Id: id, Name: name})
				return r.Id, err
			},
			func(c client.Interface, token string, id string) error {
				//a concept can only be deleted without the functions that were created for it
				functions, _, err, _ := c.ListFunctions(bg, model.FunctionListOptions{ConceptIds: []string{id}})
				if err != nil {
					return err
				}
				for _, function := range functions {
					if err, _ = c.DeleteFunction(bg, token, function.Id); err != nil {
						return err
					}
				}
				err, _ = c.DeleteConcept(bg, token, id)
				return err
			}},
		{"aspect", config.AspectTopic, client.InternalAdminToken,
			func(c client.Interface, token string, id string, name string) (string, error) {
				if id == "" {
					id = "urn:infai:ses:aspect:audit-test"
				}
				r, err, _ := c.SetAspect(bg, token, models.Aspect{Id: id, Name: name})
				return r.Id, err
			},
			func(c client.Interface, token string, id string) error {
				err, _ := c.DeleteAspect(bg, token, id)
				return err
			}},
		{"aspect-class", config.AspectClassTopic, client.InternalAdminToken,
			func(c client.Interface, token string, id string, name string) (string, error) {
				if id == "" {
					id = "urn:infai:ses:aspect-class:audit-test"
				}
				r, err, _ := c.SetAspectClass(bg, token, models.AspectClass{Id: id, Name: name})
				return r.Id, err
			},
			func(c client.Interface, token string, id string) error {
				err, _ := c.DeleteAspectClass(bg, token, id)
				return err
			}},
		{"function", config.FunctionTopic, client.InternalAdminToken,
			func(c client.Interface, token string, id string, name string) (string, error) {
				if id == "" {
					id = models.URN_PREFIX + "controlling-function:audit-test"
				}
				r, err, _ := c.SetFunction(bg, token, models.Function{Id: id, Name: name, RdfType: models.SES_ONTOLOGY_CONTROLLING_FUNCTION})
				return r.Id, err
			},
			func(c client.Interface, token string, id string) error {
				err, _ := c.DeleteFunction(bg, token, id)
				return err
			}},
		{"device-class", config.DeviceClassTopic, client.InternalAdminToken,
			func(c client.Interface, token string, id string, name string) (string, error) {
				if id == "" {
					id = "urn:infai:ses:device-class:audit-test"
				}
				r, err, _ := c.SetDeviceClass(bg, token, models.DeviceClass{Id: id, Name: name})
				return r.Id, err
			},
			func(c client.Interface, token string, id string) error {
				err, _ := c.DeleteDeviceClass(bg, token, id)
				return err
			}},
	}

	buffers := map[string]*commandBuffer[auditMessage]{}
	for _, r := range resources {
		buffers[r.name] = listenToAuditTopic(t, ctx, wg, config, r.topic)
	}
	if err = lib.Start(ctx, wg, config); err != nil {
		t.Fatal(err)
	}
	transport := &requestIdTransport{}
	c := client.NewClient("http://localhost:"+config.ServerPort, client.Options{HttpClient: &http.Client{Transport: transport}})
	protocol, err, _ := c.SetProtocol(bg, client.InternalAdminToken, models.Protocol{Name: "setup", Handler: "setup", ProtocolSegments: []models.ProtocolSegment{{Id: "ps", Name: "ps"}}})
	if err != nil {
		t.Fatal(err)
	}
	protocolId = protocol.Id

	for _, r := range resources {
		t.Run(r.name, func(t *testing.T) {
			buffer := buffers[r.name]
			expect := func(msg auditMessage, requestId string) {
				t.Helper()
				if msg.Audit == nil || msg.Audit.Actor.Id == "" || msg.Audit.Actor.Type != models.AuditActorUser && msg.Audit.Actor.Type != models.AuditActorService {
					t.Fatalf("unexpected audit: %#v", msg.Audit)
				}
				if msg.Audit.RequestId != requestId || msg.Audit.Time.IsZero() || msg.Audit.Cause != "" {
					t.Errorf("unexpected audit: %#v", msg.Audit)
				}
			}

			transport.set(r.name + "-create")
			id, err := r.set(c, r.token, "", r.name+"-1")
			if err != nil {
				t.Fatal(err)
			}
			msg, err := buffer.wait(id, "PUT")
			if err != nil {
				t.Fatal(err)
			}
			expect(msg, r.name+"-create")
			if msg.Previous != nil {
				t.Errorf("create must not have a previous state: %#v", msg.Previous)
			}

			transport.set(r.name + "-update")
			if _, err = r.set(c, r.token, id, r.name+"-2"); err != nil {
				t.Fatal(err)
			}
			msg, err = buffer.wait(id, "PUT")
			if err != nil {
				t.Fatal(err)
			}
			expect(msg, r.name+"-update")
			if msg.Previous == nil || msg.Previous.Id != id || msg.Previous.Name != r.name+"-1" {
				t.Errorf("unexpected previous state: %#v", msg.Previous)
			}

			transport.set(r.name + "-delete")
			if err = r.del(c, r.token, id); err != nil {
				t.Fatal(err)
			}
			msg, err = buffer.wait(id, "DELETE")
			if err != nil {
				t.Fatal(err)
			}
			expect(msg, r.name+"-delete")
			if msg.Previous == nil || msg.Previous.Id != id || msg.Previous.Name != r.name+"-2" {
				t.Errorf("unexpected previous state: %#v", msg.Previous)
			}
		})
	}
}
