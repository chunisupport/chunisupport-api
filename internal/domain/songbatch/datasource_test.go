package songbatch

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestParseDataSourceType(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		want    DataSourceType
		wantErr error
	}{
		{name: "定義済みのデータソースを受け付ける", value: "mainframe", want: DataSourceMainframe},
		{name: "未定義のデータソースは拒否する", value: "unknown", wantErr: ErrInvalidDataSourceType},
		{name: "大文字は別の値として拒否する", value: "MAINFRAME", wantErr: ErrInvalidDataSourceType},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// When
			got, err := ParseDataSourceType(tt.value)

			// Then
			assert.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestDataSourceType_LocationKindとCanBeDisabled(t *testing.T) {
	tests := []struct {
		sourceType      DataSourceType
		wantKind        LocationKind
		wantCanDisabled bool
	}{
		{sourceType: DataSourceOfficial, wantKind: LocationKindURL, wantCanDisabled: false},
		{sourceType: DataSourceAdditionalSongs, wantKind: LocationKindSheetID, wantCanDisabled: false},
		{sourceType: DataSourceSt1027, wantKind: LocationKindURL, wantCanDisabled: true},
		{sourceType: DataSourceMainframe, wantKind: LocationKindSheetID, wantCanDisabled: true},
		{sourceType: DataSourceOtogeDb, wantKind: LocationKindURL, wantCanDisabled: true},
	}
	for _, tt := range tests {
		t.Run(string(tt.sourceType), func(t *testing.T) {
			// Then
			assert.Equal(t, tt.wantKind, tt.sourceType.LocationKind())
			assert.Equal(t, tt.wantCanDisabled, tt.sourceType.CanBeDisabled())
		})
	}
}
