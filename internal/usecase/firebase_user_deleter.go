package usecase

import (
	"context"

	"github.com/chunisupport/chunisupport-api/internal/info"
)

// FirebaseUserDeleter は Firebase ユーザーの物理削除を抽象化します。
type FirebaseUserDeleter interface {
	DeleteUser(ctx context.Context, uid string) error
}

type noopFirebaseUserDeleter struct{}

func (noopFirebaseUserDeleter) DeleteUser(_ context.Context, _ string) error {
	return nil
}

// deleteFirebaseUserAfterCommit はアプリ側の削除・差し替えをコミットした後に Firebase ユーザーを削除します。
// DB の変更は確定済みのため、利用者がタブを閉じるなどしてリクエストがキャンセルされても削除を最後まで行います。
func deleteFirebaseUserAfterCommit(ctx context.Context, deleter FirebaseUserDeleter, uid string) error {
	deleteCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), info.FirebaseUserDeleteTimeout)
	defer cancel()
	return deleter.DeleteUser(deleteCtx, uid)
}
