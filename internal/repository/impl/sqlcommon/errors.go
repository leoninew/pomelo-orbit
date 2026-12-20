package sqlcommon

import (
	"database/sql"
	"errors"

	"github.com/go-sql-driver/mysql"
	"github.com/lib/pq"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/leoninew/pomelo-orbit/internal/repository"
)

// TranslateError maps database-specific not-found errors to the repository
// contract while preserving the original error text and cause.
func TranslateError(err error) error {
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	return notFoundError{err: err}
}

func IsUniqueViolation(err error) bool {
	var mysqlErr *mysql.MySQLError
	var postgresErr *pq.Error
	var sqliteErr *sqlite.Error
	return errors.As(err, &mysqlErr) && mysqlErr.Number == 1062 ||
		errors.As(err, &postgresErr) && postgresErr.Code == "23505" ||
		errors.As(err, &sqliteErr) && (sqliteErr.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE || sqliteErr.Code() == sqlite3.SQLITE_CONSTRAINT_PRIMARYKEY)
}

func IsForeignKeyViolation(err error) bool {
	var mysqlErr *mysql.MySQLError
	var postgresErr *pq.Error
	var sqliteErr *sqlite.Error
	return errors.As(err, &mysqlErr) && (mysqlErr.Number == 1451 || mysqlErr.Number == 1452) ||
		errors.As(err, &postgresErr) && postgresErr.Code == "23503" ||
		errors.As(err, &sqliteErr) && sqliteErr.Code() == sqlite3.SQLITE_CONSTRAINT_FOREIGNKEY
}

type notFoundError struct {
	err error
}

func (e notFoundError) Error() string {
	return e.err.Error()
}

func (e notFoundError) Unwrap() []error {
	return []error{repository.ErrNotFound, e.err}
}
