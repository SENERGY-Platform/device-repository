/*
 * Copyright 2026 InfAI (CC SES)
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

package model

import (
	"encoding/base64"
	"strings"

	"github.com/SENERGY-Platform/models/go/models"
)

const URN_DEVICE_PREFIX = URN_PREFIX + "device:"
const URN_HUB_PREFIX = URN_PREFIX + "hub:"

// SearchIds returns the ids a search text of a device or hub listing matches exactly: the
// trimmed text itself and, if the text is a short id, the long id it stands for under idPrefix.
// Ids are matched exactly, not as substrings, because every id starts with the same urn
// prefix and a search for "device" would otherwise match every device.
func SearchIds(search string, idPrefix string) []string {
	search = strings.TrimSpace(search)
	if search == "" {
		return []string{}
	}
	result := []string{search}
	// a short id is a base64url encoded uuid; models.LongId expects exactly 16 bytes and panics on fewer
	decoded, err := base64.RawURLEncoding.DecodeString(search)
	if err != nil || len(decoded) != 16 {
		return result
	}
	uuidPart, err := models.LongId(search)
	if err != nil {
		return result
	}
	return append(result, idPrefix+uuidPart)
}
