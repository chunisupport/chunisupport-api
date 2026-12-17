package repository

import (
	"context"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
)

type ChunirecDateRepository interface {
	Load(ctx context.Context, tx Executor, playerID int) (entity.ChunirecDateSnapshot, error)
	Apply(ctx context.Context, tx Executor, playerID int, changes []entity.ChunirecDateChange) error
}
