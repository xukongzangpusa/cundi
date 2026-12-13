// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package data

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/xukongzangpusa/cundi/internal/crash"
)

const (
	// maintenanceBatchPages bounds one incremental_vacuum statement. Each
	// statement is its own transaction, so the janitor releases the write lock
	// between batches instead of holding it for a long round.
	maintenanceBatchPages = 1000
	// maintenanceFloorPages is where a round stops: below roughly 1024 free
	// pages (4 MiB at sqlite's 4 KiB page size) the remaining holes are not worth
	// the write lock, so they are left for a later round.
	maintenanceFloorPages = 1024
	maintenancePause      = 20 * time.Millisecond
)

// StartMaintenance runs the sqlite janitor until ctx is cancelled. A zero
// interval disables it.
func (d *DB) StartMaintenance(ctx context.Context, interval time.Duration, log *slog.Logger) {
	if interval <= 0 {
		return
	}
	go func() {
		defer crash.Recover("data.maintenance")
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := d.maintain(ctx, log); err != nil && log != nil {
					log.Warn("sqlite maintenance failed", "err", err)
				}
			}
		}
	}()
}

// maintain returns free pages to the filesystem and truncates the WAL. The
// default PASSIVE checkpoint leaves -wal at its high-water size; TRUNCATE gives
// the space back once no reader holds an old snapshot.
func (d *DB) maintain(ctx context.Context, log *slog.Logger) error {
	db := d.WithContext(ctx)
	if err := db.Exec("PRAGMA wal_checkpoint(TRUNCATE)").Error; err != nil {
		return fmt.Errorf("data: wal checkpoint: %w", err)
	}
	pagesBefore, err := d.pragmaInt(ctx, "page_count")
	if err != nil {
		return err
	}
	free, err := d.pragmaInt(ctx, "freelist_count")
	if err != nil {
		return err
	}
	if free <= maintenanceFloorPages {
		return nil
	}
	for free > maintenanceFloorPages {
		batch := int64(maintenanceBatchPages)
		before := free
		if err := d.execDrain(ctx, fmt.Sprintf("PRAGMA incremental_vacuum(%d)", batch)); err != nil {
			return fmt.Errorf("data: incremental vacuum: %w", err)
		}
		next, err := d.pragmaInt(ctx, "freelist_count")
		if err != nil {
			return err
		}
		if next >= before {
			break
		}
		free = next
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(maintenancePause):
		}
	}
	if err := db.Exec("PRAGMA optimize").Error; err != nil && log != nil {
		log.Warn("sqlite optimize failed", "err", err)
	}
	pagesAfter, err := d.pragmaInt(ctx, "page_count")
	if err != nil {
		return err
	}
	if log != nil && pagesBefore > pagesAfter {
		pageSize, _ := d.pragmaInt(ctx, "page_size")
		log.Info("sqlite maintenance returned free pages",
			"pages_before", pagesBefore, "pages_after", pagesAfter,
			"freelist_left", free, "bytes_returned", (pagesBefore-pagesAfter)*pageSize)
	}
	return nil
}

// execDrain runs a statement and consumes every result row. PRAGMA
// incremental_vacuum emits one row per freed page, and the sqlite driver's Exec
// stops after the first row, so Exec alone would free a single page per call.
func (d *DB) execDrain(ctx context.Context, query string) error {
	rows, err := d.WithContext(ctx).Raw(query).Rows()
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
	}
	return rows.Err()
}

func (d *DB) pragmaInt(ctx context.Context, name string) (int64, error) {
	var value int64
	if err := d.WithContext(ctx).Raw("PRAGMA " + name).Scan(&value).Error; err != nil {
		return 0, fmt.Errorf("data: read pragma %s: %w", name, err)
	}
	return value, nil
}
