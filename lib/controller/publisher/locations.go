/*
 * Copyright 2021 InfAI (CC SES)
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

type LocationCommand struct {
	Command  string          `json:"command"`
	Id       string          `json:"id"`
	Location models.Location `json:"location"`

	// Audit says who triggered the change and when. Previous is the state before the change, it is empty for new resources.
	Audit    *models.AuditInfo `json:"audit,omitempty"`
	Previous *models.Location  `json:"previous,omitempty"`

	//field has been removed but can still exist as value in kafka
	//StrictWaitBeforeDone bool          `json:"strict_wait_before_done"`
}

func (this *Publisher) PublishLocation(Location models.Location, audit *models.AuditInfo, previous *models.Location) (err error) {
	cmd := LocationCommand{Command: "PUT", Id: Location.Id, Location: Location, Audit: audit, Previous: previous}
	return this.PublishLocationCommand(cmd)
}

func (this *Publisher) PublishLocationDelete(old models.Location, audit *models.AuditInfo) error {
	cmd := LocationCommand{Command: "DELETE", Id: old.Id, Audit: audit, Previous: &old}
	return this.PublishLocationCommand(cmd)
}

func (this *Publisher) PublishLocationCommand(cmd LocationCommand) error {
	this.config.GetLogger().Debug("publish location command", "command", cmd)
	message, err := json.Marshal(cmd)
	if err != nil {
		debug.PrintStack()
		return err
	}
	err = this.locations.WriteMessages(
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

// PublishLocationDeletes publishes the same messages as PublishLocationDelete would for each element, but with a single write.
func (this *Publisher) PublishLocationDeletes(olds []models.Location, audit *models.AuditInfo) error {
	cmds := make([]LocationCommand, 0, len(olds))
	for _, old := range olds {
		cmds = append(cmds, LocationCommand{Command: "DELETE", Id: old.Id, Audit: audit, Previous: &old})
	}
	return writeCommands(this.config.GetLogger(), this.locations, "location", cmds, func(cmd LocationCommand) string { return cmd.Id })
}
