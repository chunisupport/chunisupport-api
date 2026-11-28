package service

import "github.com/chunisupport/chunisupport-api/internal/domain/constants"

// TransferRatingRecord は移行元の枠と、移行先での譜面の状態を持つ記録です。
type TransferRatingRecord struct {
	RatingSlotRecord
	SlotName  string
	IsDeleted bool
}

// TransferSlotAssignment は移行先で置き換える枠と順位です。
type TransferSlotAssignment struct {
	Name  string
	Order *int
}

// CalculateTransferRating は削除済み譜面がある本枠だけを候補枠とともに再構築します。
// 配置に含まれない譜面には移行元の枠と順位を引き継ぎます。
func CalculateTransferRating(records []TransferRatingRecord) (RatingStats, map[int]TransferSlotAssignment) {
	assignments := make(map[int]TransferSlotAssignment)
	best := transferRatingGroup(records, "best", "best_candidate", constants.BestSlotMaxCount, assignments)
	newest := transferRatingGroup(records, "new", "new_candidate", constants.NewSlotMaxCount, assignments)
	return AggregateOfficialRating(best, newest), assignments
}

func transferRatingGroup(records []TransferRatingRecord, main, candidate string, limit int, assignments map[int]TransferSlotAssignment) []RatingSlotRecord {
	rebuild := false
	for _, record := range records {
		if record.SlotName == main && record.IsDeleted {
			rebuild = true
			break
		}
	}

	pool := make([]RatingSlotRecord, 0, limit)
	for _, record := range records {
		if record.SlotName != main && !(rebuild && record.SlotName == candidate) {
			continue
		}
		if rebuild {
			assignments[record.ChartID] = TransferSlotAssignment{Name: "none"}
		}
		if !record.IsDeleted {
			pool = append(pool, record.RatingSlotRecord)
		}
	}
	if !rebuild {
		return pool
	}

	slots := BuildRatingSlots(pool, limit, constants.CandidateSlotMaxCount)
	for index, record := range slots.Main {
		assignments[record.ChartID] = TransferSlotAssignment{Name: main, Order: new(index + 1)}
	}
	for index, record := range slots.Candidates {
		assignments[record.ChartID] = TransferSlotAssignment{Name: candidate, Order: new(index + 1)}
	}
	return slots.Main
}
