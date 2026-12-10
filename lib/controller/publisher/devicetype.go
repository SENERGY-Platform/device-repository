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

type DeviceTypeCommand struct {
	Command    string            `json:"command"`
	Id         string            `json:"id"`
	DeviceType models.DeviceType `json:"device_type"`

	// Audit says who triggered the change and when. Previous is the state before the change, it is empty for new resources.
	Audit    *models.AuditInfo  `json:"audit,omitempty"`
	Previous *models.DeviceType `json:"previous,omitempty"`

	//field has been removed but can still exist as value in kafka
	//StrictWaitBeforeDone bool          `json:"strict_wait_before_done"`
}

func (this *Publisher) PublishDeviceType(device models.DeviceType, audit *models.AuditInfo, previous *models.DeviceType) (err error) {
	cmd := DeviceTypeCommand{Command: "PUT", Id: device.Id, DeviceType: device, Audit: audit, Previous: previous}
	return this.PublishDeviceTypeCommand(cmd)
}

func (this *Publisher) PublishDeviceTypeDelete(old models.DeviceType, audit *models.AuditInfo) error {
	cmd := DeviceTypeCommand{Command: "DELETE", Id: old.Id, Audit: audit, Previous: &old}
	return this.PublishDeviceTypeCommand(cmd)
}

func (this *Publisher) PublishDeviceTypeCommand(cmd DeviceTypeCommand) error {
	this.config.GetLogger().Debug("publish device-type command", "command", cmd)

	message, err := json.Marshal(cmd)
	if err != nil {
		debug.PrintStack()
		return err
	}
	err = this.devicetypes.WriteMessages(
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

// PublishDeviceTypeDeletes publishes the same messages as PublishDeviceTypeDelete would for each element, but with a single write.
func (this *Publisher) PublishDeviceTypeDeletes(olds []models.DeviceType, audit *models.AuditInfo) error {
	cmds := make([]DeviceTypeCommand, 0, len(olds))
	for _, old := range olds {
		cmds = append(cmds, DeviceTypeCommand{Command: "DELETE", Id: old.Id, Audit: audit, Previous: &old})
	}
	return writeCommands(this.config.GetLogger(), this.devicetypes, "device-type", cmds, func(cmd DeviceTypeCommand) string { return cmd.Id })
}
