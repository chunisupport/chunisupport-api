package featureflag

import "slices"

const (
	// ProfileComment はプロフィールコメントの取得・保存と、保存時の内容判定を有効にします。
	// 無効な環境ではエンドポイントを登録せず、OpenAI Moderation API も呼びません。
	ProfileComment Name = "profile_comment"
	// ChartConstantResearch はデータ登録のたびにベスト枠・新曲枠と各候補枠を譜面定数調査サイトへ送ります。
	// 無効な環境では送信クライアントを作らず、送信先URLの環境変数も不要です。
	ChartConstantResearch Name = "chart_constant_research"
)

// 機能名の定数を追加するときは、この登録一覧と feature-flag.yml にも必ず追加します。
// 定数だけを追加した場合の登録漏れは自動検出しません。
var registeredNames = []Name{
	ProfileComment,
	ChartConstantResearch,
}

// RegisteredNames は呼び出し元から登録一覧を変更できないようにコピーを返します。
func RegisteredNames() []Name {
	return slices.Clone(registeredNames)
}
