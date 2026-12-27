// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package data

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"time"

	"gorm.io/gorm"
)

// LocalPathKey applies the host filesystem's case rules.
func LocalPathKey(path string) string {
	path = strings.TrimSpace(path)
	if runtime.GOOS == "windows" {
		return strings.ToLower(path)
	}
	return path
}

// SourceKey identifies URLs case-insensitively and local files by host case rules.
func SourceKey(rawURL, localPath string) string {
	if u := strings.TrimSpace(rawURL); u != "" {
		return strings.ToLower(u)
	}
	return LocalPathKey(localPath)
}

// SourceQuery narrows the play list. An empty GroupID means every source; a
// positive RecentLimit asks for the most recently played ones instead.
type SourceQuery struct {
	GroupID     string
	Keyword     string
	RecentLimit int
	Offset      int
	Size        int
}

// SourceDAO owns media_source rows.
type SourceDAO struct{ db *gorm.DB }

func NewSourceDAO(db *DB) *SourceDAO { return &SourceDAO{db: db.DB} }

// List returns sources in a stable order, with the optional group filter, search
// keyword and pagination applied.
func (d *SourceDAO) List(ctx context.Context, q SourceQuery) ([]MediaSource, error) {
	tx := d.db.WithContext(ctx).Model(&MediaSource{})
	if q.GroupID != "" {
		tx = tx.Where("id IN (?)", d.db.WithContext(ctx).Model(&GroupSlot{}).
			Select("source_id").Where("group_id = ? AND source_id <> ''", q.GroupID))
	}
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		like := "%" + kw + "%"
		tx = tx.Where("name LIKE ? OR url LIKE ? OR local_path LIKE ?", like, like, like)
	}
	switch {
	case q.RecentLimit > 0:
		tx = tx.Where("last_played > ?", time.Time{}).Order("last_played DESC")
	default:
		tx = tx.Order("created_at ASC")
	}
	if q.RecentLimit > 0 {
		tx = tx.Limit(q.RecentLimit)
	} else if q.Size > 0 {
		tx = tx.Offset(q.Offset).Limit(q.Size)
	}
	var out []MediaSource
	if err := tx.Find(&out).Error; err != nil {
		return nil, fmt.Errorf("data: list sources: %w", err)
	}
	return out, nil
}

// Count is the total behind List, so the management dialog can page. A positive
// RecentLimit counts the sources that already played, which is the 最近打开
// group's badge.
func (d *SourceDAO) Count(ctx context.Context, q SourceQuery) (int64, error) {
	tx := d.db.WithContext(ctx).Model(&MediaSource{})
	if q.GroupID != "" {
		tx = tx.Where("id IN (?)", d.db.WithContext(ctx).Model(&GroupSlot{}).
			Select("source_id").Where("group_id = ? AND source_id <> ''", q.GroupID))
	}
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		like := "%" + kw + "%"
		tx = tx.Where("name LIKE ? OR url LIKE ? OR local_path LIKE ?", like, like, like)
	}
	if q.RecentLimit > 0 {
		tx = tx.Where("last_played > ?", time.Time{})
	}
	var n int64
	if err := tx.Count(&n).Error; err != nil {
		return 0, fmt.Errorf("data: count sources: %w", err)
	}
	return n, nil
}

