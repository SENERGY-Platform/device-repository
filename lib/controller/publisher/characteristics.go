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

package publisher

import (
	"context"
	"encoding/json"
	"runtime/debug"
	"time"

	"github.com/SENERGY-Platform/models/go/models"
	"github.com/segmentio/kafka-go"
)

type CharacteristicCommand struct {
	Command        string                `json:"command"`
	Id             string                `json:"id"`
	Characteristic models.Characteristic `json:"characteristic"`

	// Audit says who triggered the change and when. Previous is the state before the change, it is empty for new resources.
	Audit    *models.AuditInfo      `json:"audit,omitempty"`
	Previous *models.Characteristic `json:"previous,omitempty"`

	//field has been removed but can still exist as value in kafka
	//StrictWaitBeforeDone bool          `json:"strict_wait_before_done"`
}

func (this *Publisher) PublishCharacteristic(characteristic models.Characteristic, audit *models.AuditInfo, previous *models.Characteristic) (err error) {
	cmd := CharacteristicCommand{Command: "PUT", Id: characteristic.Id, Characteristic: characteristic, Audit: audit, Previous: previous}
	return this.PublishCharacteristicCommand(cmd)
}

func (this *Publisher) PublishCharacteristicDelete(old models.Characteristic, audit *models.AuditInfo) error {
	cmd := CharacteristicCommand{Command: "DELETE", Id: old.Id, Audit: audit, Previous: &old}
	return this.PublishCharacteristicCommand(cmd)
}

func (this *Publisher) PublishCharacteristicCommand(cmd CharacteristicCommand) error {
	this.config.GetLogger().Debug("publish characteristic command", "command", cmd)
	message, err := json.Marshal(cmd)
	if err != nil {
		debug.PrintStack()
		return err
	}
	err = this.characteristics.WriteMessages(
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

// PublishCharacteristicDeletes publishes the same messages as PublishCharacteristicDelete would for each element, but with a single write.
func (this *Publisher) PublishCharacteristicDeletes(olds []models.Characteristic, audit *models.AuditInfo) error {
	cmds := make([]CharacteristicCommand, 0, len(olds))
	for _, old := range olds {
		cmds = append(cmds, CharacteristicCommand{Command: "DELETE", Id: old.Id, Audit: audit, Previous: &old})
	}
	return writeCommands(this.config.GetLogger(), this.characteristics, "characteristic", cmds, func(cmd CharacteristicCommand) string { return cmd.Id })
}
