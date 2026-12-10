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

package publisher

import (
	"context"
	"encoding/json"
	"runtime/debug"
	"time"

	"github.com/SENERGY-Platform/models/go/models"
	"github.com/segmentio/kafka-go"
)

type ThingCommand struct {
	Command string       `json:"command"`
	Id      string       `json:"id"`
	Thing   models.Thing `json:"thing"`

	// Audit says who triggered the change and when. Previous is the state before the change, it is empty for new resources.
	Audit    *models.AuditInfo `json:"audit,omitempty"`
	Previous *models.Thing     `json:"previous,omitempty"`
}

func (this *Publisher) PublishThing(thing models.Thing, audit *models.AuditInfo, previous *models.Thing) (err error) {
	cmd := ThingCommand{Command: "PUT", Id: thing.Id, Thing: thing, Audit: audit, Previous: previous}
	return this.PublishThingCommand(cmd)
}

func (this *Publisher) PublishThingDelete(old models.Thing, audit *models.AuditInfo) error {
	cmd := ThingCommand{Command: "DELETE", Id: old.Id, Audit: audit, Previous: &old}
	return this.PublishThingCommand(cmd)
}

func (this *Publisher) PublishThingCommand(cmd ThingCommand) error {
	this.config.GetLogger().Debug("publish thing command", "command", cmd)
	message, err := json.Marshal(cmd)
	if err != nil {
		debug.PrintStack()
		return err
	}
	err = this.things.WriteMessages(
		context.Background(),
		kafka.Message{
			Key:   []byte(cmd.Id),
			Value: message,
			Time:  time.Now(),
		},
	)
	if err != nil {
		debug.PrintStack()
	}
	return err
}

// PublishThingDeletes publishes the same messages as PublishThingDelete would for each element, but with a single write.
func (this *Publisher) PublishThingDeletes(olds []models.Thing, audit *models.AuditInfo) error {
	cmds := make([]ThingCommand, 0, len(olds))
	for _, old := range olds {
		cmds = append(cmds, ThingCommand{Command: "DELETE", Id: old.Id, Audit: audit, Previous: &old})
	}
	return writeCommands(this.config.GetLogger(), this.things, "thing", cmds, func(cmd ThingCommand) string { return cmd.Id })
}
