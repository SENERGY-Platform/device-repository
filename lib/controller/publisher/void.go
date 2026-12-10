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
	"github.com/SENERGY-Platform/models/go/models"
)

type Void struct{}

var VoidPublisherError error = nil //errors.New("try to use void publisher")

func (this Void) PublishDevice(element models.Device, audit *models.AuditInfo, previous *models.Device) (err error) {
	return VoidPublisherError
}

func (this Void) PublishDeviceDelete(old models.Device, audit *models.AuditInfo) error {
	return VoidPublisherError
}

func (this Void) PublishDeviceDeletes(olds []models.Device, audit *models.AuditInfo) error {
	return VoidPublisherError
}

func (this Void) PublishDeviceType(element models.DeviceType, audit *models.AuditInfo, previous *models.DeviceType) (err error) {
	return VoidPublisherError
}

func (this Void) PublishDeviceTypeDelete(old models.DeviceType, audit *models.AuditInfo) error {
	return VoidPublisherError
}

func (this Void) PublishDeviceTypeDeletes(olds []models.DeviceType, audit *models.AuditInfo) error {
	return VoidPublisherError
}

func (this Void) PublishDeviceGroup(element models.DeviceGroup, audit *models.AuditInfo, previous *models.DeviceGroup) (err error) {
	return VoidPublisherError
}

func (this Void) PublishDeviceGroupDelete(old models.DeviceGroup, audit *models.AuditInfo) error {
	return VoidPublisherError
}

func (this Void) PublishDeviceGroupDeletes(olds []models.DeviceGroup, audit *models.AuditInfo) error {
	return VoidPublisherError
}

func (this Void) PublishProtocol(element models.Protocol, audit *models.AuditInfo, previous *models.Protocol) (err error) {
	return VoidPublisherError
}

func (this Void) PublishProtocolDelete(old models.Protocol, audit *models.AuditInfo) error {
	return VoidPublisherError
}

func (this Void) PublishProtocolDeletes(olds []models.Protocol, audit *models.AuditInfo) error {
	return VoidPublisherError
}

func (this Void) PublishHub(element models.Hub, audit *models.AuditInfo, previous *models.Hub) (err error) {
	return VoidPublisherError
}

func (this Void) PublishHubDelete(old models.Hub, audit *models.AuditInfo) error {
	return VoidPublisherError
}

func (this Void) PublishHubDeletes(olds []models.Hub, audit *models.AuditInfo) error {
	return VoidPublisherError
}

func (this Void) PublishConcept(element models.Concept, audit *models.AuditInfo, previous *models.Concept) (err error) {
	return VoidPublisherError
}

func (this Void) PublishConceptDelete(old models.Concept, audit *models.AuditInfo) error {
	return VoidPublisherError
}

func (this Void) PublishConceptDeletes(olds []models.Concept, audit *models.AuditInfo) error {
	return VoidPublisherError
}

func (this Void) PublishCharacteristic(element models.Characteristic, audit *models.AuditInfo, previous *models.Characteristic) (err error) {
	return VoidPublisherError
}

func (this Void) PublishCharacteristicDelete(old models.Characteristic, audit *models.AuditInfo) error {
	return VoidPublisherError
}

func (this Void) PublishCharacteristicDeletes(olds []models.Characteristic, audit *models.AuditInfo) error {
	return VoidPublisherError
}

func (this Void) PublishAspect(element models.Aspect, audit *models.AuditInfo, previous *models.Aspect) (err error) {
	return VoidPublisherError
}

func (this Void) PublishAspectDelete(old models.Aspect, audit *models.AuditInfo) error {
	return VoidPublisherError
}

func (this Void) PublishAspectDeletes(olds []models.Aspect, audit *models.AuditInfo) error {
	return VoidPublisherError
}

func (this Void) PublishAspectClass(element models.AspectClass, audit *models.AuditInfo, previous *models.AspectClass) (err error) {
	return VoidPublisherError
}

func (this Void) PublishAspectClassDelete(old models.AspectClass, audit *models.AuditInfo) error {
	return VoidPublisherError
}

func (this Void) PublishAspectClassDeletes(olds []models.AspectClass, audit *models.AuditInfo) error {
	return VoidPublisherError
}

func (this Void) PublishFunction(element models.Function, audit *models.AuditInfo, previous *models.Function) (err error) {
	return VoidPublisherError
}

func (this Void) PublishFunctionDelete(old models.Function, audit *models.AuditInfo) error {
	return VoidPublisherError
}

func (this Void) PublishFunctionDeletes(olds []models.Function, audit *models.AuditInfo) error {
	return VoidPublisherError
}

func (this Void) PublishDeviceClass(element models.DeviceClass, audit *models.AuditInfo, previous *models.DeviceClass) (err error) {
	return VoidPublisherError
}

func (this Void) PublishDeviceClassDelete(old models.DeviceClass, audit *models.AuditInfo) error {
	return VoidPublisherError
}

func (this Void) PublishDeviceClassDeletes(olds []models.DeviceClass, audit *models.AuditInfo) error {
	return VoidPublisherError
}

func (this Void) PublishLocation(element models.Location, audit *models.AuditInfo, previous *models.Location) (err error) {
	return VoidPublisherError
}

func (this Void) PublishLocationDelete(old models.Location, audit *models.AuditInfo) error {
	return VoidPublisherError
}

func (this Void) PublishLocationDeletes(olds []models.Location, audit *models.AuditInfo) error {
	return VoidPublisherError
}

func (this Void) PublishGraph(element models.Graph, audit *models.AuditInfo, previous *models.Graph) (err error) {
	return VoidPublisherError
}

func (this Void) PublishGraphDelete(old models.Graph, audit *models.AuditInfo) error {
	return VoidPublisherError
}

func (this Void) PublishGraphDeletes(olds []models.Graph, audit *models.AuditInfo) error {
	return VoidPublisherError
}

func (this Void) PublishThing(element models.Thing, audit *models.AuditInfo, previous *models.Thing) (err error) {
	return VoidPublisherError
}

func (this Void) PublishThingDelete(old models.Thing, audit *models.AuditInfo) error {
	return VoidPublisherError
}

func (this Void) PublishThingDeletes(olds []models.Thing, audit *models.AuditInfo) error {
	return VoidPublisherError
}
