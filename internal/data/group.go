// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package data

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm"
)

// The two system groups exist without slots: their members are computed from the
// sources themselves, so they can never contradict what actually exists.
const (
	GroupAllID    = "all"
	GroupRecentID = "recent"
)

// ErrGroupFull is returned when a custom group already holds every slot.
var ErrGroupFull = errors.New("该分组已满")

// maxGroupSlots matches the largest split the wall offers.
const maxGroupSlots = 64

// GroupDAO owns media_group and the custom group's slots.
type GroupDAO struct{ db *gorm.DB }

func NewGroupDAO(db *DB) *GroupDAO { return &GroupDAO{db: db.DB} }

// EnsureSystem creates the all and recent groups if they are missing. It is
// idempotent, so every start can call it.
func (d *GroupDAO) EnsureSystem(ctx context.Context) error {
	groups := []MediaGroup{
		{ID: GroupAllID, Name: "全部", Kind: "all", System: true, SortOrder: 0},
		{ID: GroupRecentID, Name: "最近打开", Kind: "recent", System: true, SortOrder: 1},
	}
	for _, g := range groups {
		var count int64
		if err := d.db.WithContext(ctx).Model(&MediaGroup{}).Where("id = ?", g.ID).Count(&count).Error; err != nil {
			return fmt.Errorf("data: look up system group: %w", err)
		}
		if count > 0 {
			continue
		}
		if err := translate(d.db.WithContext(ctx).Create(&g).Error); err != nil {
			return err
		}
	}
	return nil
}

// List returns every group in display order: system groups first, then custom
// groups by their own sort order.
func (d *GroupDAO) List(ctx context.Context) ([]MediaGroup, error) {
	var out []MediaGroup
	if err := d.db.WithContext(ctx).Order("sort_order ASC, created_at ASC").Find(&out).Error; err != nil {
		return nil, fmt.Errorf("data: list groups: %w", err)
	}
	return out, nil
}

// Get returns one group.
func (d *GroupDAO) Get(ctx context.Context, id string) (MediaGroup, error) {
	var g MediaGroup
	res := d.db.WithContext(ctx).Where("id = ?", id).Limit(1).Find(&g)
	if res.Error != nil {
		return MediaGroup{}, fmt.Errorf("data: read group: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return MediaGroup{}, ErrNotFound
	}
	return g, nil
}

// Create adds a custom group after the existing ones.
func (d *GroupDAO) Create(ctx context.Context, name string) (MediaGroup, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return MediaGroup{}, errors.New("分组名称不能为空")
	}
	// The group selects match by name, so two groups sharing one would make the
	// second unreachable from the editor and the import dialog.
	var n int64
	if err := d.db.WithContext(ctx).Model(&MediaGroup{}).Where("name = ?", name).Count(&n).Error; err != nil {
		return MediaGroup{}, fmt.Errorf("data: read group name: %w", err)
	}
	if n > 0 {
		return MediaGroup{}, errors.New("分组名称已存在")
	}
	var max int
	if err := d.db.WithContext(ctx).Model(&MediaGroup{}).Select("COALESCE(MAX(sort_order), 0)").Scan(&max).Error; err != nil {
		return MediaGroup{}, fmt.Errorf("data: read group order: %w", err)
	}
	g := MediaGroup{ID: NewID(), Name: name, Kind: "custom", SortOrder: max + 1}
	if err := translate(d.db.WithContext(ctx).Create(&g).Error); err != nil {
		return MediaGroup{}, err
	}
	return g, nil
}

// Rename changes a custom group's name. A system group's name is not editable.
func (d *GroupDAO) Rename(ctx context.Context, id, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("分组名称不能为空")
	}
	g, err := d.Get(ctx, id)
	if err != nil {
		return err
	}
	if g.System {
		return errors.New("系统分组不可重命名")
	}
	var n int64
	if err := d.db.WithContext(ctx).Model(&MediaGroup{}).Where("name = ? AND id <> ?", name, id).Count(&n).Error; err != nil {
		return fmt.Errorf("data: read group name: %w", err)
	}
	if n > 0 {
		return errors.New("分组名称已存在")
	}
	return translate(d.db.WithContext(ctx).Model(&MediaGroup{}).Where("id = ?", id).
		Update("name", name).Error)
}

// Delete removes a custom group and its slots in one transaction. Sources stay
// in the library; only their membership in this group disappears.
func (d *GroupDAO) Delete(ctx context.Context, id string) error {
	g, err := d.Get(ctx, id)
	if err != nil {
		return err
	}
	if g.System {
		return errors.New("系统分组不可删除")
	}
	return d.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Delete(&GroupSlot{}, "group_id = ?", id).Error; err != nil {
			return fmt.Errorf("data: delete group slots: %w", err)
		}
		if err := tx.Delete(&MediaGroup{}, "id = ?", id).Error; err != nil {
			return fmt.Errorf("data: delete group: %w", err)
		}
		return nil
	})
}

