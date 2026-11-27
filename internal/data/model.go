// 南无飒哆喃 三藐三菩陀 俱胝喃 怛侄他 唵 折隶主隶 准提 娑哈。唵 部林。
// na mo sa duo na, san miao san pu tuo, ju zhi na, da zha tuo, ong, zhe li zhu li, zhun ti, suo ha. ong, bu len.
// author: xukongzangpusa
// email: 459685578@qq.com

package data

import (
	"time"

	"github.com/oklog/ulid/v2"
	"gorm.io/gorm"
)

// NewID returns a sortable ULID, the primary key for every row the player owns.
func NewID() string { return ulid.Make().String() }

// MediaSource is one playable video source. URLKey is the lower-cased URL, kept
// as a plain index: two rows may describe the same address (the manager allows
// it), while the importer still uses the key to find the row it already has.
type MediaSource struct {
	ID         string         `gorm:"primaryKey;size:26"`
	Name       string         `gorm:"size:128;not null"`
	URL        string         `gorm:"size:512;not null;default:''"`
	URLKey     string         `gorm:"size:512;index;not null;default:''"`
	Kind       string         `gorm:"size:16;not null;default:'unknown'"`
	LocalPath  string         `gorm:"size:512;not null;default:''"`
	LastPlayed time.Time      `gorm:"index"`
	DeletedAt  gorm.DeletedAt `gorm:"index"`
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

func (MediaSource) TableName() string { return "media_source" }

// MediaGroup is one group of the play list. all and recent are system groups the
// DAO computes; every other row is a custom group whose slots are stored.
type MediaGroup struct {
	ID   string `gorm:"primaryKey;size:26"`
	Name string `gorm:"size:128;not null"`
	Kind string `gorm:"size:16;not null;default:'custom'"` // all/recent/custom
	// System is deliberately declared without a column default: gorm would treat
	// a zero false as "not set" and write true, which is the exact opposite of
	// what a custom group needs.
	System    bool `gorm:"not null"`
	SortOrder int  `gorm:"not null;default:0"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (MediaGroup) TableName() string { return "media_group" }

// GroupSlot is one window position of a custom group. SlotIndex is the position
// in the grid and SourceID empty means the operator kept the hole on purpose.
type GroupSlot struct {
	GroupID   string `gorm:"primaryKey;size:26"`
	SlotIndex int    `gorm:"primaryKey"`
	SourceID  string `gorm:"size:26;index;not null;default:''"`
}

func (GroupSlot) TableName() string { return "group_slot" }

// Layout is a named snapshot of a split plus the sources on its slots. Loading
// one restores the grid exactly as it was saved, holes included.
type Layout struct {
	ID        string `gorm:"primaryKey;size:26"`
	Name      string `gorm:"size:128;not null"`
	Split     int    `gorm:"not null;default:9"`
	GroupID   string `gorm:"size:26;not null;default:''"`
	SlotsJSON string `gorm:"type:text"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (Layout) TableName() string { return "layout" }

// AppSetting is the single-row appearance document. One row keeps a read cheap
// and makes "write only when a value changed" a single comparison.
type AppSetting struct {
	ID         string `gorm:"primaryKey;size:8"`
	ConfigJSON string `gorm:"type:text"`
	UpdatedAt  time.Time
}

func (AppSetting) TableName() string { return "app_setting" }
