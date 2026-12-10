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

import (
	"context"
	"errors"
	"time"

	"github.com/SENERGY-Platform/device-repository/v3/lib/model"
)

func (this *Controller) StartSyncLoop(ctx context.Context, interval time.Duration, lockduration time.Duration) {
	err := this.Sync(ctx, lockduration)
	if err != nil {
		this.config.GetLogger().Error("error while db sync run", "error", err)
	}
	ticker := time.NewTicker(interval)
	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				err := this.Sync(ctx, lockduration)
				if err != nil {
					this.config.GetLogger().Error("error while db sync run", "error", err)
				}
			case <-ctx.Done():
				return
			}
		}
	}()
}

func (this *Controller) Sync(ctx context.Context, lockduration time.Duration) (err error) {
	err = errors.Join(err, this.db.RetryDeviceSync(lockduration, withContext2(ctx, this.deleteDeviceSyncHandler), func(state model.DeviceWithConnectionState, syncAudit model.SyncAudit[model.DeviceWithConnectionState]) error {
		return this.setDeviceSyncHandler(ctx, model.DeviceWithConnectionState{}, state, syncAudit)
	}))
	err = errors.Join(err, this.db.RetryAspectSync(lockduration, withContext2(ctx, this.deleteAspectSyncHandler), withContext2(ctx, this.setAspectSyncHandler)))
	err = errors.Join(err, this.db.RetryCharacteristicSync(lockduration, withContext2(ctx, this.deleteCharacteristicSyncHandler), withContext2(ctx, this.setCharacteristicSyncHandler)))
	err = errors.Join(err, this.db.RetryConceptSync(lockduration, withContext2(ctx, this.deleteConceptSyncHandler), withContext2(ctx, this.setConceptSyncHandler)))
	err = errors.Join(err, this.db.RetryAspectClassSync(lockduration, withContext2(ctx, this.deleteAspectClassSyncHandler), withContext2(ctx, this.setAspectClassSyncHandler)))
	err = errors.Join(err, this.db.RetryDeviceClassSync(lockduration, withContext2(ctx, this.deleteDeviceClassSyncHandler), withContext2(ctx, this.setDeviceClassSyncHandler)))
	err = errors.Join(err, this.db.RetryDeviceGroupSync(lockduration, withContext2(ctx, this.deleteDeviceGroupSyncHandler), withContext3(ctx, this.setDeviceGroupSyncHandler)))
	err = errors.Join(err, this.db.RetryDeviceTypeSync(lockduration, withContext2(ctx, this.deleteDeviceTypeSyncHandler), withContext2(ctx, this.setDeviceTypeSyncHandler)))
	err = errors.Join(err, this.db.RetryFunctionSync(lockduration, withContext2(ctx, this.deleteFunctionSyncHandler), withContext2(ctx, this.setFunctionSyncHandler)))
	err = errors.Join(err, this.db.RetryGraphSync(lockduration, withContext2(ctx, this.deleteGraphSyncHandler), withContext2(ctx, this.setGraphSyncHandler)))
	err = errors.Join(err, this.db.RetryThingSync(lockduration, withContext2(ctx, this.deleteThingSyncHandler), withContext2(ctx, this.setThingSyncHandler)))
	err = errors.Join(err, this.db.RetryHubSync(lockduration, withContext2(ctx, this.deleteHubSyncHandler), withContext2(ctx, this.setHubSyncHandler)))
	err = errors.Join(err, this.db.RetryLocationSync(lockduration, withContext2(ctx, this.deleteLocationSyncHandler), withContext3(ctx, this.setLocationSyncHandler)))
	err = errors.Join(err, this.db.RetryProtocolSync(lockduration, withContext2(ctx, this.deleteProtocolSyncHandler), withContext2(ctx, this.setProtocolSyncHandler)))
	return err
}
