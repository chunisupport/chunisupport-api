package app

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/info"
	infra "github.com/chunisupport/chunisupport-api/internal/infra/repository"
	"github.com/chunisupport/chunisupport-api/internal/infra/transaction"
	"github.com/chunisupport/chunisupport-api/internal/testutil/mysqltest"
	"github.com/chunisupport/chunisupport-api/internal/usecase"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// setupFriendshipMySQL は player-token で認証される利用者（ID 3）と、関係のない非公開ユーザーを登録したDBを用意します。
func setupFriendshipMySQL(t *testing.T) (*sqlx.DB, usecase.FriendshipUsecase) {
	t.Helper()
	db := mysqltest.NewDatabase(t, "")
	_, err := db.Exec(`INSERT INTO users (id, username, is_private) VALUES (3, 'calleruser', 0), (4, 'privateuser', 1)`)
	require.NoError(t, err)
	friendshipUsecase, err := usecase.NewFriendshipUsecase(
		db,
		transaction.NewTransactionManager(db),
		infra.NewUserRepository(db),
		infra.NewFriendshipRepository(),
	)
	require.NoError(t, err)
	return db, friendshipUsecase
}

// insertSentRequests は利用者（ID 3）から、IDが firstID で始まる count 人の新しいユーザーへの申請を作ります。
func insertSentRequests(t *testing.T, exec sqlx.Execer, firstID int, count int) {
	t.Helper()
	for id := firstID; id < firstID+count; id++ {
		_, err := exec.Exec(`INSERT INTO users (id, username) VALUES (?, CONCAT('dummyuser', ?))`, id, id)
		require.NoError(t, err)
		_, err = exec.Exec(`INSERT INTO friendships (user_id, friend_user_id, status_id) VALUES (3, ?, 1)`, id)
		require.NoError(t, err)
	}
}

// 応答が登録の有無で変わると、相手に知られずに非公開ユーザーの存在を確認できてしまう。
// ステータスだけでなく本文まで一致することを、実際のルーティングとDBを通して確認する。
func TestFriendshipRoutesMySQL_関係のない非公開ユーザーと未登録ユーザーへの応答は同じ(t *testing.T) {
	db, friendshipUsecase := setupFriendshipMySQL(t)

	// Then: 申請は相手を探す機能なので、枠に空きがある間は比較の対象にしない
	wantWithFreeSlot := map[string]int{
		"承認": http.StatusNotFound, "拒否": http.StatusNotFound, "取り消し": http.StatusNotFound, "解除": http.StatusNoContent,
	}
	wantWithFullSlot := map[string]int{
		"申請": http.StatusBadRequest,
		"承認": http.StatusNotFound, "拒否": http.StatusNotFound, "取り消し": http.StatusNotFound, "解除": http.StatusNoContent,
	}

	assertSameResponse := func(t *testing.T, want map[string]int) {
		t.Helper()
		// 比較の途中でレート制限に達しないよう、枠の状態ごとにサーバーを作り直す。
		e := newFriendshipTestServer(friendshipUsecase)
		privateOperations := friendshipOperations("privateuser")
		unregisteredOperations := friendshipOperations("unregistered")
		for i, operation := range privateOperations {
			wantStatus, ok := want[operation.name]
			if !ok {
				continue
			}
			t.Run(operation.name, func(t *testing.T) {
				// When
				private := sendFriendshipOperation(e, operation)
				unregistered := sendFriendshipOperation(e, unregisteredOperations[i])

				// Then
				assert.Equal(t, wantStatus, private.Code)
				assert.Equal(t, private.Code, unregistered.Code)
				assert.Equal(t, private.Body.String(), unregistered.Body.String())
			})
		}
	}

	t.Run("枠に空きがある", func(t *testing.T) {
		assertSameResponse(t, wantWithFreeSlot)
	})

	t.Run("枠が上限", func(t *testing.T) {
		// Given: 別のユーザーへの申請で自分の枠を使い切る
		insertSentRequests(t, db, 100, info.FriendshipMaxOutgoingActive)
		assertSameResponse(t, wantWithFullSlot)
	})
}

// 枠を埋める申請と並行して送ったときも、未登録の相手だけ先に user_not_found が返ると存在を確認できてしまう。
func TestFriendshipRoutesMySQL_最後の枠を使う申請と重なった場合も応答は同じ(t *testing.T) {
	// Given: 最後の枠を使う別の申請が、利用者の行をロックしたまま確定していない
	db, friendshipUsecase := setupFriendshipMySQL(t)
	insertSentRequests(t, db, 100, info.FriendshipMaxOutgoingActive-1)
	tx, err := db.Beginx()
	require.NoError(t, err)
	defer tx.Rollback()
	_, err = tx.Exec(`SELECT id FROM users WHERE id = 3 FOR UPDATE`)
	require.NoError(t, err)
	insertSentRequests(t, tx, 100+info.FriendshipMaxOutgoingActive-1, 1)

	// When: 非公開ユーザーと未登録ユーザーへの申請が、完了するかロック待ちになってから確定する
	e := newFriendshipTestServer(friendshipUsecase)
	send := func(username string) <-chan *httptest.ResponseRecorder {
		done := make(chan *httptest.ResponseRecorder, 1)
		go func() { done <- sendFriendshipOperation(e, friendshipOperations(username)[0]) }()
		return done
	}
	privateDone, unregisteredDone := send("privateuser"), send("unregistered")
	require.Eventually(t, func() bool {
		var waiting int
		err := db.Get(&waiting, `SELECT COUNT(DISTINCT w.REQUESTING_ENGINE_TRANSACTION_ID)
			FROM performance_schema.data_lock_waits w
			INNER JOIN performance_schema.data_locks l
				ON l.ENGINE_LOCK_ID = w.REQUESTING_ENGINE_LOCK_ID AND l.ENGINE = w.ENGINE
			WHERE l.OBJECT_SCHEMA = DATABASE() AND l.OBJECT_NAME = 'users'`)
		return err == nil && waiting+len(privateDone)+len(unregisteredDone) == 2
	}, 5*time.Second, 10*time.Millisecond)
	require.NoError(t, tx.Commit())
	private, unregistered := <-privateDone, <-unregisteredDone

	// Then
	assert.Equal(t, http.StatusBadRequest, private.Code)
	assert.Equal(t, private.Code, unregistered.Code)
	assert.Equal(t, private.Body.String(), unregistered.Body.String())
}
