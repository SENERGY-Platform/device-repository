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

type AspectCommand struct {
	Command string        `json:"command"`
	Id      string        `json:"id"`
	Aspect  models.Aspect `json:"aspect"`

	// Audit says who triggered the change and when. Previous is the state before the change, it is empty for new resources.
	Audit    *models.AuditInfo `json:"audit,omitempty"`
	Previous *models.Aspect    `json:"previous,omitempty"`

	//field has been removed but can still exist as value in kafka
	//StrictWaitBeforeDone bool          `json:"strict_wait_before_done"`
}

func (this *Publisher) PublishAspect(aspect models.Aspect, audit *models.AuditInfo, previous *models.Aspect) (err error) {
	cmd := AspectCommand{Command: "PUT", Id: aspect.Id, Aspect: aspect, Audit: audit, Previous: previous}
	return this.PublishAspectCommand(cmd)
}

func (this *Publisher) PublishAspectDelete(old models.Aspect, audit *models.AuditInfo) error {
	cmd := AspectCommand{Command: "DELETE", Id: old.Id, Audit: audit, Previous: &old}
	return this.PublishAspectCommand(cmd)
}

func (this *Publisher) PublishAspectCommand(cmd AspectCommand) error {
	this.config.GetLogger().Debug("publish aspect command", "command", cmd)
	message, err := json.Marshal(cmd)
	if err != nil {
		debug.PrintStack()
		return err
	}
	err = this.aspects.WriteMessages(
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

// PublishAspectDeletes publishes the same messages as PublishAspectDelete would for each element, but with a single write.
func (this *Publisher) PublishAspectDeletes(olds []models.Aspect, audit *models.AuditInfo) error {
	cmds := make([]AspectCommand, 0, len(olds))
	for _, old := range olds {
		cmds = append(cmds, AspectCommand{Command: "DELETE", Id: old.Id, Audit: audit, Previous: &old})
	}
	return writeCommands(this.config.GetLogger(), this.aspects, "aspect", cmds, func(cmd AspectCommand) string { return cmd.Id })
}
