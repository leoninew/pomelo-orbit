package dbmodel

import (
	"math"
	"slices"
	"testing"
	"time"
)

func TestBoundedPageOffset(t *testing.T) {
	if offset, ok := BoundedPageOffset(1, 20, 0); ok || offset != 0 {
		t.Fatalf("total=0 got (%d, %v), want (0, false)", offset, ok)
	}
	if offset, ok := BoundedPageOffset(0, 20, 10); ok || offset != 0 {
		t.Fatalf("page=0 got (%d, %v), want (0, false)", offset, ok)
	}
	if offset, ok := BoundedPageOffset(1, 0, 10); ok || offset != 0 {
		t.Fatalf("perPage=0 got (%d, %v), want (0, false)", offset, ok)
	}
	if offset, ok := BoundedPageOffset(2, 10, 25); !ok || offset != 10 {
		t.Fatalf("page=2 got (%d, %v), want (10, true)", offset, ok)
	}
	if offset, ok := BoundedPageOffset(4, 10, 25); ok || offset != 0 {
		t.Fatalf("out-of-range page got (%d, %v), want (0, false)", offset, ok)
	}
	if offset, ok := BoundedPageOffset(math.MaxInt, 100, math.MaxInt64); ok || offset != 0 {
		t.Fatalf("overflow page got (%d, %v), want (0, false)", offset, ok)
	}
}

func TestUniqueIds(t *testing.T) {
	if got := UniqueIds(nil); got != nil {
		t.Fatalf("UniqueIds(nil) = %v, want nil", got)
	}
	got := UniqueIds([]string{"", "b", "a", "b", "", "c", "a"})
	want := []string{"b", "a", "c"}
	if !slices.Equal(got, want) {
		t.Fatalf("UniqueIds = %v, want %v", got, want)
	}
}

func TestNormalizeUTCAndUTCTime(t *testing.T) {
	zone := time.FixedZone("UTC+8", 8*3600)
	fallback := time.Date(2026, 12, 20, 14, 0, 0, 0, zone)
	if got := NormalizeUTC(time.Time{}, fallback); !got.Equal(fallback) || got.Location() != time.UTC {
		t.Fatalf("NormalizeUTC(zero) = %v (%v), want UTC fallback", got, got.Location())
	}
	value := time.Date(2026, 12, 20, 10, 0, 0, 0, zone)
	if got := NormalizeUTC(value, fallback); !got.Equal(value) || got.Location() != time.UTC {
		t.Fatalf("NormalizeUTC(non-zero) = %v (%v), want UTC value", got, got.Location())
	}
	if got := UTCTime(time.Time{}); !got.IsZero() {
		t.Fatalf("UTCTime(zero) = %v, want zero", got)
	}
	if got := UTCTime(value); !got.Equal(value) || got.Location() != time.UTC {
		t.Fatalf("UTCTime(non-zero) = %v (%v), want UTC value", got, got.Location())
	}
}

func TestTrimmedNullString(t *testing.T) {
	if got := TrimmedNullString("   \t "); got.Valid {
		t.Fatalf("TrimmedNullString(blank) = %+v, want invalid", got)
	}
	got := TrimmedNullString("  demo  ")
	if !got.Valid || got.String != "demo" {
		t.Fatalf("TrimmedNullString(demo) = %+v, want valid 'demo'", got)
	}
}
