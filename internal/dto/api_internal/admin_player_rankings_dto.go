package api_internal

type AdminRatingRankingDTO struct {
	Ranking []RatingNeighborDTO `json:"ranking"`
}

type AdminOverpowerRankingDTO struct {
	Ranking []OverpowerNeighborDTO `json:"ranking"`
}
