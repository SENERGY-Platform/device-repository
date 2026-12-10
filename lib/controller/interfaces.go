/*
 * Copyright 2025 InfAI (CC SES)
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

package controller

import "github.com/SENERGY-Platform/models/go/models"

// Publisher sends the resource messages. audit says who triggered the change, previous is the state before it
// (nil for new resources). A delete publishes the deleted resource as previous state.
type Publisher interface {
	PublishDevice(element models.Device, audit *models.AuditInfo, previous *models.Device) (err error)
	PublishDeviceDelete(old models.Device, audit *models.AuditInfo) error
	PublishDeviceDeletes(olds []models.Device, audit *models.AuditInfo) error

	PublishDeviceType(element models.DeviceType, audit *models.AuditInfo, previous *models.DeviceType) (err error)
	PublishDeviceTypeDelete(old models.DeviceType, audit *models.AuditInfo) error
	PublishDeviceTypeDeletes(olds []models.DeviceType, audit *models.AuditInfo) error

	PublishDeviceGroup(element models.DeviceGroup, audit *models.AuditInfo, previous *models.DeviceGroup) (err error)
	PublishDeviceGroupDelete(old models.DeviceGroup, audit *models.AuditInfo) error
	PublishDeviceGroupDeletes(olds []models.DeviceGroup, audit *models.AuditInfo) error

	PublishProtocol(element models.Protocol, audit *models.AuditInfo, previous *models.Protocol) (err error)
	PublishProtocolDelete(old models.Protocol, audit *models.AuditInfo) error
	PublishProtocolDeletes(olds []models.Protocol, audit *models.AuditInfo) error

	PublishHub(element models.Hub, audit *models.AuditInfo, previous *models.Hub) (err error)
	PublishHubDelete(old models.Hub, audit *models.AuditInfo) error
	PublishHubDeletes(olds []models.Hub, audit *models.AuditInfo) error

	PublishConcept(element models.Concept, audit *models.AuditInfo, previous *models.Concept) (err error)
	PublishConceptDelete(old models.Concept, audit *models.AuditInfo) error
	PublishConceptDeletes(olds []models.Concept, audit *models.AuditInfo) error

	PublishCharacteristic(element models.Characteristic, audit *models.AuditInfo, previous *models.Characteristic) (err error)
	PublishCharacteristicDelete(old models.Characteristic, audit *models.AuditInfo) error
	PublishCharacteristicDeletes(olds []models.Characteristic, audit *models.AuditInfo) error

	PublishAspect(element models.Aspect, audit *models.AuditInfo, previous *models.Aspect) (err error)
	PublishAspectDelete(old models.Aspect, audit *models.AuditInfo) error
	PublishAspectDeletes(olds []models.Aspect, audit *models.AuditInfo) error

	PublishAspectClass(element models.AspectClass, audit *models.AuditInfo, previous *models.AspectClass) (err error)
	PublishAspectClassDelete(old models.AspectClass, audit *models.AuditInfo) error
	PublishAspectClassDeletes(olds []models.AspectClass, audit *models.AuditInfo) error

	PublishFunction(element models.Function, audit *models.AuditInfo, previous *models.Function) (err error)
	PublishFunctionDelete(old models.Function, audit *models.AuditInfo) error
	PublishFunctionDeletes(olds []models.Function, audit *models.AuditInfo) error

	PublishDeviceClass(element models.DeviceClass, audit *models.AuditInfo, previous *models.DeviceClass) (err error)
	PublishDeviceClassDelete(old models.DeviceClass, audit *models.AuditInfo) error
	PublishDeviceClassDeletes(olds []models.DeviceClass, audit *models.AuditInfo) error

	PublishLocation(element models.Location, audit *models.AuditInfo, previous *models.Location) (err error)
	PublishLocationDelete(old models.Location, audit *models.AuditInfo) error
	PublishLocationDeletes(olds []models.Location, audit *models.AuditInfo) error

	PublishGraph(element models.Graph, audit *models.AuditInfo, previous *models.Graph) (err error)
	PublishGraphDelete(old models.Graph, audit *models.AuditInfo) error
	PublishGraphDeletes(olds []models.Graph, audit *models.AuditInfo) error

	PublishThing(element models.Thing, audit *models.AuditInfo, previous *models.Thing) (err error)
	PublishThingDelete(old models.Thing, audit *models.AuditInfo) error
	PublishThingDeletes(olds []models.Thing, audit *models.AuditInfo) error
}
