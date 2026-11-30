package app

import (
	"context"
	"fmt"

	"github.com/chunisupport/chunisupport-api/internal/config"
	"github.com/chunisupport/chunisupport-api/internal/infra/firebaseauth"
	"github.com/chunisupport/chunisupport-api/internal/usecase"
)

// SetupFirebaseAuthServices は Firebase 認証関連の依存関係をまとめて初期化します。
func SetupFirebaseAuthServices(ctx context.Context, cfg config.Config) (usecase.TokenVerifier, usecase.FirebaseUserDeleter, usecase.FirebaseProviderAccountFinder, error) {
	client, err := firebaseauth.NewAuthClientFromCredentialsFile(ctx, cfg.Firebase.CredentialsFile)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("failed to initialize firebase auth client: %w", err)
	}

	return firebaseauth.NewTokenVerifier(client), firebaseauth.NewFirebaseUserDeleter(client), firebaseauth.NewProviderAccountFinder(client), nil
}
