package masterdata

import (
	"context"
	"testing"

	domainmasterdata "github.com/chunisupport/chunisupport-api/internal/domain/masterdata"
	"github.com/chunisupport/chunisupport-api/internal/testutil/mysqltest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPreload_NameFolders(t *testing.T) {
	db := mysqltest.NewDatabase(t, "")
	cache, err := Preload(context.Background(), db)
	require.NoError(t, err)
	want := domainmasterdata.NameFolder{ID: 8, Code: "KA", Name: "か行", SortOrder: 2}
	snapshot := cache.MasterDataMasters()
	assert.Equal(t, want, snapshot.NameFolders["KA"])
	delete(snapshot.NameFolders, "KA")
	assert.Equal(t, want, cache.MasterDataMasters().NameFolders["KA"])
}
