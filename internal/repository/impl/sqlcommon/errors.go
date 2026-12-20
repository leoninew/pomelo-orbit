package sqlcommon

import (
	"database/sql"
	"errors"
	"strings"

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

// TranslateWriteError maps unique/PK and foreign-key constraint violations to
// repository sentinel errors while preserving the original error cause.
func TranslateWriteError(err error) error {
	if err == nil {
		return nil
	}
	if IsUniqueViolation(err) {
		return errors.Join(repository.ErrDuplicate, err)
	}
	if IsForeignKeyViolation(err) {
		return errors.Join(repository.ErrMissingReference, err)
	}
	return TranslateError(err)
}

// TranslateDeleteError maps foreign-key constraint violations on delete to
// repository.ErrReferenced while preserving the original error cause.
func TranslateDeleteError(err error) error {
	if err == nil {
		return nil
	}
	if IsForeignKeyViolation(err) {
		return errors.Join(repository.ErrReferenced, err)
	}
	return TranslateError(err)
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
		errors.As(err, &sqliteErr) && (sqliteErr.Code() == sqlite3.SQLITE_CONSTRAINT_FOREIGNKEY ||
			(sqliteErr.Code() == sqlite3.SQLITE_CONSTRAINT_TRIGGER && strings.Contains(sqliteErr.Error(), "FOREIGN KEY constraint failed")))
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
