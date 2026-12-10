/*
 * Copyright 2024 InfAI (CC SES)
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

package testenv

import (
	"github.com/SENERGY-Platform/models/go/models"
	"github.com/SENERGY-Platform/service-commons/pkg/donewait"
)

type VoidProducerMock struct{}

func (v VoidProducerMock) SendDone(msg donewait.DoneMsg) error {
	return nil
}

func (v VoidProducerMock) PublishDevice(element models.Device, audit *models.AuditInfo, previous *models.Device) (err error) {
	return nil
}

func (v VoidProducerMock) PublishDeviceDelete(old models.Device, audit *models.AuditInfo) error {
	return nil
}

func (v VoidProducerMock) PublishDeviceDeletes(olds []models.Device, audit *models.AuditInfo) error {
	return nil
}

func (v VoidProducerMock) PublishDeviceType(element models.DeviceType, audit *models.AuditInfo, previous *models.DeviceType) (err error) {
	return nil
}

func (v VoidProducerMock) PublishDeviceTypeDelete(old models.DeviceType, audit *models.AuditInfo) error {
	return nil
}

func (v VoidProducerMock) PublishDeviceTypeDeletes(olds []models.DeviceType, audit *models.AuditInfo) error {
	return nil
}

func (v VoidProducerMock) PublishDeviceGroup(element models.DeviceGroup, audit *models.AuditInfo, previous *models.DeviceGroup) (err error) {
	return nil
}

func (v VoidProducerMock) PublishDeviceGroupDelete(old models.DeviceGroup, audit *models.AuditInfo) error {
	return nil
}

func (v VoidProducerMock) PublishDeviceGroupDeletes(olds []models.DeviceGroup, audit *models.AuditInfo) error {
	return nil
}

func (v VoidProducerMock) PublishProtocol(element models.Protocol, audit *models.AuditInfo, previous *models.Protocol) (err error) {
	return nil
}

func (v VoidProducerMock) PublishProtocolDelete(old models.Protocol, audit *models.AuditInfo) error {
	return nil
}

func (v VoidProducerMock) PublishProtocolDeletes(olds []models.Protocol, audit *models.AuditInfo) error {
	return nil
}

func (v VoidProducerMock) PublishHub(element models.Hub, audit *models.AuditInfo, previous *models.Hub) (err error) {
	return nil
}

func (v VoidProducerMock) PublishHubDelete(old models.Hub, audit *models.AuditInfo) error {
	return nil
}

func (v VoidProducerMock) PublishHubDeletes(olds []models.Hub, audit *models.AuditInfo) error {
	return nil
}

func (v VoidProducerMock) PublishConcept(element models.Concept, audit *models.AuditInfo, previous *models.Concept) (err error) {
	return nil
}

func (v VoidProducerMock) PublishConceptDelete(old models.Concept, audit *models.AuditInfo) error {
	return nil
}

func (v VoidProducerMock) PublishConceptDeletes(olds []models.Concept, audit *models.AuditInfo) error {
	return nil
}

func (v VoidProducerMock) PublishCharacteristic(element models.Characteristic, audit *models.AuditInfo, previous *models.Characteristic) (err error) {
	return nil
}

func (v VoidProducerMock) PublishCharacteristicDelete(old models.Characteristic, audit *models.AuditInfo) error {
	return nil
}

func (v VoidProducerMock) PublishCharacteristicDeletes(olds []models.Characteristic, audit *models.AuditInfo) error {
	return nil
}

func (v VoidProducerMock) PublishAspect(element models.Aspect, audit *models.AuditInfo, previous *models.Aspect) (err error) {
	return nil
}

func (v VoidProducerMock) PublishAspectDelete(old models.Aspect, audit *models.AuditInfo) error {
	return nil
}

func (v VoidProducerMock) PublishAspectDeletes(olds []models.Aspect, audit *models.AuditInfo) error {
	return nil
}

func (v VoidProducerMock) PublishAspectClass(element models.AspectClass, audit *models.AuditInfo, previous *models.AspectClass) (err error) {
	return nil
}

func (v VoidProducerMock) PublishAspectClassDelete(old models.AspectClass, audit *models.AuditInfo) error {
	return nil
}

func (v VoidProducerMock) PublishAspectClassDeletes(olds []models.AspectClass, audit *models.AuditInfo) error {
	return nil
}

func (v VoidProducerMock) PublishFunction(element models.Function, audit *models.AuditInfo, previous *models.Function) (err error) {
	return nil
}

func (v VoidProducerMock) PublishFunctionDelete(old models.Function, audit *models.AuditInfo) error {
	return nil
}

func (v VoidProducerMock) PublishFunctionDeletes(olds []models.Function, audit *models.AuditInfo) error {
	return nil
}

func (v VoidProducerMock) PublishDeviceClass(element models.DeviceClass, audit *models.AuditInfo, previous *models.DeviceClass) (err error) {
	return nil
}

func (v VoidProducerMock) PublishDeviceClassDelete(old models.DeviceClass, audit *models.AuditInfo) error {
	return nil
}

func (v VoidProducerMock) PublishDeviceClassDeletes(olds []models.DeviceClass, audit *models.AuditInfo) error {
	return nil
}

func (v VoidProducerMock) PublishLocation(element models.Location, audit *models.AuditInfo, previous *models.Location) (err error) {
	return nil
}

func (v VoidProducerMock) PublishLocationDelete(old models.Location, audit *models.AuditInfo) error {
	return nil
}

func (v VoidProducerMock) PublishLocationDeletes(olds []models.Location, audit *models.AuditInfo) error {
	return nil
}

func (v VoidProducerMock) PublishGraph(element models.Graph, audit *models.AuditInfo, previous *models.Graph) (err error) {
	return nil
}

func (v VoidProducerMock) PublishGraphDelete(old models.Graph, audit *models.AuditInfo) error {
	return nil
}

func (v VoidProducerMock) PublishGraphDeletes(olds []models.Graph, audit *models.AuditInfo) error {
	return nil
}

func (v VoidProducerMock) PublishThing(element models.Thing, audit *models.AuditInfo, previous *models.Thing) (err error) {
	return nil
}

func (v VoidProducerMock) PublishThingDelete(old models.Thing, audit *models.AuditInfo) error {
	return nil
}

func (v VoidProducerMock) PublishThingDeletes(olds []models.Thing, audit *models.AuditInfo) error {
	return nil
}
