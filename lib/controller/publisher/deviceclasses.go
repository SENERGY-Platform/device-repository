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

type DeviceClassCommand struct {
	Command     string             `json:"command"`
	Id          string             `json:"id"`
	DeviceClass models.DeviceClass `json:"device_class"`

	// Audit says who triggered the change and when. Previous is the state before the change, it is empty for new resources.
	Audit    *models.AuditInfo   `json:"audit,omitempty"`
	Previous *models.DeviceClass `json:"previous,omitempty"`

	//field has been removed but can still exist as value in kafka
	//StrictWaitBeforeDone bool          `json:"strict_wait_before_done"`
}

func (this *Publisher) PublishDeviceClass(deviceClass models.DeviceClass, audit *models.AuditInfo, previous *models.DeviceClass) (err error) {
	cmd := DeviceClassCommand{Command: "PUT", Id: deviceClass.Id, DeviceClass: deviceClass, Audit: audit, Previous: previous}
	return this.PublishDeviceClassCommand(cmd)
}

func (this *Publisher) PublishDeviceClassDelete(old models.DeviceClass, audit *models.AuditInfo) error {
	cmd := DeviceClassCommand{Command: "DELETE", Id: old.Id, Audit: audit, Previous: &old}
	return this.PublishDeviceClassCommand(cmd)
}

func (this *Publisher) PublishDeviceClassCommand(cmd DeviceClassCommand) error {
	this.config.GetLogger().Debug("publish device-class command", "command", cmd)
	message, err := json.Marshal(cmd)
	if err != nil {
		debug.PrintStack()
		return err
	}
	err = this.deviceclasses.WriteMessages(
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

// PublishDeviceClassDeletes publishes the same messages as PublishDeviceClassDelete would for each element, but with a single write.
func (this *Publisher) PublishDeviceClassDeletes(olds []models.DeviceClass, audit *models.AuditInfo) error {
	cmds := make([]DeviceClassCommand, 0, len(olds))
	for _, old := range olds {
		cmds = append(cmds, DeviceClassCommand{Command: "DELETE", Id: old.Id, Audit: audit, Previous: &old})
	}
	return writeCommands(this.config.GetLogger(), this.deviceclasses, "device-class", cmds, func(cmd DeviceClassCommand) string { return cmd.Id })
}
