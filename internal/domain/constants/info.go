package constants

const (
	AccountTypePlayer = 1
	AccountTypeEditor = 2
	AccountTypeAdmin  = 3
	AccountTypeExtDev = 4
)

const FullChainRainbowName = "FULL CHAIN RAINBOW"

// IsKnownAccountType は権限IDの大小に依存せず、許可された権限だけを受け入れます。
func IsKnownAccountType(accountTypeID int) bool {
	switch accountTypeID {
	case AccountTypePlayer, AccountTypeEditor, AccountTypeAdmin, AccountTypeExtDev:
		return true
	default:
		return false
	}
}

// AccountTypeIDByName はAPIで使う権限名に対応するIDを返します。
func AccountTypeIDByName(name string) (int, bool) {
	switch name {
	case "PLAYER":
		return AccountTypePlayer, true
	case "EDITOR":
		return AccountTypeEditor, true
	case "ADMIN":
		return AccountTypeAdmin, true
	case "EXTDEV":
		return AccountTypeExtDev, true
	default:
		return 0, false
	}
}
