/*
 * Copyright 2022 InfAI (CC SES)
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

package testdb

import (
	"context"
	"maps"
	"slices"
	"strings"

	"github.com/SENERGY-Platform/device-repository/v3/lib/model"
	"github.com/SENERGY-Platform/models/go/models"
)

func (db *DB) ListAspectNodes(ctx context.Context, options model.AspectListOptions) (result []models.AspectNode, total int64, err error) {
	for _, aspectNode := range db.aspectNodes {
		if (options.Search == "" || strings.Contains(strings.ToLower(aspectNode.Name), strings.ToLower(options.Search))) &&
			(options.Ids == nil || slices.Contains(options.Ids, aspectNode.Id)) &&
			(options.AspectClassIds == nil || slices.Contains(options.AspectClassIds, aspectNode.AspectClassId)) {
			result = append(result, aspectNode)
		}
	}
	limit := options.Limit
	offset := options.Offset
	if offset >= int64(len(result)) {
		return []models.AspectNode{}, int64(len(result)), nil
	}
	return result[offset:min(len(result), int(offset+limit))], int64(len(result)), nil
}

func (db *DB) AddAspectNode(ctx context.Context, node models.AspectNode) error {
	return set(ctx, node.Id, db.aspectNodes, node, nil)
}
func (db *DB) RemoveAspectNodesByRootId(ctx context.Context, id string) error {
	panic("not implemented")
}

func (db *DB) GetAspectNode(ctx context.Context, id string) (result models.AspectNode, exists bool, err error) {
	return get(id, db.aspectNodes)
}
func (db *DB) ListAllAspectNodes(_ context.Context) ([]models.AspectNode, error) {
	return iterToSlice(maps.Values(db.aspectNodes)), nil
}
func (db *DB) ListAspectNodesWithMeasuringFunction(ctx context.Context, ancestors bool, descendants bool) ([]models.AspectNode, error) {
	panic("not implemented")
}
func (db *DB) ListAspectNodesWithControllingFunction(ctx context.Context, ancestors bool, descendants bool) ([]models.AspectNode, error) {
	panic("not implemented")
}
func (db *DB) ListAspectNodesByIdList(ctx context.Context, ids []string) (result []models.AspectNode, err error) {
	for _, node := range db.aspectNodes {
		for _, id := range ids {
			if node.Id == id {
				result = append(result, node)
				break
			}
		}
	}
	return
}

func (db *DB) SetAspectNode(ctx context.Context, node models.AspectNode) error {
	return set(ctx, node.Id, db.aspectNodes, node, nil)
}
