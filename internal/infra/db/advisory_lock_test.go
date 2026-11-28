package db

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type advisoryLockTestState struct {
	mu           sync.Mutex
	releaseError bool
	releaseValue int64
	closed       int
}

type advisoryLockTestDriver struct{}

var advisoryLockTestStates sync.Map

func init() {
	sql.Register("chunisupport-advisory-lock-test", advisoryLockTestDriver{})
}

func (advisoryLockTestDriver) Open(name string) (driver.Conn, error) {
	state, ok := advisoryLockTestStates.Load(name)
	if !ok {
		return nil, fmt.Errorf("test state %q not found", name)
	}
	return &advisoryLockTestConn{state: state.(*advisoryLockTestState)}, nil
}

type advisoryLockTestConn struct {
	state *advisoryLockTestState
}

func (c *advisoryLockTestConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("Prepare is not used")
}

func (c *advisoryLockTestConn) Close() error {
	c.state.mu.Lock()
	defer c.state.mu.Unlock()
	c.state.closed++
	return nil
}

func (c *advisoryLockTestConn) Begin() (driver.Tx, error) {
	return nil, errors.New("transactions are not used")
}

func (c *advisoryLockTestConn) QueryContext(ctx context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	switch {
	case strings.Contains(query, "GET_LOCK"):
		return newAdvisoryLockTestRows(1), nil
	case strings.Contains(query, "RELEASE_LOCK"):
		c.state.mu.Lock()
		defer c.state.mu.Unlock()
		if c.state.releaseError {
			return nil, errors.New("release failed")
		}
		return newAdvisoryLockTestRows(c.state.releaseValue), nil
	default:
		return nil, fmt.Errorf("unexpected query: %s", query)
	}
}

type advisoryLockTestRows struct {
	value int64
	done  bool
}

func newAdvisoryLockTestRows(value int64) *advisoryLockTestRows {
	return &advisoryLockTestRows{value: value}
}

func (r *advisoryLockTestRows) Columns() []string { return []string{"value"} }
func (r *advisoryLockTestRows) Close() error      { return nil }

func (r *advisoryLockTestRows) Next(dest []driver.Value) error {
	if r.done {
		return io.EOF
	}
	r.done = true
	dest[0] = r.value
	return nil
}

func TestMySQLAdvisoryLock_Release失敗時は接続を破棄する(t *testing.T) {
	// Given
	state := &advisoryLockTestState{releaseError: true, releaseValue: 1}
	dsn := t.Name()
	advisoryLockTestStates.Store(dsn, state)
	t.Cleanup(func() { advisoryLockTestStates.Delete(dsn) })
	db, err := sql.Open("chunisupport-advisory-lock-test", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { db.Close() })
	provider := &advisoryLockProvider{db: sqlx.NewDb(db, "chunisupport-advisory-lock-test")}

	// When
	lock, acquired, err := provider.TryAcquire(context.Background(), "test-lock")
	require.NoError(t, err)
	require.True(t, acquired)
	err = lock.Release(context.Background())

	// Then
	assert.Error(t, err)
	state.mu.Lock()
	closed := state.closed
	state.mu.Unlock()
	assert.Positive(t, closed)
}

func TestMySQLAdvisoryLock_Release結果が1以外ならエラー(t *testing.T) {
	// Given
	state := &advisoryLockTestState{releaseValue: 0}
	dsn := t.Name()
	advisoryLockTestStates.Store(dsn, state)
	t.Cleanup(func() { advisoryLockTestStates.Delete(dsn) })
	db, err := sql.Open("chunisupport-advisory-lock-test", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { db.Close() })
	provider := &advisoryLockProvider{db: sqlx.NewDb(db, "chunisupport-advisory-lock-test")}

	// When
	lock, acquired, err := provider.TryAcquire(context.Background(), "test-lock")
	require.NoError(t, err)
	require.True(t, acquired)
	err = lock.Release(context.Background())

	// Then
	assert.EqualError(t, err, "RELEASE_LOCK failed")
}
