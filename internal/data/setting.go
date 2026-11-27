// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package data

import (
	"context"
	"fmt"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// SettingID is the single row the appearance document lives in.
const SettingID = "app"

// SettingDAO reads and writes the one-row appearance document.
type SettingDAO struct{ db *gorm.DB }

func NewSettingDAO(db *DB) *SettingDAO { return &SettingDAO{db: db.DB} }

// Load returns the stored document, or "" when the player never wrote one.
func (d *SettingDAO) Load(ctx context.Context) (string, error) {
	var row AppSetting
	res := d.db.WithContext(ctx).Where("id = ?", SettingID).Limit(1).Find(&row)
	if res.Error != nil {
		return "", fmt.Errorf("data: read settings: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return "", nil
	}
	return row.ConfigJSON, nil
}

// Save writes the document only when it differs from what is stored, which keeps
// a desktop process from touching the flash on every frame. It reports whether a
// write happened.
func (d *SettingDAO) Save(ctx context.Context, doc string) (bool, error) {
	current, err := d.Load(ctx)
	if err != nil {
		return false, err
	}
	if current == doc {
		return false, nil
	}
	row := AppSetting{ID: SettingID, ConfigJSON: doc}
	err = d.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "id"}},
		UpdateAll: true,
	}).Create(&row).Error
	if err != nil {
		return false, fmt.Errorf("data: write settings: %w", err)
	}
	return true, nil
}
