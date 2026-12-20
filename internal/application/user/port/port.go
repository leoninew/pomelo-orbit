package userport

import "context"

// TransactionRunner executes multi-step User lifecycle writes inside a single
// short database transaction.
type TransactionRunner interface {
	RunInTransaction(ctx context.Context, fn func(context.Context) error) error
}
