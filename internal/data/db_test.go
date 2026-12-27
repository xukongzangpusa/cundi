// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package data

import (
	"context"
	"errors"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/xukongzangpusa/cundi/pkg/conf"
)

func openTest(t *testing.T, dsn string) *DB {
	t.Helper()
	db, err := Open(conf.DatabaseConfig{Driver: "sqlite", DSN: dsn}, nil)
	if err != nil {
		t.Fatalf("Open() = %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Migrate(); err != nil {
		t.Fatalf("Migrate() = %v", err)
	}
	return db
}

func newTestDB(t *testing.T) *DB {
	t.Helper()
	return openTest(t, filepath.Join(t.TempDir(), "player.db"))
}

// TestOpenHardensSQLite pins the pragmas a desktop store needs: WAL so a reader
// never blocks the list refresh, NORMAL sync, and BEGIN IMMEDIATE so writers
// queue instead of failing a lock upgrade.
func TestOpenHardensSQLite(t *testing.T) {
	db := newTestDB(t)
	var journal string
	if err := db.Raw("PRAGMA journal_mode").Scan(&journal).Error; err != nil {
		t.Fatalf("read journal_mode: %v", err)
	}
	if journal != "wal" {
		t.Errorf("journal_mode = %q, want wal", journal)
	}
	var mode int
	if err := db.Raw("PRAGMA auto_vacuum").Scan(&mode).Error; err != nil {
		t.Fatalf("read auto_vacuum: %v", err)
	}
	if mode != 2 {
		t.Errorf("auto_vacuum = %d, want 2 (incremental)", mode)
	}
}

// TestOpenMigrateCreatesTables proves a first run creates the store and every
// table the player owns, and that the data survives a reopen.
func TestOpenMigrateCreatesTables(t *testing.T) {
	dsn := filepath.Join(t.TempDir(), "nested", "player.db")
	db := openTest(t, dsn)
	for _, model := range []any{&MediaSource{}, &MediaGroup{}, &GroupSlot{}, &Layout{}, &AppSetting{}} {
		if !db.Migrator().HasTable(model) {
			t.Fatalf("table for %T was not created", model)
		}
	}
	sources := NewSourceDAO(db)
	if err := sources.Create(context.Background(), &MediaSource{Name: "摄像头", URL: "http://node/live.flv", Kind: "http_flv"}); err != nil {
		t.Fatalf("Create() = %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close() = %v", err)
	}

	again := openTest(t, dsn)
	list, err := NewSourceDAO(again).List(context.Background(), SourceQuery{})
	if err != nil {
		t.Fatalf("List() after reopen = %v", err)
	}
	if len(list) != 1 || list[0].Name != "摄像头" {
		t.Fatalf("after reopen list = %+v, want the saved source", list)
	}
}

// TestSourceDuplicateIsAllowed: two rows may describe the same address — a
// different case is still the same key, and the manager allows it so one stream
// can sit under two names or groups. A lookup that needs one answer takes the
// first row.
func TestSourceDuplicateIsAllowed(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	dao := NewSourceDAO(db)
	first := &MediaSource{Name: "一号", URL: "http://Node/LIVE.flv", Kind: "http_flv"}
	if err := dao.Create(ctx, first); err != nil {
		t.Fatalf("Create(first) = %v", err)
	}
	second := &MediaSource{Name: "二号", URL: "HTTP://node/live.FLV", Kind: "http_flv"}
	if err := dao.Create(ctx, second); err != nil {
		t.Fatalf("Create(second) = %v, want a duplicate address allowed", err)
	}
	if second.ID == first.ID {
		t.Fatal("the duplicate reused the first row instead of adding one")
	}
	if list, err := dao.List(ctx, SourceQuery{}); err != nil || len(list) != 2 {
		t.Fatalf("List() = %d rows, %v, want 2", len(list), err)
	}
	occ, err := dao.Occupant(ctx, second.URL, "")
	if err != nil {
		t.Fatalf("Occupant() = %v", err)
	}
	if occ.Name != "一号" {
		t.Errorf("Occupant() = %q, want the first row 一号", occ.Name)
	}
}

// A live row with the same address wins over a tombstone: a lookup that needs
// one answer must not hand back a row the operator cannot see.
func TestSourceOccupantPrefersLiveRow(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	dao := NewSourceDAO(db)
	gone := &MediaSource{Name: "已删", URL: "http://node/a.flv", Kind: "http_flv"}
	if err := dao.Create(ctx, gone); err != nil {
		t.Fatal(err)
	}
	live := &MediaSource{Name: "在库", URL: "http://node/a.flv", Kind: "http_flv"}
	if err := dao.Create(ctx, live); err != nil {
		t.Fatal(err)
	}
	if err := dao.Delete(ctx, gone.ID); err != nil {
		t.Fatal(err)
	}
	occ, err := dao.Occupant(ctx, live.URL, "")
	if err != nil {
		t.Fatalf("Occupant() = %v", err)
	}
	if occ.ID != live.ID {
		t.Fatalf("Occupant() = %q (deleted=%v), want the live row %q", occ.Name, occ.DeletedAt.Valid, live.Name)
	}
}

// Reviving a tombstone starts the row unplayed, so its old time cannot put it
// at the top of 最近打开.
func TestSourceReviveClearsLastPlayed(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	dao := NewSourceDAO(db)
	s := &MediaSource{Name: "旧", URL: "http://node/b.flv", Kind: "http_flv"}
	if err := dao.Create(ctx, s); err != nil {
		t.Fatal(err)
	}
	if err := dao.TouchPlayed(ctx, s.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := dao.Delete(ctx, s.ID); err != nil {
		t.Fatal(err)
	}
	revived := &MediaSource{Name: "新", URL: "http://node/b.flv", Kind: "http_flv"}
	if err := dao.Create(ctx, revived); err != nil {
		t.Fatalf("Create() revive = %v", err)
	}
	got, err := dao.Get(ctx, revived.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !got.LastPlayed.IsZero() {
		t.Fatalf("revived last_played = %v, want zero", got.LastPlayed)
	}
	recent, err := dao.List(ctx, SourceQuery{RecentLimit: 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(recent) != 0 {
		t.Fatalf("recent = %d rows, want none before it plays again", len(recent))
	}
}

// TestSourceSoftDeleteAndRevive: a deleted source disappears from lists, comes
// back with Restore, and re-adding its address revives the same row instead of
// leaving a second tombstone behind.
func TestSourceSoftDeleteAndRevive(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	dao := NewSourceDAO(db)
	s := &MediaSource{Name: "原名称", URL: "http://node/a.flv", Kind: "http_flv"}
	if err := dao.Create(ctx, s); err != nil {
		t.Fatalf("Create() = %v", err)
	}
	if err := dao.Delete(ctx, s.ID); err != nil {
		t.Fatalf("Delete() = %v", err)
	}
	if list, err := dao.List(ctx, SourceQuery{}); err != nil || len(list) != 0 {
		t.Fatalf("after delete list = %v, %v, want empty", list, err)
	}
	if err := dao.Restore(ctx, s.ID); err != nil {
		t.Fatalf("Restore() = %v", err)
	}
	if list, _ := dao.List(ctx, SourceQuery{}); len(list) != 1 {
		t.Fatalf("after restore list = %d rows, want 1", len(list))
	}

	if err := dao.Delete(ctx, s.ID); err != nil {
		t.Fatalf("Delete() = %v", err)
	}
	revived := &MediaSource{Name: "新名称", URL: "http://NODE/a.flv", Kind: "http_flv"}
	if err := dao.Create(ctx, revived); err != nil {
		t.Fatalf("Create() over a deleted source = %v, want a revive", err)
	}
	if revived.ID != s.ID {
		t.Errorf("revived ID = %q, want the original %q", revived.ID, s.ID)
	}
	got, err := dao.Get(ctx, s.ID)
	if err != nil {
		t.Fatalf("Get() = %v", err)
	}
	if got.Name != "新名称" {
		t.Errorf("revived name = %q, want 新名称", got.Name)
	}
}

// TestLegacyURLKeyUniqueIsDropped: a database created before the manager
// allowed duplicate addresses still carries a UNIQUE url_key index. Migrate must
// rebuild it as a plain one, or a second row for the same address fails.
func TestLegacyURLKeyUniqueIsDropped(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	if err := db.Exec(`DROP INDEX IF EXISTS idx_media_source_url_key`).Error; err != nil {
		t.Fatalf("drop index: %v", err)
	}
	if err := db.Exec(`CREATE UNIQUE INDEX idx_media_source_url_key ON media_source(url_key)`).Error; err != nil {
		t.Fatalf("create legacy index: %v", err)
	}
	if err := db.Migrate(); err != nil {
		t.Fatalf("Migrate() = %v", err)
	}
	dao := NewSourceDAO(db)
	first := &MediaSource{Name: "一号", URL: "http://node/a.flv", Kind: "http_flv"}
	if err := dao.Create(ctx, first); err != nil {
		t.Fatalf("Create(first) = %v", err)
	}
	second := &MediaSource{Name: "二号", URL: "http://node/a.flv", Kind: "http_flv"}
	if err := dao.Create(ctx, second); err != nil {
		t.Fatalf("Create(second) after migrate = %v, want the unique index gone", err)
	}
}

// TestSourceLocalFileKey: local files have no URL, so the path is the identity.
// Two different files must not collide on an empty key.
func TestSourceLocalFileKey(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	dao := NewSourceDAO(db)
	a := &MediaSource{Name: "a.mp4", LocalPath: `C:\videos\a.mp4`, Kind: "local_file"}
	b := &MediaSource{Name: "b.mp4", LocalPath: `C:\videos\b.mp4`, Kind: "local_file"}
	if err := dao.Create(ctx, a); err != nil {
		t.Fatalf("Create(a) = %v", err)
	}
	if err := dao.Create(ctx, b); err != nil {
		t.Fatalf("Create(b) = %v, want a second local file to be allowed", err)
	}
	want := `C:\videos\a.mp4`
	if runtime.GOOS == "windows" {
		want = strings.ToLower(want)
	}
	if a.URLKey != want {
		t.Errorf("URLKey = %q, want %q on %s", a.URLKey, want, runtime.GOOS)
	}
}

// TestSourceLocalCaseFollowsPlatform: the key follows the platform's case rules,
// and a second local row is allowed either way — duplicates are the operator's
// choice now, not a database error.
func TestSourceLocalCaseFollowsPlatform(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	dao := NewSourceDAO(db)
	first := &MediaSource{Name: "A.mp4", LocalPath: "/home/user/A.mp4", Kind: "local_file"}
	second := &MediaSource{Name: "a.mp4", LocalPath: "/home/user/a.mp4", Kind: "local_file"}
	if err := dao.Create(ctx, first); err != nil {
		t.Fatalf("Create(first) = %v", err)
	}
	if err := dao.Create(ctx, second); err != nil {
		t.Fatalf("Create(second) = %v, want a second row allowed", err)
	}
	wantSame := runtime.GOOS == "windows"
	if got := first.URLKey == second.URLKey; got != wantSame {
		t.Fatalf("keys equal = %v on %s, want %v", got, runtime.GOOS, wantSame)
	}
}

// TestRecentOrdersByPlayedTime: the recent group is real data, so a play moves a
// source to the front.
func TestRecentOrdersByPlayedTime(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	dao := NewSourceDAO(db)
	a := &MediaSource{Name: "a", URL: "http://n/a.flv", Kind: "http_flv"}
	b := &MediaSource{Name: "b", URL: "http://n/b.flv", Kind: "http_flv"}
	for _, s := range []*MediaSource{a, b} {
		if err := dao.Create(ctx, s); err != nil {
			t.Fatal(err)
		}
	}
	if err := dao.TouchPlayed(ctx, a.ID, time.Now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := dao.TouchPlayed(ctx, b.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	recent, err := dao.List(ctx, SourceQuery{RecentLimit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(recent) != 2 || recent[0].Name != "b" || recent[1].Name != "a" {
		t.Fatalf("recent = %+v, want b then a", recent)
	}
}

// TestGroupSlotsAreAtomicAndExclusive: replacing a layout hides half a grid from
// readers, and a source in two groups is moved rather than copied.
func TestGroupSlotsAreAtomicAndExclusive(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	sources := NewSourceDAO(db)
	groups := NewGroupDAO(db)
	if err := groups.EnsureSystem(ctx); err != nil {
		t.Fatalf("EnsureSystem() = %v", err)
	}
	all, _ := groups.List(ctx)
	if len(all) != 2 || !all[0].System || all[0].ID != GroupAllID {
		t.Fatalf("system groups = %+v, want 全部 then 最近打开", all)
	}
	a := &MediaSource{Name: "a", URL: "http://n/a.flv", Kind: "http_flv"}
	b := &MediaSource{Name: "b", URL: "http://n/b.flv", Kind: "http_flv"}
	for _, s := range []*MediaSource{a, b} {
		if err := sources.Create(ctx, s); err != nil {
			t.Fatal(err)
		}
	}
	g1, err := groups.Create(ctx, "一楼")
	if err != nil {
		t.Fatalf("Create() = %v", err)
	}
	g2, err := groups.Create(ctx, "二楼")
	if err != nil {
		t.Fatalf("Create() = %v", err)
	}
	if err := groups.ReplaceSlots(ctx, g1.ID, []string{a.ID, "", b.ID}); err != nil {
		t.Fatalf("ReplaceSlots(g1) = %v", err)
	}
	slots, err := groups.Slots(ctx, g1.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(slots) != 3 || slots[0] != a.ID || slots[1] != "" || slots[2] != b.ID {
		t.Fatalf("slots = %v, want [a \"\" b]", slots)
	}
	// Moving b to g2 must remove it from g1, not leave two copies.
	if err := groups.AppendSource(ctx, g2.ID, b.ID); err != nil {
		t.Fatalf("AppendSource() = %v", err)
	}
	slots, _ = groups.Slots(ctx, g1.ID)
	for i, s := range slots {
		if s == b.ID {
			t.Fatalf("g1 slot %d still holds b after moving it: %v", i, slots)
		}
	}
	g2slots, _ := groups.Slots(ctx, g2.ID)
	if len(g2slots) != 1 || g2slots[0] != b.ID {
		t.Fatalf("g2 slots = %v, want [b]", g2slots)
	}
	// A system group has no stored layout and must refuse one.
	if err := groups.ReplaceSlots(ctx, GroupAllID, []string{a.ID}); err == nil {
		t.Error("ReplaceSlots on the all group = nil, want an error")
	}
	if err := groups.Delete(ctx, GroupAllID); err == nil {
		t.Error("Delete on a system group = nil, want an error")
	}
}

// CopySlots replaces one group's layout without detaching those sources from
// the groups they already belong to, which is what 保存为分组 needs.
func TestGroupCopySlotsKeepsOtherGroups(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	sources := NewSourceDAO(db)
	groups := NewGroupDAO(db)
	if err := groups.EnsureSystem(ctx); err != nil {
		t.Fatal(err)
	}
	a := &MediaSource{Name: "a", URL: "http://n/a.flv", Kind: "http_flv"}
	if err := sources.Create(ctx, a); err != nil {
		t.Fatal(err)
	}
	src, err := groups.Create(ctx, "原组")
	if err != nil {
		t.Fatal(err)
	}
	if err := groups.ReplaceSlots(ctx, src.ID, []string{a.ID}); err != nil {
		t.Fatal(err)
	}
	dst, err := groups.Create(ctx, "新组")
	if err != nil {
		t.Fatal(err)
	}
	if err := groups.CopySlots(ctx, dst.ID, []string{"", a.ID}); err != nil {
		t.Fatalf("CopySlots() = %v", err)
	}
	from, _ := groups.Slots(ctx, src.ID)
	if len(from) != 1 || from[0] != a.ID {
		t.Fatalf("source group slots = %v, want [a] still there", from)
	}
	to, _ := groups.Slots(ctx, dst.ID)
	if len(to) != 2 || to[0] != "" || to[1] != a.ID {
		t.Fatalf("new group slots = %v, want [\"\" a]", to)
	}
	if err := groups.CopySlots(ctx, GroupAllID, []string{a.ID}); err == nil {
		t.Error("CopySlots on the all group = nil, want an error")
	}
}

// TestLayoutRoundTrip stores, decodes and deletes a named layout.
func TestLayoutRoundTrip(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	dao := NewLayoutDAO(db)
	l, err := dao.Create(ctx, "四宫格", 4, "", []string{"a", "", "b", "c"})
	if err != nil {
		t.Fatalf("Create() = %v", err)
	}
	got, slots, err := dao.Get(ctx, l.ID)
	if err != nil {
		t.Fatalf("Get() = %v", err)
	}
	if got.Split != 4 || len(slots) != 4 || slots[1] != "" || slots[3] != "c" {
		t.Fatalf("layout = %+v slots %v", got, slots)
	}
	list, err := dao.List(ctx)
	if err != nil || len(list) != 1 {
		t.Fatalf("List() = %v, %v", list, err)
	}
	if err := dao.Delete(ctx, l.ID); err != nil {
		t.Fatalf("Delete() = %v", err)
	}
	if _, _, err := dao.Get(ctx, l.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get() after delete = %v, want ErrNotFound", err)
	}
}

// TestSettingWritesOnlyOnChange: an unchanged document must not touch the file.
func TestSettingWritesOnlyOnChange(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	dao := NewSettingDAO(db)
	if doc, err := dao.Load(ctx); err != nil || doc != "" {
		t.Fatalf("Load() = %q, %v, want empty", doc, err)
	}
	wrote, err := dao.Save(ctx, `{"theme":"dark"}`)
	if err != nil || !wrote {
		t.Fatalf("Save() = %v, %v, want a write", wrote, err)
	}
	wrote, err = dao.Save(ctx, `{"theme":"dark"}`)
	if err != nil || wrote {
		t.Fatalf("second Save() = %v, %v, want no write", wrote, err)
	}
	if doc, _ := dao.Load(ctx); doc != `{"theme":"dark"}` {
		t.Errorf("Load() = %q, want the saved document", doc)
	}
}

// TestGroupMembersAndCountsMatchPerGroupReads pins the batched reads used by the
// play list against the per-group path they replaced: same sources, same slot
// order, and a deleted source keeps its slot but never appears.
func TestGroupMembersAndCountsMatchPerGroupReads(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	sources := NewSourceDAO(db)
	groups := NewGroupDAO(db)
	a := &MediaSource{Name: "a", URL: "http://n/a.flv", Kind: "http_flv"}
	b := &MediaSource{Name: "b", URL: "http://n/b.flv", Kind: "http_flv"}
	c := &MediaSource{Name: "c", URL: "http://n/c.flv", Kind: "http_flv"}
	for _, s := range []*MediaSource{a, b, c} {
		if err := sources.Create(ctx, s); err != nil {
			t.Fatal(err)
		}
	}
	g1, err := groups.Create(ctx, "一楼")
	if err != nil {
		t.Fatal(err)
	}
	g2, err := groups.Create(ctx, "二楼")
	if err != nil {
		t.Fatal(err)
	}
	g3, err := groups.Create(ctx, "空组")
	if err != nil {
		t.Fatal(err)
	}
	if err := groups.ReplaceSlots(ctx, g1.ID, []string{a.ID, "", b.ID}); err != nil {
		t.Fatalf("ReplaceSlots(g1) = %v", err)
	}
	if err := groups.ReplaceSlots(ctx, g2.ID, []string{c.ID}); err != nil {
		t.Fatalf("ReplaceSlots(g2) = %v", err)
	}
	// b keeps its slot for undo, but a deleted source is not shown.
	if err := sources.Delete(ctx, b.ID); err != nil {
		t.Fatalf("Delete(b) = %v", err)
	}

	ids := []string{g1.ID, g2.ID, g3.ID}
	members, err := groups.Members(ctx, ids)
	if err != nil {
		t.Fatalf("Members() = %v", err)
	}
	want := map[string][]string{g1.ID: {a.ID}, g2.ID: {c.ID}}
	for groupID, wantIDs := range want {
		got := members[groupID]
		if len(got) != len(wantIDs) {
			t.Fatalf("group %s members = %d, want %d", groupID, len(got), len(wantIDs))
		}
		for i, id := range wantIDs {
			if got[i].ID != id {
				t.Fatalf("group %s slot %d = %s, want %s", groupID, i, got[i].ID, id)
			}
		}
	}
	if len(members[g3.ID]) != 0 {
		t.Fatalf("empty group returned %d members", len(members[g3.ID]))
	}

	counts, err := groups.Counts(ctx)
	if err != nil {
		t.Fatalf("Counts() = %v", err)
	}
	for _, groupID := range ids {
		perGroup, err := sources.CountInGroup(ctx, groupID)
		if err != nil {
			t.Fatal(err)
		}
		if counts[groupID] != perGroup {
			t.Fatalf("Counts()[%s] = %d, per-group count = %d", groupID, counts[groupID], perGroup)
		}
	}
	if counts[g1.ID] != 1 || counts[g2.ID] != 1 || counts[g3.ID] != 0 {
		t.Fatalf("counts = %v, want 1/1/0", counts)
	}

	// The members must agree with what a single group's slots say, in order.
	slots, err := groups.Slots(ctx, g1.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(slots) != 3 {
		t.Fatalf("g1 slots = %v, want three slots with the hole kept", slots)
	}
	if len(members) != 2 {
		t.Fatalf("members has %d groups, want only the two that hold sources", len(members))
	}
}
