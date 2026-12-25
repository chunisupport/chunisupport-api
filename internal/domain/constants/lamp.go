package constants

// HardLampAbbrevToName はAPI略称→マスタ名（clear_lamp_types.name）への変換テーブルです。
var HardLampAbbrevToName = map[string]string{
	"HRD": "HARD",
	"BRV": "BRAVE",
	"ABS": "ABSOLUTE",
	"CTS": "CATASTROPHY",
}

// ComboLampAbbrevToName はAPI略称→マスタ名（combo_lamp_types.name）への変換テーブルです。
var ComboLampAbbrevToName = map[string]string{
	"FC": "FULL COMBO",
	"AJ": "ALL JUSTICE",
}

// FullChainAbbrevToName はAPI略称→マスタ名（full_chain_types.name）への変換テーブルです。
var FullChainAbbrevToName = map[string]string{
	"GOLD":     "FULL CHAIN GOLD",
	"PLATINUM": "FULL CHAIN PLATINUM",
	"RAINBOW":  FullChainRainbowName,
}
