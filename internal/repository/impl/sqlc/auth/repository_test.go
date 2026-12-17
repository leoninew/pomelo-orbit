package authrepo

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/leoninew/pomelo-orbit/internal/config"
	db "github.com/leoninew/pomelo-orbit/internal/infrastructure/database"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

func openAuthTestDB(t *testing.T) *sql.DB {
	t.Helper()
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	database.SetMaxOpenConns(1)
	if err := db.MigrateUp(database, config.DatabaseDriverSQLite); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`PRAGMA foreign_keys = ON`); err != nil {
		t.Fatal(err)
	}
	return database
}

func TestAuthRepositoryLoginHistoryAndOverflowBounds(t *testing.T) {
	database := openAuthTestDB(t)
	ctx := context.Background()
	repo := NewRepository(database)

	cst := time.FixedZone("CST", 8*3600)
	localTime := time.Date(2026, 12, 17, 12, 0, 0, 0, cst)
	ip := "127.0.0.1"
	ua := "orbit-test"
	if err := repo.SaveLoginHistory(ctx, model.LoginHistory{
		Id: "hist-1", UserId: "u-1", Username: "AliceAdmin", IpAddress: &ip, UserAgent: &ua, LoginAt: localTime, Success: true,
	}); err != nil {
		t.Fatal(err)
	}
	if err := repo.SaveLoginHistory(ctx, model.LoginHistory{
		Id: "hist-1", UserId: "u-1", Username: "AliceAdmin", LoginAt: localTime, Success: true,
	}); !errors.Is(err, repository.ErrDuplicate) {
		t.Fatalf("duplicate login history err = %v, want ErrDuplicate", err)
	}

	page, err := repo.ListLoginHistory(ctx, 1, 10, "ALICE")
	if err != nil || page.Total != 1 || len(page.Items) != 1 || page.Items[0].Id != "hist-1" {
		t.Fatalf("search ALICE = %+v, err=%v", page, err)
	}
	if page.Items[0].LoginAt.Location() != time.UTC || !page.Items[0].LoginAt.Equal(localTime.UTC()) {
		t.Fatalf("expected UTC LoginAt, got %v", page.Items[0].LoginAt)
	}

	overflow, err := repo.ListLoginHistory(ctx, math.MaxInt32, 20, "")
	if err != nil || overflow.Total != 1 || len(overflow.Items) != 0 {
		t.Fatalf("overflow page = %+v, err=%v", overflow, err)
	}
	outOfRange, err := repo.ListLoginHistory(ctx, 5, 20, "")
	if err != nil || outOfRange.Total != 1 || len(outOfRange.Items) != 0 {
		t.Fatalf("out-of-range page = %+v, err=%v", outOfRange, err)
	}
}

func TestAuthRepositoryMCPAccessTokenLifecycleAndOwnerIsolation(t *testing.T) {
	database := openAuthTestDB(t)
	ctx := context.Background()
	repo := NewRepository(database)

	var adminId string
	if err := database.QueryRowContext(ctx, `SELECT id FROM user WHERE username = 'admin'`).Scan(&adminId); err != nil {
		t.Fatal(err)
	}
	enc := "encrypted-value"
	cst := time.FixedZone("CST", 8*3600)
	exp := time.Date(2027, 1, 1, 8, 0, 0, 0, cst)
	token := model.MCPAccessToken{
		Id:             "pat-1",
		UserId:         adminId,
		Name:           "Codex Local",
		TokenHash:      "hash-1",
		EncryptedToken: &enc,
		ExpiresAt:      &exp,
		CreatedAt:      time.Date(2026, 12, 17, 12, 0, 0, 0, cst),
	}
	if err := repo.CreateMCPAccessToken(ctx, token); err != nil {
		t.Fatal(err)
	}
	// Duplicate token_hash -> ErrDuplicate.
	if err := repo.CreateMCPAccessToken(ctx, model.MCPAccessToken{
		Id: "pat-2", UserId: adminId, Name: "Dup Hash", TokenHash: "hash-1", CreatedAt: time.Now().UTC(),
	}); !errors.Is(err, repository.ErrDuplicate) {
		t.Fatalf("duplicate hash err = %v, want ErrDuplicate", err)
	}
	// Duplicate PK id -> ErrDuplicate.
	if err := repo.CreateMCPAccessToken(ctx, model.MCPAccessToken{
		Id: "pat-1", UserId: adminId, Name: "Dup ID", TokenHash: "hash-2", CreatedAt: time.Now().UTC(),
	}); !errors.Is(err, repository.ErrDuplicate) {
		t.Fatalf("duplicate PK err = %v, want ErrDuplicate", err)
	}
	// Missing user FK -> ErrMissingReference.
	if err := repo.CreateMCPAccessToken(ctx, model.MCPAccessToken{
		Id: "pat-fk", UserId: "nonexistent-user", Name: "Bad FK", TokenHash: "hash-fk", CreatedAt: time.Now().UTC(),
	}); !errors.Is(err, repository.ErrMissingReference) {
		t.Fatalf("missing user FK err = %v, want ErrMissingReference", err)
	}

	listed, err := repo.ListMCPAccessTokens(ctx, adminId)
	if err != nil || len(listed) != 1 || listed[0].Id != "pat-1" || listed[0].ExpiresAt == nil || !listed[0].ExpiresAt.Equal(exp.UTC()) {
		t.Fatalf("ListMCPAccessTokens = %+v, err=%v", listed, err)
	}
	byHash, err := repo.MCPAccessTokenByHash(ctx, "hash-1")
	if err != nil || byHash.Id != "pat-1" {
		t.Fatalf("MCPAccessTokenByHash = %+v, err=%v", byHash, err)
	}
	if _, err := repo.MCPAccessTokenByHash(ctx, "missing-hash"); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("missing hash err = %v, want ErrNotFound", err)
	}
	forUser, err := repo.MCPAccessTokenForUser(ctx, adminId, "pat-1")
	if err != nil || forUser.Id != "pat-1" {
		t.Fatalf("MCPAccessTokenForUser = %+v, err=%v", forUser, err)
	}

	// Owner-scoped delete prevents another user from revoking pat-1.
	if err := repo.DeleteMCPAccessToken(ctx, "other-user", "pat-1"); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("cross-owner delete err = %v, want ErrNotFound", err)
	}
	if err := repo.DeleteMCPAccessToken(ctx, adminId, "pat-1"); err != nil {
		t.Fatalf("owner delete err = %v", err)
	}
	if err := repo.DeleteMCPAccessToken(ctx, adminId, "pat-1"); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("repeat delete err = %v, want ErrNotFound", err)
	}
}
