package api_internal

type RatingNeighborDTO struct {
	Rank             int     `json:"rank"`
	CalculatedRating string  `json:"calculated_rating"`
	BestAverage      *string `json:"best_average"`
	NewAverage       *string `json:"new_average"`
	Username         *string `json:"username,omitempty"`
	PlayerName       *string `json:"player_name,omitempty"`
}

type MyRatingNeighborsDTO struct {
	Self  *RatingNeighborDTO  `json:"self"`
	Above []RatingNeighborDTO `json:"above"`
	Below []RatingNeighborDTO `json:"below"`
}
