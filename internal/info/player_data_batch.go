package info

import "time"

// プレイヤーデータ再計算バッチ（recalculate-player-data）のジョブ管理で使用する定数です。
// 全起動経路で共有するロック名は PlayerDataBatchLockName です。
const (
	// PlayerDataBatchJobHistoryLimit は保持し、管理画面へ返す実行履歴の最大件数です。
	// 新しいジョブを記録した時点で、これを超えた古いジョブを削除します。
	PlayerDataBatchJobHistoryLimit = 50
	// PlayerDataBatchJobFinalizeTimeout は実行結果の記録とロック解放に使う猶予です。
	// 停止シグナルで実行がキャンセルされた後も、中断を記録できるよう独立したタイムアウトを使います。
	PlayerDataBatchJobFinalizeTimeout = 10 * time.Second
)
