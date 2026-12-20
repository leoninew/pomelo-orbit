package db

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	gomysql "github.com/go-sql-driver/mysql"
	"github.com/lib/pq"
	_ "modernc.org/sqlite"

	"github.com/leoninew/pomelo-orbit/internal/config"
)

func Open(cfg config.DatabaseConfig) (*sql.DB, error) {
	return open(cfg, false)
}

func OpenForMigrations(cfg config.DatabaseConfig) (*sql.DB, error) {
	return open(cfg, true)
}

func open(cfg config.DatabaseConfig, forMigrations bool) (*sql.DB, error) {
	parsed, err := cfg.ParseUrl()
	if err != nil {
		return nil, err
	}
	switch cfg.Driver() {
	case config.DatabaseDriverSQLite:
		return openSQLite(parsed)
	case config.DatabaseDriverMySQL:
		return openMySQL(parsed, forMigrations)
	case config.DatabaseDriverPostgres:
		return openPostgres(parsed.String())
	default:
		return nil, fmt.Errorf("unsupported database driver: %s", cfg.Driver())
	}
}

func openSQLite(parsed *url.URL) (*sql.DB, error) {
	// Three slashes introduce a relative path; four retain the absolute path's slash.
	databasePath := filepath.FromSlash(strings.TrimPrefix(parsed.Path, "/"))
	if err := os.MkdirAll(filepath.Dir(databasePath), 0o755); err != nil {
		return nil, fmt.Errorf("create sqlite directory: %w", err)
	}
	fileUrl := url.URL{Scheme: "file", OmitHost: true, Path: filepath.ToSlash(databasePath), RawQuery: parsed.RawQuery}
	database, err := sql.Open("sqlite", fileUrl.String())
	if err != nil {
		return nil, fmt.Errorf("open sqlite database: %w", err)
	}
	database.SetMaxOpenConns(1)
	if err := configureSQLite(database); err != nil {
		_ = database.Close()
		return nil, err
	}
	if err := database.Ping(); err != nil {
		_ = database.Close()
		return nil, fmt.Errorf("ping sqlite database: %w", err)
	}
	return database, nil
}

func configureSQLite(database *sql.DB) error {
	pragmas := []string{
		"PRAGMA busy_timeout = 5000",
		"PRAGMA journal_mode = WAL",
		"PRAGMA foreign_keys = ON",
	}
	for _, pragma := range pragmas {
		if _, err := database.Exec(pragma); err != nil {
			return fmt.Errorf("configure sqlite %s: %w", pragma, err)
		}
	}
	return nil
}

func openMySQL(parsed *url.URL, multiStatements bool) (*sql.DB, error) {
	dsn, err := mysqlDsn(parsed, multiStatements)
	if err != nil {
		return nil, err
	}
	mysqlConfig, err := gomysql.ParseDSN(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse mysql dsn: %w", err)
	}
	connector, err := gomysql.NewConnector(mysqlConfig)
	if err != nil {
		return nil, fmt.Errorf("create mysql connector: %w", err)
	}
	database := sql.OpenDB(mysqlModeConnector{Connector: connector})
	if multiStatements {
		database.SetMaxOpenConns(2)
		database.SetMaxIdleConns(1)
		database.SetConnMaxLifetime(5 * time.Minute)
		database.SetConnMaxIdleTime(2 * time.Minute)
	} else {
		database.SetMaxOpenConns(20)
		database.SetMaxIdleConns(5)
		database.SetConnMaxLifetime(30 * time.Minute)
		database.SetConnMaxIdleTime(5 * time.Minute)
	}
	if err := database.Ping(); err != nil {
		_ = database.Close()
		return nil, fmt.Errorf("ping mysql database: %w", err)
	}
	return database, nil
}

func openPostgres(dsn string) (*sql.DB, error) {
	connector, err := pq.NewConnector(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse postgres dsn: %w", err)
	}
	database := sql.OpenDB(postgresPlaceholderConnector{Connector: connector})
	database.SetMaxOpenConns(20)
	database.SetMaxIdleConns(5)
	database.SetConnMaxLifetime(30 * time.Minute)
	database.SetConnMaxIdleTime(5 * time.Minute)
	if err := database.Ping(); err != nil {
		_ = database.Close()
		return nil, fmt.Errorf("ping postgres database: %w", err)
	}
	return database, nil
}

type mysqlModeConnector struct {
	driver.Connector
}

func (c mysqlModeConnector) Connect(ctx context.Context) (driver.Conn, error) {
	connection, err := c.Connector.Connect(ctx)
	if err != nil {
		return nil, err
	}

	executor, ok := connection.(driver.ExecerContext)
	if !ok {
		_ = connection.Close()
		return nil, fmt.Errorf("mysql driver connection does not support session configuration")
	}
	if _, err := executor.ExecContext(ctx, "SET SESSION sql_mode = IF(FIND_IN_SET('ANSI_QUOTES', @@SESSION.sql_mode), @@SESSION.sql_mode, CONCAT_WS(',', @@SESSION.sql_mode, 'ANSI_QUOTES'))", nil); err != nil {
		_ = connection.Close()
		return nil, fmt.Errorf("enable mysql ANSI_QUOTES mode: %w", err)
	}
	// The pipeline lock must read runs committed by the transaction that held the lock first.
	if _, err := executor.ExecContext(ctx, "SET SESSION TRANSACTION ISOLATION LEVEL READ COMMITTED", nil); err != nil {
		_ = connection.Close()
		return nil, fmt.Errorf("set mysql transaction isolation: %w", err)
	}
	return connection, nil
}

func mysqlDsn(parsed *url.URL, multiStatements bool) (string, error) {
	connection := gomysql.NewConfig()
	if parsed.User != nil {
		connection.User = parsed.User.Username()
		connection.Passwd, _ = parsed.User.Password()
	}
	connection.Net = "tcp"
	port := parsed.Port()
	if port == "" {
		port = "3306"
	}
	connection.Addr = net.JoinHostPort(parsed.Hostname(), port)
	connection.DBName = strings.TrimPrefix(parsed.Path, "/")
	dsn := connection.FormatDSN()
	if parsed.RawQuery != "" {
		dsn += "?" + parsed.RawQuery
	}
	cfg, err := gomysql.ParseDSN(dsn)
	if err != nil {
		return "", fmt.Errorf("parse mysql dsn: %w", err)
	}
	cfg.ParseTime = true
	cfg.MultiStatements = multiStatements
	// A no-op UPDATE is used to lock a pipeline, so rows affected must mean matched rows.
	cfg.ClientFoundRows = true
	return cfg.FormatDSN(), nil
}
