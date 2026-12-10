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

type DeviceCommand struct {
	Command string        `json:"command"`
	Id      string        `json:"id"`
	Device  models.Device `json:"device"`

	// Audit says who triggered the change and when. Previous is the state before the change, it is empty for new resources.
	Audit    *models.AuditInfo `json:"audit,omitempty"`
	Previous *models.Device    `json:"previous,omitempty"`

	//field has been removed but can still exist as value in kafka
	//StrictWaitBeforeDone bool          `json:"strict_wait_before_done"`
}

func (this *Publisher) PublishDevice(device models.Device, audit *models.AuditInfo, previous *models.Device) (err error) {
	cmd := DeviceCommand{Command: "PUT", Id: device.Id, Device: device, Audit: audit, Previous: previous}
	return this.PublishDeviceCommand(cmd)
}

func (this *Publisher) PublishDeviceDelete(device models.Device, audit *models.AuditInfo) error {
	cmd := DeviceCommand{Command: "DELETE", Id: device.Id, Device: device, Audit: audit, Previous: &device}
	return this.PublishDeviceCommand(cmd)
}

func (this *Publisher) PublishDeviceCommand(cmd DeviceCommand) error {
	this.config.GetLogger().Debug("publish device command", "command", cmd)
	message, err := json.Marshal(cmd)
	if err != nil {
		debug.PrintStack()
		return err
	}
	err = this.devices.WriteMessages(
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

// PublishDeviceDeletes publishes the same messages as PublishDeviceDelete would for each element, but with a single write.
func (this *Publisher) PublishDeviceDeletes(devices []models.Device, audit *models.AuditInfo) error {
	cmds := make([]DeviceCommand, 0, len(devices))
	for _, e := range devices {
		cmds = append(cmds, DeviceCommand{Command: "DELETE", Id: e.Id, Device: e, Audit: audit, Previous: &e})
	}
	return writeCommands(this.config.GetLogger(), this.devices, "device", cmds, func(cmd DeviceCommand) string { return cmd.Id })
}