// Get returns one live source.
func (d *SourceDAO) Get(ctx context.Context, id string) (MediaSource, error) {
	var s MediaSource
	res := d.db.WithContext(ctx).Where("id = ?", id).Limit(1).Find(&s)
	if res.Error != nil {
		return MediaSource{}, fmt.Errorf("data: read source: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return MediaSource{}, ErrNotFound
	}
	return s, nil
}

// Occupant names the source that already owns this address, live or deleted. A
// live row wins over a tombstone: the operator keeps the row they can see.
func (d *SourceDAO) Occupant(ctx context.Context, rawURL, localPath string) (MediaSource, error) {
	key := SourceKey(rawURL, localPath)
	if key == "" {
		return MediaSource{}, ErrNotFound
	}
	var s MediaSource
	res := d.db.WithContext(ctx).Where("url_key = ?", key).Limit(1).Find(&s)
	if res.Error != nil {
		return MediaSource{}, fmt.Errorf("data: read source by key: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		res = d.db.WithContext(ctx).Unscoped().
			Where("url_key = ? AND deleted_at IS NOT NULL", key).Limit(1).Find(&s)
		if res.Error != nil {
			return MediaSource{}, fmt.Errorf("data: read deleted source by key: %w", res.Error)
		}
	}
	if res.RowsAffected == 0 {
		return MediaSource{}, ErrNotFound
	}
	return s, nil
}

// Create inserts a source. A live row with the same address does not block it:
// the manager lets an operator keep two rows for one stream under different
// names or groups. An address whose source was deleted revives that row, so the
// tombstone keeps its slots and its identity when it comes back.
func (d *SourceDAO) Create(ctx context.Context, s *MediaSource) error {
	key := SourceKey(s.URL, s.LocalPath)
	if key == "" {
		return fmt.Errorf("data: source needs a URL or a local path")
	}
	s.URLKey = key
	if s.ID == "" {
		s.ID = NewID()
	}
	var tombstone MediaSource
	res := d.db.WithContext(ctx).Unscoped().
		Where("url_key = ? AND deleted_at IS NOT NULL", key).Limit(1).Find(&tombstone)
	if res.Error != nil {
		return fmt.Errorf("data: find deleted source by key: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return translate(d.db.WithContext(ctx).Create(s).Error)
	}
	s.ID = tombstone.ID
	// The revived row starts unplayed: its old last_played would otherwise put
	// it at the top of 最近打开 with a time from before it was deleted.
	return translate(d.db.WithContext(ctx).Unscoped().Model(&MediaSource{}).Where("id = ?", tombstone.ID).
		Updates(map[string]any{
			"deleted_at":  nil,
			"name":        s.Name,
			"url":         s.URL,
			"url_key":     key,
			"kind":        s.Kind,
			"local_path":  s.LocalPath,
			"last_played": time.Time{},
		}).Error)
}

// Update rewrites the editable fields of one source. Sharing an address with
// another row is allowed; a lookup that needs one answer takes the first.
func (d *SourceDAO) Update(ctx context.Context, s *MediaSource) error {
	key := SourceKey(s.URL, s.LocalPath)
	if key == "" {
		return fmt.Errorf("data: source needs a URL or a local path")
	}
	up := d.db.WithContext(ctx).Model(&MediaSource{}).Where("id = ?", s.ID).
		Updates(map[string]any{
			"name":       s.Name,
			"url":        s.URL,
			"url_key":    key,
			"kind":       s.Kind,
			"local_path": s.LocalPath,
		})
	if up.Error != nil {
		return translate(up.Error)
	}
	if up.RowsAffected == 0 {
		return ErrNotFound
	}
	s.URLKey = key
	return nil
}

// Delete soft-deletes a source: its slots keep referring to it so the operator
// can undo, and the row is hidden from every list.
func (d *SourceDAO) Delete(ctx context.Context, id string) error {
	res := d.db.WithContext(ctx).Delete(&MediaSource{}, "id = ?", id)
	if res.Error != nil {
		return fmt.Errorf("data: delete source: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

// Restore brings a soft-deleted source back, which is the undo behind 撤销删除.
func (d *SourceDAO) Restore(ctx context.Context, id string) error {
	res := d.db.WithContext(ctx).Unscoped().Model(&MediaSource{}).Where("id = ?", id).
		Update("deleted_at", nil)
	if res.Error != nil {
		return fmt.Errorf("data: restore source: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

// TouchPlayed records that a source really played, which is what the recent
// group sorts by. It is a write of one column, so a play does not rewrite a row.
func (d *SourceDAO) TouchPlayed(ctx context.Context, id string, at time.Time) error {
	if at.IsZero() {
		at = time.Now()
	}
	return translate(d.db.WithContext(ctx).Model(&MediaSource{}).Where("id = ?", id).
		Update("last_played", at).Error)
}

// CountInGroup is how many live sources a group holds, for the group list badge.
func (d *SourceDAO) CountInGroup(ctx context.Context, groupID string) (int64, error) {
	return d.Count(ctx, SourceQuery{GroupID: groupID})
}

// translate maps a driver's uniqueness failure onto ErrDuplicate. The message is
// matched because sqlite and the cgo drivers do not share an error type.
func translate(err error) error {
	if err == nil {
		return nil
	}
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "unique") || strings.Contains(msg, "duplicate") {
		return ErrDuplicate
	}
	return fmt.Errorf("data: write: %w", err)
}
