// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

// Package data owns the local sqlite connection, the schema and every SQL
// access. It is the player's only persistence: media sources, groups, named
// layouts and the appearance document all live in one file under the user's
// configuration directory.
package data

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"github.com/xukongzangpusa/cundi/internal/conf"
)

// Sentinel errors every DAO returns instead of a driver-specific error. Callers
// translate them into one sentence; the gui never matches on error text.
var (
	ErrNotFound  = errors.New("记录不存在")
	ErrDuplicate = errors.New("记录已存在")
)

// DB wraps the gorm handle.
type DB struct {
	*gorm.DB
	closeOnce sync.Once
}

// Open connects to the sqlite file and sets a pool the desktop can honour. An
// empty DSN falls back to conf.DefaultDSN, so a shortcut started anywhere still
// reads the same library.
func Open(cfg conf.DatabaseConfig, log *slog.Logger) (*DB, error) {
	dsn := cfg.DSN
	defaulted := dsn == ""
	if defaulted {
		var err error
		if dsn, err = conf.DefaultDSN(); err != nil {
			return nil, err
		}
	}
	if err := ensureSQLiteDir(dsn); err != nil {
		return nil, err
	}
	if defaulted {
		// The default location moved beside the executable; an operator upgrading
		// from the user-config path must keep the library they already have.
		if err := conf.MigrateLegacyDSN(dsn); err != nil && log != nil {
			log.Warn("legacy database not migrated", "err", err)
		}
	}
	harden := sqliteDSN(dsn, cfg.AutoVacuumEnabled())
	// Convert before gorm opens its pool: connections opened earlier keep the
	// old auto_vacuum mode until they are recreated.
	if cfg.AutoVacuumEnabled() {
		if err := ensureSQLiteAutoVacuum(harden, log); err != nil && log != nil {
			log.Warn("sqlite auto_vacuum conversion skipped", "err", err)
		}
	}

	db, err := gorm.Open(sqlite.Open(harden), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Warn),
	})
	if err != nil {
		return nil, fmt.Errorf("data: open sqlite %s: %w", dsn, err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("data: sql handle: %w", err)
	}
	maxOpen := cfg.MaxOpenConnections()
	sqlDB.SetMaxOpenConns(maxOpen)
	sqlDB.SetMaxIdleConns(cfg.MaxIdleConnections())
	if log != nil {
		log.Info("database connected", "driver", "sqlite", "dsn", dsn, "max_open_conns", maxOpen)
	}
	return &DB{DB: db}, nil
}

// Migrate creates or extends every table the player owns.
//
// Two lessons are baked in here: AutoMigrate never DROPs a column, and
// Migrator.DropColumn matches quoted column names only, so it silently keeps an
// unquoted column. The first schema has no retired column, so neither matters
// yet; a future rename must drop with a bare ALTER TABLE ... DROP COLUMN plus
// Quote() instead of trusting the migrator.
func (d *DB) Migrate() error {
	if err := d.AutoMigrate(
		&MediaSource{},
		&MediaGroup{},
		&GroupSlot{},
		&Layout{},
		&AppSetting{},
	); err != nil {
		return fmt.Errorf("data: migrate: %w", err)
	}
	if err := d.dropLegacyURLKeyUnique(); err != nil {
		return fmt.Errorf("data: migrate url_key index: %w", err)
	}
	return nil
}

// dropLegacyURLKeyUnique frees the address column from its old one-row limit:
// the manager now lets an operator add an address the library already holds
// under another name. AutoMigrate leaves an existing index as it found it, so
// the legacy UNIQUE index is rebuilt as a plain one here. A fresh database gets
// the plain index from AutoMigrate and only the IF NOT EXISTS CREATE runs.
func (d *DB) dropLegacyURLKeyUnique() error {
	type indexRow struct {
		Name   string
		Unique int
	}
	var indexes []indexRow
	if err := d.Raw("PRAGMA index_list('media_source')").Scan(&indexes).Error; err != nil {
		return err
	}
	for _, idx := range indexes {
		if idx.Unique == 0 || idx.Name == "" {
			continue
		}
		var cols []struct{ Name string }
		if err := d.Raw("PRAGMA index_info('" + idx.Name + "')").Scan(&cols).Error; err != nil {
			return err
		}
		if len(cols) == 1 && cols[0].Name == "url_key" {
			if err := d.Exec(`DROP INDEX "` + idx.Name + `"`).Error; err != nil {
				return err
			}
		}
	}
	return d.Exec(`CREATE INDEX IF NOT EXISTS idx_media_source_url_key ON media_source(url_key)`).Error
}

// Close closes the pool exactly once, so a second call after the window is gone
// cannot fail the shutdown.
func (d *DB) Close() error {
	var err error
	d.closeOnce.Do(func() {
		var sqlDB *sql.DB
		if sqlDB, err = d.DB.DB(); err != nil {
			return
		}
		err = sqlDB.Close()
	})
	return err
}

// sqliteBusyTimeout is how long a writer waits for the file lock before giving
// up. Without it a busy database fails immediately.
const sqliteBusyTimeout = 5 * time.Second

