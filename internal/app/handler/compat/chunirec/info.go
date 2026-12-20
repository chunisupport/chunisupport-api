package chunirec

const (
	undisclosedUserID           = 0
	profileRatingScale          = 100
	profileRatingEpsilon        = 1e-7
	masterGenrePOPSAndAnime     = "POPS & ANIME"
	compatibleGenrePOPSAndAnime = "POPS&ANIME"
	// recentSlotCount は互換元のRECENT枠の件数です。現行の公式レーティングにはRECENT枠がないため、nullで埋めて形だけ返します。
	recentSlotCount = 10
)
