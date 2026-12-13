package usecase

import (
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	"github.com/chunisupport/chunisupport-api/internal/domain/masterdata"
	"github.com/chunisupport/chunisupport-api/internal/domain/vo/master"
	"github.com/chunisupport/chunisupport-api/internal/info"
)

// buildTemporaryPlayerDataProfile は一時保存データから確認画面用の公式プロフィールを作ります。
// 本人が見慣れた CHUNITHM-NET の表示と見比べられるよう、計算値は使わず公式値をそのまま返します。
// クラスエンブレム・ポゼッション・称号は、登録時と同じ正規化とマスタで解決できたものだけを表示名にします。
func buildTemporaryPlayerDataProfile(payload *PlayerDataPayload, masters *masterdata.PlayerDataMasters) *TemporaryPlayerDataProfile {
	return &TemporaryPlayerDataProfile{
		Name:             payload.Name,
		Level:            payload.Level,
		Rating:           payload.Rating,
		OverpowerValue:   payload.Overpower.Value,
		OverpowerPercent: payload.Overpower.Percentage,
		ClassEmblem:      resolveTemporaryProfileClassEmblem(payload.ClassEmblem.MedalClass, masters.ClassEmblems, func(item master.ClassEmblem) string { return item.Name }),
		ClassEmblemBase:  resolveTemporaryProfileClassEmblem(payload.ClassEmblem.BaseClass, masters.ClassEmblemBases, func(item master.ClassEmblemBase) string { return item.Name }),
		Possession:       resolveTemporaryProfilePossession(payload.Possession, masters),
		TeamName:         trimmedOrNil(payload.Team.Name),
		Honors:           resolveTemporaryProfileHonors(payload.Honors, masters),
		LastPlayed:       trimmedOrNil(payload.LastPlayed),
	}
}

// resolveTemporaryProfileClassEmblem はクラスエンブレム（ベース）を登録時と同じ正規化でマスタ名へ解決します。
func resolveTemporaryProfileClassEmblem[T any](raw string, items map[string]T, nameOf func(T) string) *string {
	item, ok := items[normalizeClassEmblemKey(raw)]
	if !ok {
		return nil
	}
	return new(nameOf(item))
}

// resolveTemporaryProfilePossession はポゼッションを登録時と同じく、解決できなければ normal として返します。
func resolveTemporaryProfilePossession(raw string, masters *masterdata.PlayerDataMasters) string {
	key := strings.ToLower(strings.TrimSpace(raw))
	if _, ok := masters.Possessions[key]; ok {
		return key
	}
	return entity.PossessionNameNormal
}

// resolveTemporaryProfileHonors は登録時に保存対象となる称号だけを、スロット順に返します。
// 表記違いで同じスロットが来た場合は登録時と同じくキーの昇順で先勝ちにし、
// 「お気に入りからランダム」は既存の称号を維持する指定のため表示せず、登録時と同じくそのスロットを使用済みにします。
// 列長を超えて登録時に除外される称号も、表示せずスロットも使用済みにしません。
func resolveTemporaryProfileHonors(honors map[string]PlayerDataHonorPayload, masters *masterdata.PlayerDataMasters) []TemporaryPlayerDataHonor {
	result := make([]TemporaryPlayerDataHonor, 0, info.HonorSlotMax)
	assignedSlots := make(map[int]struct{}, info.HonorSlotMax)
	for _, slot := range randomFavoriteHonorSlots(honors) {
		assignedSlots[slot] = struct{}{}
	}
	for _, slotKey := range slices.Sorted(maps.Keys(honors)) {
		honor := honors[slotKey]
		slot, err := strconv.Atoi(strings.TrimSpace(slotKey))
		if err != nil || slot < info.HonorSlotMin || slot > info.HonorSlotMax {
			continue
		}
		if _, dup := assignedSlots[slot]; dup || honor.Title == info.RandomFavoriteHonorTitle {
			continue
		}
		typeName := strings.ToLower(strings.TrimSpace(honor.Class))
		if _, ok := masters.HonorTypes[typeName]; !ok {
			continue
		}
		var imageURL *string
		storedTitle := honor.Title
		if typeName == info.HonorTypeSP {
			// SP称号は画像でしか表せないため、登録時と同じく画像のないものは扱いません。
			if honor.Img != nil {
				imageURL = trimmedOrNil(*honor.Img)
			}
			if imageURL == nil {
				continue
			}
			// 登録時はSP称号の名前を画像のファイル名として保存するため、長さもその値で判定する。
			storedTitle = honorImageFilename(*honor.Img)
		}
		if honorExceedsStorageLimit(storedTitle, imageURL) {
			continue
		}
		assignedSlots[slot] = struct{}{}
		result = append(result, TemporaryPlayerDataHonor{Slot: slot, Name: honor.Title, TypeName: typeName, ImageURL: imageURL})
	}
	slices.SortFunc(result, func(a, b TemporaryPlayerDataHonor) int { return a.Slot - b.Slot })
	return result
}

// trimmedOrNil は前後の空白を除いた文字列を返し、空なら nil を返します。
func trimmedOrNil(value string) *string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil
	}
	return new(trimmed)
}