// Slots returns the group's source IDs indexed by window position. A hole is an
// empty string, which is what makes "the operator left position 3 empty" survive
// a restart instead of being compacted away.
func (d *GroupDAO) Slots(ctx context.Context, groupID string) ([]string, error) {
	var rows []GroupSlot
	if err := d.db.WithContext(ctx).Where("group_id = ?", groupID).
		Order("slot_index ASC").Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("data: read group slots: %w", err)
	}
	if len(rows) == 0 {
		return nil, nil
	}
	// A corrupt row must not drive the allocation: negative indexes are skipped
	// and the grid stops at the largest split the wall offers.
	maxIdx := -1
	for _, r := range rows {
		if r.SlotIndex >= 0 && r.SlotIndex < maxGroupSlots && r.SlotIndex > maxIdx {
			maxIdx = r.SlotIndex
		}
	}
	if maxIdx < 0 {
		return nil, nil
	}
	out := make([]string, maxIdx+1)
	for _, r := range rows {
		if r.SlotIndex < 0 || r.SlotIndex > maxIdx {
			continue
		}
		out[r.SlotIndex] = r.SourceID
	}
	return out, nil
}

// ReplaceSlots atomically replaces a custom group's whole layout: readers never
// see half a grid. A source belongs to at most one custom group, so any copy it
// had elsewhere is removed in the same transaction.
func (d *GroupDAO) ReplaceSlots(ctx context.Context, groupID string, slots []string) error {
	g, err := d.Get(ctx, groupID)
	if err != nil {
		return err
	}
	if g.System {
		return errors.New("系统分组没有固定槽位")
	}
	return d.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Delete(&GroupSlot{}, "group_id = ?", groupID).Error; err != nil {
			return fmt.Errorf("data: clear group slots: %w", err)
		}
		seen := make(map[string]struct{}, len(slots))
		rows := make([]GroupSlot, 0, len(slots))
		ids := make([]string, 0, len(slots))
		for i, sourceID := range slots {
			if sourceID == "" {
				continue
			}
			if _, dup := seen[sourceID]; dup {
				continue
			}
			seen[sourceID] = struct{}{}
			ids = append(ids, sourceID)
			rows = append(rows, GroupSlot{GroupID: groupID, SlotIndex: i, SourceID: sourceID})
		}
		// One statement per batch instead of one per source: a full 64-slot wall
		// used to cost 64 deletes here on top of the insert.
		const detachBatch = 400 // keeps the IN list well inside sqlite's variable limit
		for start := 0; start < len(ids); start += detachBatch {
			end := min(start+detachBatch, len(ids))
			if err := tx.Where("source_id IN ? AND group_id <> ?", ids[start:end], groupID).
				Delete(&GroupSlot{}).Error; err != nil {
				return fmt.Errorf("data: detach sources from other groups: %w", err)
			}
		}
		if len(rows) == 0 {
			return nil
		}
		if err := tx.CreateInBatches(rows, 64).Error; err != nil {
			return fmt.Errorf("data: write group slots: %w", err)
		}
		return nil
	})
}

// CopySlots replaces a custom group's layout without detaching those sources
// from the other groups they already belong to. It is what 保存为分组 uses: a
// new group starts as a copy of the wall, not as a move that empties the
// groups the sources came from.
func (d *GroupDAO) CopySlots(ctx context.Context, groupID string, slots []string) error {
	g, err := d.Get(ctx, groupID)
	if err != nil {
		return err
	}
	if g.System {
		return errors.New("系统分组没有固定槽位")
	}
	return d.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Delete(&GroupSlot{}, "group_id = ?", groupID).Error; err != nil {
			return fmt.Errorf("data: clear group slots: %w", err)
		}
		seen := make(map[string]struct{}, len(slots))
		rows := make([]GroupSlot, 0, len(slots))
		for i, sourceID := range slots {
			if sourceID == "" {
				continue
			}
			if _, dup := seen[sourceID]; dup {
				continue
			}
			seen[sourceID] = struct{}{}
			rows = append(rows, GroupSlot{GroupID: groupID, SlotIndex: i, SourceID: sourceID})
		}
		if len(rows) == 0 {
			return nil
		}
		if err := tx.CreateInBatches(rows, 64).Error; err != nil {
			return fmt.Errorf("data: write group slots: %w", err)
		}
		return nil
	})
}

