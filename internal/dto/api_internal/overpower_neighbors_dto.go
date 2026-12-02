package api_internal

type OverpowerNeighborDTO struct {
	Rank                int     `json:"rank"`
	CalculatedOverpower string  `json:"calculated_overpower"`
	Username            *string `json:"username,omitempty"`
	PlayerName          *string `json:"player_name,omitempty"`
}

type MyOverpowerNeighborsDTO struct {
	Self  *OverpowerNeighborDTO  `json:"self"`
	Above []OverpowerNeighborDTO `json:"above"`
	Below []OverpowerNeighborDTO `json:"below"`
}
