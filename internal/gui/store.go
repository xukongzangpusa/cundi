// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package gui

import (
	"context"
	"errors"
	"time"

	"github.com/xukongzangpusa/cundi/internal/data"
)

// Library is the narrow slice of the media library the panel uses. It is
// declared here, where it is consumed, so the view can be driven by an
// in-memory implementation in tests while production hands in the sqlite DAOs.
type Library interface {
	ListSources(ctx context.Context, q data.SourceQuery) ([]data.MediaSource, error)
	CountSources(ctx context.Context, q data.SourceQuery) (int64, error)
	GetSource(ctx context.Context, id string) (data.MediaSource, error)
	FindByAddress(ctx context.Context, rawURL, localPath string) (data.MediaSource, error)
	CreateSource(ctx context.Context, s *data.MediaSource) error
	UpdateSource(ctx context.Context, s *data.MediaSource) error
	DeleteSource(ctx context.Context, id string) error
	RestoreSource(ctx context.Context, id string) error
	TouchPlayed(ctx context.Context, id string, at time.Time) error

	ListGroups(ctx context.Context) ([]data.MediaGroup, error)
	CreateGroup(ctx context.Context, name string) (data.MediaGroup, error)
	RenameGroup(ctx context.Context, id, name string) error
	DeleteGroup(ctx context.Context, id string) error
	GroupSlots(ctx context.Context, groupID string) ([]string, error)
	// GroupMembers and GroupCounts are the batched reads the play list refreshes
	// with: one query for every group's rows instead of one per slot.
	GroupMembers(ctx context.Context, groupIDs []string) (map[string][]data.MediaSource, error)
	GroupCounts(ctx context.Context) (map[string]int64, error)
	ReplaceSlots(ctx context.Context, groupID string, slots []string) error
	// CopySlots writes a whole layout without detaching the sources from the
	// other groups they belong to (保存为分组); ReplaceSlots moves them.
	CopySlots(ctx context.Context, groupID string, slots []string) error
	AppendToGroup(ctx context.Context, groupID, sourceID string) error
	// CopyToGroup adds a row to another group and leaves it in the ones it
	// already sits in; AppendToGroup is 移动 and detaches the others.
	CopyToGroup(ctx context.Context, groupID, sourceID string) error
	RemoveFromGroup(ctx context.Context, groupID, sourceID string) error

	// LoadSettings and SaveSettings own the one-row appearance document.
	LoadSettings(ctx context.Context) (string, error)
	SaveSettings(ctx context.Context, doc string) (bool, error)

	// Named layout snapshots: the wall's split, group and slots.
	ListLayouts(ctx context.Context) ([]data.Layout, error)
	CreateLayout(ctx context.Context, name string, split int, groupID string, slots []string) (data.Layout, error)
	GetLayout(ctx context.Context, id string) (data.Layout, []string, error)
	DeleteLayout(ctx context.Context, id string) error
}

// Store adapts the sqlite DAOs to Library. The DAOs have colliding method names
// (Get, List, Create, Delete), so it spells each call out instead of embedding
// them. Settings and Layouts are optional so a wall-only test can pass just the
// two media DAOs.
type Store struct {
	Sources  *data.SourceDAO
	Groups   *data.GroupDAO
	Settings *data.SettingDAO
	Layouts  *data.LayoutDAO
}

func (s Store) ListSources(ctx context.Context, q data.SourceQuery) ([]data.MediaSource, error) {
	return s.Sources.List(ctx, q)
}

func (s Store) CountSources(ctx context.Context, q data.SourceQuery) (int64, error) {
	return s.Sources.Count(ctx, q)
}

func (s Store) GetSource(ctx context.Context, id string) (data.MediaSource, error) {
	return s.Sources.Get(ctx, id)
}

func (s Store) FindByAddress(ctx context.Context, rawURL, localPath string) (data.MediaSource, error) {
	return s.Sources.Occupant(ctx, rawURL, localPath)
}

func (s Store) CreateSource(ctx context.Context, src *data.MediaSource) error {
	return s.Sources.Create(ctx, src)
}

func (s Store) UpdateSource(ctx context.Context, src *data.MediaSource) error {
	return s.Sources.Update(ctx, src)
}

func (s Store) DeleteSource(ctx context.Context, id string) error {
	return s.Sources.Delete(ctx, id)
}

func (s Store) RestoreSource(ctx context.Context, id string) error {
	return s.Sources.Restore(ctx, id)
}

func (s Store) TouchPlayed(ctx context.Context, id string, at time.Time) error {
	return s.Sources.TouchPlayed(ctx, id, at)
}

func (s Store) ListGroups(ctx context.Context) ([]data.MediaGroup, error) {
	return s.Groups.List(ctx)
}

func (s Store) CreateGroup(ctx context.Context, name string) (data.MediaGroup, error) {
	return s.Groups.Create(ctx, name)
}

func (s Store) RenameGroup(ctx context.Context, id, name string) error {
	return s.Groups.Rename(ctx, id, name)
}

func (s Store) DeleteGroup(ctx context.Context, id string) error {
	return s.Groups.Delete(ctx, id)
}

func (s Store) GroupSlots(ctx context.Context, groupID string) ([]string, error) {
	return s.Groups.Slots(ctx, groupID)
}

func (s Store) GroupMembers(ctx context.Context, groupIDs []string) (map[string][]data.MediaSource, error) {
	return s.Groups.Members(ctx, groupIDs)
}

func (s Store) GroupCounts(ctx context.Context) (map[string]int64, error) {
	return s.Groups.Counts(ctx)
}

func (s Store) ReplaceSlots(ctx context.Context, groupID string, slots []string) error {
	return s.Groups.ReplaceSlots(ctx, groupID, slots)
}

func (s Store) CopySlots(ctx context.Context, groupID string, slots []string) error {
	return s.Groups.CopySlots(ctx, groupID, slots)
}

func (s Store) AppendToGroup(ctx context.Context, groupID, sourceID string) error {
	return s.Groups.AppendSource(ctx, groupID, sourceID)
}

func (s Store) CopyToGroup(ctx context.Context, groupID, sourceID string) error {
	return s.Groups.CopySource(ctx, groupID, sourceID)
}

func (s Store) RemoveFromGroup(ctx context.Context, groupID, sourceID string) error {
	return s.Groups.RemoveSource(ctx, groupID, sourceID)
}

func (s Store) LoadSettings(ctx context.Context) (string, error) {
	if s.Settings == nil {
		return "", nil
	}
	return s.Settings.Load(ctx)
}

func (s Store) SaveSettings(ctx context.Context, doc string) (bool, error) {
	if s.Settings == nil {
		return false, nil
	}
	return s.Settings.Save(ctx, doc)
}

func (s Store) ListLayouts(ctx context.Context) ([]data.Layout, error) {
	if s.Layouts == nil {
		return nil, nil
	}
	return s.Layouts.List(ctx)
}

func (s Store) CreateLayout(ctx context.Context, name string, split int, groupID string, slots []string) (data.Layout, error) {
	if s.Layouts == nil {
		return data.Layout{}, errors.New(T("err.noLayoutStore"))
	}
	return s.Layouts.Create(ctx, name, split, groupID, slots)
}

func (s Store) GetLayout(ctx context.Context, id string) (data.Layout, []string, error) {
	if s.Layouts == nil {
		return data.Layout{}, nil, data.ErrNotFound
	}
	return s.Layouts.Get(ctx, id)
}

func (s Store) DeleteLayout(ctx context.Context, id string) error {
	if s.Layouts == nil {
		return data.ErrNotFound
	}
	return s.Layouts.Delete(ctx, id)
}
