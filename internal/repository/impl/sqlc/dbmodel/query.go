package dbmodel

import (
	"context"
	"database/sql"
	"math"
	"strings"

	"github.com/leoninew/pomelo-orbit/internal/infrastructure/database/tx"
)

// Queries picks the request/message transaction when present, otherwise the root DB.
func Queries[T any](ctx context.Context, db *sql.DB, newFn func(tx.DbTX) T) T {
	if dbtx, err := tx.DbTXFrom(ctx); err == nil {
		return newFn(dbtx)
	}
	return newFn(db)
}

func SearchPattern(search string) (raw string, pattern string) {
	raw = strings.TrimSpace(search)
	if raw == "" {
		return "", ""
	}
	return raw, "%" + raw + "%"
}

func LowerSearchPattern(search string) (raw string, pattern string) {
	raw = strings.TrimSpace(search)
	if raw == "" {
		return "", ""
	}
	return raw, "%" + strings.ToLower(raw) + "%"
}

// BoundedPageOffset computes a safe int32 OFFSET and reports whether the page
// contains any rows within total. Callers short-circuit when ok is false.
func BoundedPageOffset(page, perPage int, total int64) (int32, bool) {
	if total == 0 || page < 1 || perPage < 1 {
		return 0, false
	}
	if int64(page-1) > math.MaxInt64/int64(perPage) {
		return 0, false
	}
	offset := int64(page-1) * int64(perPage)
	if offset >= total || offset > math.MaxInt32 {
		return 0, false
	}
	return int32(offset), true
}

// UniqueIds removes empty entries and duplicates while preserving input order.
func UniqueIds(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}

// TrimmedNullString converts a string into a nullable SQL string after trimming.
func TrimmedNullString(value string) sql.NullString {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: trimmed, Valid: true}
}