// sqliteDSN fills the parameters a desktop sqlite connection needs. Explicit
// user values win: an operator who sets _txlock, busy_timeout, auto_vacuum,
// journal_mode or synchronous keeps theirs. The auto_vacuum pragma has no effect
// on a non-empty database until VACUUM runs; ensureSQLiteAutoVacuum does that
// once, before the pool opens.
func sqliteDSN(dsn string, autoVacuum bool) string {
	if !sqliteQuery(dsn).Has("_txlock") {
		dsn = appendDSNParam(dsn, "_txlock", "immediate")
	}
	q := sqliteQuery(dsn)
	if !hasPragma(q, "busy_timeout") {
		dsn = appendDSNParam(dsn, "_pragma",
			fmt.Sprintf("busy_timeout(%d)", sqliteBusyTimeout.Milliseconds()))
	}
	if !hasPragma(q, "journal_mode") {
		dsn = appendDSNParam(dsn, "_pragma", "journal_mode(WAL)")
	}
	if !hasPragma(q, "synchronous") {
		dsn = appendDSNParam(dsn, "_pragma", "synchronous(NORMAL)")
	}
	if autoVacuum && !hasPragma(sqliteQuery(dsn), "auto_vacuum") {
		dsn = appendDSNParam(dsn, "_pragma", "auto_vacuum(2)")
	}
	return dsn
}

func sqliteQuery(dsn string) url.Values {
	i := strings.IndexByte(dsn, '?')
	if i < 0 || i == len(dsn)-1 {
		return nil
	}
	q, err := url.ParseQuery(dsn[i+1:])
	if err != nil {
		return nil
	}
	return q
}

func hasPragma(q url.Values, name string) bool {
	for _, v := range q["_pragma"] {
		v = strings.TrimSpace(v)
		if v == name || strings.HasPrefix(v, name+"(") || strings.HasPrefix(v, name+"=") {
			return true
		}
	}
	return false
}

func appendDSNParam(dsn, key, value string) string {
	switch {
	case strings.HasSuffix(dsn, "?"), strings.HasSuffix(dsn, "&"):
		return dsn + key + "=" + value
	case strings.Contains(dsn, "?"):
		return dsn + "&" + key + "=" + value
	default:
		return dsn + "?" + key + "=" + value
	}
}

// ensureSQLiteDir creates the directory the database file lives in. A file path
// the operator typed in a directory that does not exist yet must not fail the
// first run.
func ensureSQLiteDir(dsn string) error {
	path := strings.TrimPrefix(dsn, "file:")
	if i := strings.IndexByte(path, '?'); i >= 0 {
		path = path[:i]
	}
	if path == "" || path == ":memory:" || strings.HasPrefix(path, "file::memory:") {
		return nil
	}
	dir := filepath.Dir(path)
	if dir == "." || dir == "" {
		return nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("data: create sqlite dir %s: %w", dir, err)
	}
	return nil
}

// ensureSQLiteAutoVacuum makes incremental auto-vacuum real for a sqlite file. A
// brand-new file sits at auto_vacuum=0 and the pragma has no effect until a full
// VACUUM builds the pointer map incremental_vacuum walks. It must run before the
// gorm pool opens, because connections created earlier keep the old mode until
// they are recreated.
func ensureSQLiteAutoVacuum(dsn string, log *slog.Logger) error {
	handle, err := sql.Open("sqlite", dsn)
	if err != nil {
		return fmt.Errorf("data: open sqlite for auto_vacuum: %w", err)
	}
	defer handle.Close()
	handle.SetMaxOpenConns(1)

	ctx := context.Background()
	conn, err := handle.Conn(ctx)
	if err != nil {
		return fmt.Errorf("data: auto_vacuum connection: %w", err)
	}
	defer conn.Close()

	var mode int
	if err := conn.QueryRowContext(ctx, "PRAGMA auto_vacuum").Scan(&mode); err != nil {
		return fmt.Errorf("data: read auto_vacuum: %w", err)
	}
	var pages int64
	if err := conn.QueryRowContext(ctx, "PRAGMA page_count").Scan(&pages); err != nil {
		return fmt.Errorf("data: read page_count: %w", err)
	}
	if mode == 2 && pages > 0 {
		return nil
	}
	if mode != 2 {
		if log != nil {
			log.Warn("sqlite keeps deleted pages in the file; enabling incremental auto_vacuum (one-time VACUUM)",
				"auto_vacuum", mode)
		}
		if _, err := conn.ExecContext(ctx, "PRAGMA auto_vacuum=INCREMENTAL"); err != nil {
			return fmt.Errorf("data: set auto_vacuum: %w", err)
		}
	}
	if _, err := conn.ExecContext(ctx, "VACUUM"); err != nil {
		return fmt.Errorf("data: one-time vacuum: %w", err)
	}
	if err := conn.QueryRowContext(ctx, "PRAGMA auto_vacuum").Scan(&mode); err != nil {
		return fmt.Errorf("data: verify auto_vacuum: %w", err)
	}
	if mode != 2 {
		return fmt.Errorf("data: auto_vacuum is %d after vacuum, want 2", mode)
	}
	if log != nil {
		log.Info("sqlite incremental auto_vacuum enabled")
	}
	return nil
}
