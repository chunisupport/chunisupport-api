package api_internal

// AdminUserStatisticsResponse は管理者向けユーザー集計APIのレスポンスです。
type AdminUserStatisticsResponse struct {
	TotalUsers                 int `json:"total_users"`
	UsersWithPlayerData        int `json:"users_with_player_data"`
	ActivePlayerDataLast30Days int `json:"active_player_data_last_30_days"`
	// DailyRegistrations は日別新規登録者数の推移です。古い日付順に並びます。
	DailyRegistrations []AdminUserDailyRegistrationResponse `json:"daily_registrations"`
}

// AdminUserDailyRegistrationResponse は日本時間の1日あたりの新規登録者数です。
type AdminUserDailyRegistrationResponse struct {
	// Date は日本時間の日付（YYYY-MM-DD）です。
	Date  string `json:"date"`
	Count int    `json:"count"`
}
