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
	"slices"
	"testing"

	"github.com/SENERGY-Platform/models/go/models"
)

func TestSearchIds(t *testing.T) {
	longId := URN_DEVICE_PREFIX + "0b0e1a5c-6f3d-4f5e-9a39-2a6f1c3b7d10"
	shortId, err := models.ShortenId(longId)
	if err != nil {
		t.Fatal(err)
	}
	tests := map[string][]string{
		"":                 {},
		"   ":              {},
		"tamota_DF4842_":   {"tamota_DF4842_"},
		" " + longId + " ": {longId},
		shortId:            {shortId, longId},
		// not valid base64url
		"tamota_DF4842_abc.def": {"tamota_DF4842_abc.def"},
		// valid base64url, but not 16 bytes
		"AAAA": {"AAAA"},
	}
	for search, expected := range tests {
		actual := SearchIds(search, URN_DEVICE_PREFIX)
		if !slices.Equal(actual, expected) {
			t.Errorf("%q: expected %v, got %v", search, expected, actual)
		}
	}
}
