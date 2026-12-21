package apperror

import (
	"errors"
	"testing"
)

func TestClassify(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want Classification
	}{
		{name: "validation", err: New(KindValidation, "Invalid JSON body"), want: Classification{Code: "validation_failed", Message: "Invalid JSON body"}},
		{name: "unauthorized", err: New(KindUnauthorized, ""), want: Classification{Code: "unauthorized", Message: "Unauthorized."}},
		{name: "forbidden", err: New(KindForbidden, ""), want: Classification{Code: "forbidden", Message: "Forbidden."}},
		{name: "not found", err: New(KindNotFound, ""), want: Classification{Code: "not_found", Message: "Resource not found."}},
		{name: "conflict", err: New(KindConflict, ""), want: Classification{Code: "conflict", Message: "Conflict."}},
		{name: "method not allowed", err: New(KindMethodNotAllowed, ""), want: Classification{Code: "method_not_allowed", Message: "Method not allowed."}},
		{name: "rate limited", err: New(KindRateLimited, ""), want: Classification{Code: "rate_limited", Message: "Too many requests."}},
		{name: "service unavailable", err: New(KindUnavailable, ""), want: Classification{Code: "service_unavailable", Message: "Service unavailable."}},
		{name: "internal ignores message and cause", err: Wrap(KindInternal, "database password", errors.New("token=secret")), want: Classification{Code: "internal_error", Message: "Internal server error."}},
		{name: "unknown error", err: errors.New("database password"), want: Classification{Code: "internal_error", Message: "Internal server error."}},
		{name: "unknown kind ignores custom code", err: NewWithCode(Kind("unexpected"), "unexpected_error", "not for output"), want: Classification{Code: "internal_error", Message: "Internal server error."}},
		{name: "valid custom code", err: NewWithCode(KindConflict, "version_already_published", "Version already published."), want: Classification{Code: "version_already_published", Message: "Version already published."}},
		{name: "invalid custom code", err: NewWithCode(KindConflict, "VersionAlreadyPublished", "Version already published."), want: Classification{Code: "conflict", Message: "Version already published."}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := Classify(tc.err); got != tc.want {
				t.Fatalf("unexpected classification: got %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestAsSupportsWrappedPointerError(t *testing.T) {
	original := &Error{Kind: KindNotFound, Message: "Project not found"}
	wrapped := errors.Join(errors.New("context"), original)

	appErr, ok := As(wrapped)
	if !ok || appErr != *original {
		t.Fatalf("unexpected application error: got %+v, found=%t", appErr, ok)
	}
}

func TestIsServerError(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{name: "nil", err: nil, want: false},
		{name: "validation", err: New(KindValidation, "bad input"), want: false},
		{name: "unauthorized", err: New(KindUnauthorized, "missing token"), want: false},
		{name: "forbidden", err: New(KindForbidden, "denied"), want: false},
		{name: "not found", err: New(KindNotFound, "missing"), want: false},
		{name: "conflict", err: New(KindConflict, "already exists"), want: false},
		{name: "method not allowed", err: New(KindMethodNotAllowed, "wrong method"), want: false},
		{name: "rate limited", err: New(KindRateLimited, "slow down"), want: false},
		{name: "unavailable", err: Wrap(KindUnavailable, "upstream down", errors.New("eof")), want: true},
		{name: "internal", err: Wrap(KindInternal, "db failed", errors.New("eof")), want: true},
		{name: "unknown kind", err: New(Kind("unexpected"), "weird"), want: true},
		{name: "unclassified error", err: errors.New("raw error"), want: true},
		{name: "wrapped pointer client error", err: errors.Join(errors.New("ctx"), &Error{Kind: KindConflict, Message: "conflict"}), want: false},
		{name: "wrapped pointer server error", err: errors.Join(errors.New("ctx"), &Error{Kind: KindUnavailable, Message: "unavailable"}), want: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsServerError(tc.err); got != tc.want {
				t.Fatalf("IsServerError(%v) = %t, want %t", tc.err, got, tc.want)
			}
		})
	}
}
