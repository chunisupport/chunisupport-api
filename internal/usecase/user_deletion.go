package usecase

import (
	"context"

	"github.com/chunisupport/chunisupport-api/internal/domain/repository"
)

// deleteUserRows は目標を削除してからユーザーを物理削除します。
// goals は goal_groups を ON DELETE RESTRICT で参照するため、users の削除の連鎖に任せると削除順によって失敗します。
// 管理者による削除と本人の退会で同じ手順を使い、ユーザーに紐づく削除対象が増えたときの直し漏れを防ぎます。
func deleteUserRows(ctx context.Context, exec repository.Executor, goalRepo repository.GoalRepository, userRepo repository.UserRepository, userID int) error {
	if err := goalRepo.DeleteByUserID(ctx, exec, userID); err != nil {
		return err
	}
	return userRepo.DeleteByID(ctx, exec, userID)
}
