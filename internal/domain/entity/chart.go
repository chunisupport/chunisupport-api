package entity

import (
	"errors"
	"fmt"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/domain/vo/chartconstant"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/displaylevel"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/notes"
)

// ErrChartConstantOutOfLevel は変更後の譜面定数が公式の表示レベル帯から外れていることを表します。
var ErrChartConstantOutOfLevel = errors.New("chart constant is out of official display level")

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
// 楽曲バッチは新規譜面・大型更新のどちらでも現在の定数を公式表示レベル帯に揃えるため、
// 現在の定数が属する表示レベル帯を公式レベルとみなし、帯から外れる定数は ErrChartConstantOutOfLevel で拒否します。
func (c *Chart) ChangeConstant(constant chartconstant.ChartConstant, isConstUnknown bool) error {
	level := displaylevel.FromFloat64(c.Const.Float64())
	if !level.Contains(constant.Float64()) {
		return fmt.Errorf("%w: level=%s, const=%.1f", ErrChartConstantOutOfLevel, level.String(), constant.Float64())
	}
	c.Const = constant
	c.IsConstUnknown = isConstUnknown
	return nil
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
