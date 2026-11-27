// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package data

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm"
)

// LayoutDAO owns named layout snapshots.
type LayoutDAO struct{ db *gorm.DB }

func NewLayoutDAO(db *DB) *LayoutDAO { return &LayoutDAO{db: db.DB} }

// List returns layouts newest first, which is the order the menu shows them.
func (d *LayoutDAO) List(ctx context.Context) ([]Layout, error) {
	var out []Layout
	if err := d.db.WithContext(ctx).Order("created_at DESC").Find(&out).Error; err != nil {
		return nil, fmt.Errorf("data: list layouts: %w", err)
	}
	return out, nil
}

// Create stores a layout. The slots are encoded here so a caller can hand over
// the grid it is looking at without knowing the column type.
func (d *LayoutDAO) Create(ctx context.Context, name string, split int, groupID string, slots []string) (Layout, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Layout{}, errors.New("场景名称不能为空")
	}
	if split < 1 || split > 64 {
		return Layout{}, fmt.Errorf("场景分屏 %d 超出 1..64", split)
	}
	raw, err := json.Marshal(slots)
	if err != nil {
		return Layout{}, fmt.Errorf("data: encode layout slots: %w", err)
	}
	l := Layout{ID: NewID(), Name: name, Split: split, GroupID: groupID, SlotsJSON: string(raw)}
	if err := translate(d.db.WithContext(ctx).Create(&l).Error); err != nil {
		return Layout{}, err
	}
	return l, nil
}

// Get returns one layout with its slots decoded.
func (d *LayoutDAO) Get(ctx context.Context, id string) (Layout, []string, error) {
	var l Layout
	res := d.db.WithContext(ctx).Where("id = ?", id).Limit(1).Find(&l)
	if res.Error != nil {
		return Layout{}, nil, fmt.Errorf("data: read layout: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return Layout{}, nil, ErrNotFound
	}
	var slots []string
	if l.SlotsJSON != "" {
		if err := json.Unmarshal([]byte(l.SlotsJSON), &slots); err != nil {
			return Layout{}, nil, fmt.Errorf("data: decode layout slots: %w", err)
		}
	}
	return l, slots, nil
}

// Delete removes a layout.
func (d *LayoutDAO) Delete(ctx context.Context, id string) error {
	res := d.db.WithContext(ctx).Delete(&Layout{}, "id = ?", id)
	if res.Error != nil {
		return fmt.Errorf("data: delete layout: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}
