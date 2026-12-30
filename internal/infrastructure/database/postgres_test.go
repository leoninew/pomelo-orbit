package db

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"testing"
)

func TestRebindPostgresPlaceholders(t *testing.T) {
	t.Parallel()
	backtick := string(rune(96))
	query := "SELECT ?, 'it''s ?', \"identifier?\", " + backtick + "item?" + backtick + ", " + backtick + "it" + backtick + backtick + "em?" + backtick + ", -- ?\n /* ? */ ?"
	want := "SELECT $1, 'it''s ?', \"identifier?\", \"item?\", \"it\"\"em?\", -- ?\n /* ? */ $2"

	if got := rebindPostgresPlaceholders(query); got != want {
		t.Fatalf("rebind query = %q, want %q", got, want)
	}
}

func TestPostgresPlaceholderConnectionRebindsExecutionAndPrepare(t *testing.T) {
	t.Parallel()
	connection := &postgresTestConnection{}
	wrapped := &postgresPlaceholderConn{Conn: connection}

	if _, err := wrapped.ExecContext(context.Background(), "UPDATE item SET name = ? WHERE id = ?", nil); err != nil {
		t.Fatalf("exec context: %v", err)
	}
	if connection.execStatement != "UPDATE item SET name = $1 WHERE id = $2" {
		t.Fatalf("exec statement = %q", connection.execStatement)
	}

	if _, err := wrapped.QueryContext(context.Background(), "SELECT '?' AS value, "+string(rune(96))+"id?"+string(rune(96))+" AS name, ? AS id", nil); err != nil {
		t.Fatalf("query context: %v", err)
	}
	if connection.queryStatement != "SELECT '?' AS value, \"id?\" AS name, $1 AS id" {
		t.Fatalf("query statement = %q", connection.queryStatement)
	}

	if _, err := wrapped.Prepare("SELECT ?"); err != nil {
		t.Fatalf("prepare: %v", err)
	}
	if connection.prepareStatement != "SELECT $1" {
		t.Fatalf("prepare statement = %q", connection.prepareStatement)
	}
	if err := wrapped.ResetSession(context.Background()); err != nil {
		t.Fatalf("reset session fallback = %v, want nil", err)
	}
	if !wrapped.IsValid() {
		t.Fatal("is valid fallback = false, want true")
	}
}

func TestPostgresPlaceholderConnectionForwardsValidationAndSessionReset(t *testing.T) {
	t.Parallel()
	t.Run("discards invalid connection on return to pool", func(t *testing.T) {
		t.Parallel()
		netErr := errors.New("connection reset by peer")
		first := &postgresPoolTestConnection{
			valid:   true,
			execErr: netErr,
			onExec: func(c *postgresPoolTestConnection) {
				c.valid = false
			},
		}
		second := &postgresPoolTestConnection{valid: true}
		connector := &postgresPoolTestConnector{conns: []*postgresPoolTestConnection{first, second}}

		database := sql.OpenDB(postgresPlaceholderConnector{Connector: connector})
		defer func() { _ = database.Close() }()

		if _, err := database.ExecContext(context.Background(), "UPDATE item SET name = ?", "a"); !errors.Is(err, netErr) {
			t.Fatalf("first exec err = %v, want %v", err, netErr)
		}
		if !first.closed {
			t.Fatal("expected invalid connection to be closed instead of returned to pool")
		}
		if _, err := database.ExecContext(context.Background(), "UPDATE item SET name = ?", "b"); err != nil {
			t.Fatalf("second exec err = %v", err)
		}
		if connector.connects != 2 {
			t.Fatalf("connect count = %d, want 2", connector.connects)
		}
		if second.execStatement != "UPDATE item SET name = $1" {
			t.Fatalf("second exec statement = %q", second.execStatement)
		}
	})

	t.Run("discards stale idle connection on ResetSession and retries", func(t *testing.T) {
		t.Parallel()
		first := &postgresPoolTestConnection{valid: true}
		second := &postgresPoolTestConnection{valid: true}
		connector := &postgresPoolTestConnector{conns: []*postgresPoolTestConnection{first, second}}

		database := sql.OpenDB(postgresPlaceholderConnector{Connector: connector})
		defer func() { _ = database.Close() }()

		if _, err := database.ExecContext(context.Background(), "UPDATE item SET name = ?", "a"); err != nil {
			t.Fatalf("first exec err = %v", err)
		}
		if first.closed {
			t.Fatal("healthy connection should stay pooled")
		}

		first.resetErr = driver.ErrBadConn
		if _, err := database.ExecContext(context.Background(), "UPDATE item SET name = ?", "b"); err != nil {
			t.Fatalf("second exec err = %v, want transparent retry", err)
		}
		if !first.closed {
			t.Fatal("expected stale connection rejected by ResetSession to be closed")
		}
		if connector.connects != 2 {
			t.Fatalf("connect count = %d, want 2", connector.connects)
		}
		if second.execStatement != "UPDATE item SET name = $1" {
			t.Fatalf("second exec statement = %q", second.execStatement)
		}
	})
}

type postgresPoolTestConnector struct {
	conns    []*postgresPoolTestConnection
	connects int
}

func (c *postgresPoolTestConnector) Connect(context.Context) (driver.Conn, error) {
	if c.connects >= len(c.conns) {
		return nil, errors.New("unexpected extra connect")
	}
	conn := c.conns[c.connects]
	c.connects++
	return conn, nil
}

func (*postgresPoolTestConnector) Driver() driver.Driver {
	return nil
}

type postgresPoolTestConnection struct {
	valid         bool
	closed        bool
	resetErr      error
	execErr       error
	execStatement string
	onExec        func(*postgresPoolTestConnection)
}

func (*postgresPoolTestConnection) Prepare(string) (driver.Stmt, error) {
	return nil, driver.ErrSkip
}

func (c *postgresPoolTestConnection) Close() error {
	c.closed = true
	return nil
}

func (*postgresPoolTestConnection) Begin() (driver.Tx, error) {
	return nil, driver.ErrSkip
}

func (c *postgresPoolTestConnection) ExecContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Result, error) {
	c.execStatement = query
	if c.onExec != nil {
		c.onExec(c)
	}
	if c.execErr != nil {
		return nil, c.execErr
	}
	return driver.RowsAffected(1), nil
}

func (c *postgresPoolTestConnection) ResetSession(context.Context) error {
	return c.resetErr
}

func (c *postgresPoolTestConnection) IsValid() bool {
	return c.valid
}

type postgresTestConnection struct {
	execStatement    string
	queryStatement   string
	prepareStatement string
}

func (c *postgresTestConnection) Prepare(query string) (driver.Stmt, error) {
	c.prepareStatement = query
	return nil, nil
}

func (*postgresTestConnection) Close() error {
	return nil
}

func (*postgresTestConnection) Begin() (driver.Tx, error) {
	return nil, driver.ErrSkip
}

func (c *postgresTestConnection) ExecContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Result, error) {
	c.execStatement = query
	return driver.RowsAffected(1), nil
}

func (c *postgresTestConnection) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	c.queryStatement = query
	return nil, nil
}