// AppendSource moves a source into a group at the first empty slot, or one past
// the last slot when the group has no hole. It is what 移动到分组 uses from the
// list's context menu.
func (d *GroupDAO) AppendSource(ctx context.Context, groupID, sourceID string) error {
	slots, err := d.Slots(ctx, groupID)
	if err != nil {
		return err
	}
	index := len(slots)
	for i, s := range slots {
		if s == sourceID {
			return nil
		}
		if s == "" {
			index = i
			break
		}
	}
	if index >= maxGroupSlots {
		return ErrGroupFull
	}
	if len(slots) < index+1 {
		slots = append(slots, make([]string, index+1-len(slots))...)
	}
	slots[index] = sourceID
	return d.ReplaceSlots(ctx, groupID, slots)
}

// CopySource adds a source to a group at the first empty slot without detaching
// it from the groups it already sits in — the difference from AppendSource,
// which is 移动. The slot grid keeps its holes, so a copy lands where the next
// row would.
func (d *GroupDAO) CopySource(ctx context.Context, groupID, sourceID string) error {
	g, err := d.Get(ctx, groupID)
	if err != nil {
		return err
	}
	if g.System {
		return errors.New("系统分组没有固定槽位")
	}
	slots, err := d.Slots(ctx, groupID)
	if err != nil {
		return err
	}
	index := len(slots)
	for i, s := range slots {
		if s == sourceID {
			return nil
		}
		if s == "" {
			index = i
			break
		}
	}
	if index >= maxGroupSlots {
		return ErrGroupFull
	}
	row := GroupSlot{GroupID: groupID, SlotIndex: index, SourceID: sourceID}
	if err := d.db.WithContext(ctx).Create(&row).Error; err != nil {
		return fmt.Errorf("data: copy source into group: %w", err)
	}
	return nil
}

// RemoveSource detaches a source from one group without touching its other rows.
func (d *GroupDAO) RemoveSource(ctx context.Context, groupID, sourceID string) error {
	if err := d.db.WithContext(ctx).Where("group_id = ? AND source_id = ?", groupID, sourceID).
		Delete(&GroupSlot{}).Error; err != nil {
		return fmt.Errorf("data: remove source from group: %w", err)
	}
	return nil
}

// Members returns the live sources of every named group in slot order, keyed by
// group id. Filling the play list's tree used to cost one slot query plus one
// source read per slot and per group; this does it in two queries no matter how
// many groups the library holds. Groups without slots are absent from the map,
// and a source that was deleted keeps its slot but is not returned.
func (d *GroupDAO) Members(ctx context.Context, groupIDs []string) (map[string][]MediaSource, error) {
	out := make(map[string][]MediaSource, len(groupIDs))
	if len(groupIDs) == 0 {
		return out, nil
	}
	var slots []GroupSlot
	if err := d.db.WithContext(ctx).
		Where("group_id IN ? AND source_id <> ''", groupIDs).
		Order("group_id ASC, slot_index ASC").
		Find(&slots).Error; err != nil {
		return nil, fmt.Errorf("data: read group slots: %w", err)
	}
	if len(slots) == 0 {
		return out, nil
	}
	ids := make([]string, 0, len(slots))
	seen := make(map[string]struct{}, len(slots))
	for _, sl := range slots {
		if _, dup := seen[sl.SourceID]; dup {
			continue
		}
		seen[sl.SourceID] = struct{}{}
		ids = append(ids, sl.SourceID)
	}
	byID := make(map[string]MediaSource, len(ids))
	// The IN list is batched so a very large library stays inside sqlite's
	// variable limit; the order comes from slots, not from these reads.
	const readBatch = 400
	for start := 0; start < len(ids); start += readBatch {
		end := min(start+readBatch, len(ids))
		var page []MediaSource
		if err := d.db.WithContext(ctx).Where("id IN ?", ids[start:end]).Find(&page).Error; err != nil {
			return nil, fmt.Errorf("data: read group sources: %w", err)
		}
		for _, s := range page {
			byID[s.ID] = s
		}
	}
	for _, sl := range slots {
		if s, ok := byID[sl.SourceID]; ok {
			out[sl.GroupID] = append(out[sl.GroupID], s)
		}
	}
	return out, nil
}

// Counts is how many live sources each group holds, for the badges in the group
// list: one grouped query instead of one count per group. COUNT(DISTINCT ...)
// keeps a source that somehow occupies two slots of one group from counting
// twice.
func (d *GroupDAO) Counts(ctx context.Context) (map[string]int64, error) {
	var rows []struct {
		GroupID string
		Total   int64
	}
	err := d.db.WithContext(ctx).Model(&MediaSource{}).
		Select("group_slot.group_id AS group_id, COUNT(DISTINCT group_slot.source_id) AS total").
		Joins("JOIN group_slot ON group_slot.source_id = media_source.id").
		Group("group_slot.group_id").
		Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("data: count group sources: %w", err)
	}
	out := make(map[string]int64, len(rows))
	for _, r := range rows {
		out[r.GroupID] = r.Total
	}
	return out, nil
}
