package entity

import (
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/vo/chartconstant"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/notes"
)

// Chart は譜面エンティティを表します
type Chart struct {
	ID             int
	SongID         int
	DifficultyID   int
	Const          chartconstant.ChartConstant
	IsConstUnknown bool
	Notes          *notes.Notes
	NotesDesigner  *string
	UpdatedAt      *time.Time
}

// ChangeConstant は譜面定数と定数不明状態を変更します。
// ChartConstant は生成時に検証済みのため、常に有効な値だけを受け取ります。
func (c *Chart) ChangeConstant(constant chartconstant.ChartConstant, isConstUnknown bool) {
	c.Const = constant
	c.IsConstUnknown = isConstUnknown
}

// Clone は譜面を深く複製します。
func (c *Chart) Clone() *Chart {
	if c == nil {
		return nil
	}
	cloned := *c
	cloned.Notes = clonePointer(c.Notes)
	cloned.NotesDesigner = clonePointer(c.NotesDesigner)
	cloned.UpdatedAt = clonePointer(c.UpdatedAt)
	return &cloned
}
