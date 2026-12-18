package authsvc

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	jwt "github.com/leoninew/pomelo-orbit/internal/auth/jwt"
	security "github.com/leoninew/pomelo-orbit/internal/common/crypto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

type accessTokenFacts struct {
	repository.AuthStore
	items           []model.MCPAccessToken
	requestedUserId string
}

func (f *accessTokenFacts) ListMCPAccessTokens(_ context.Context, userId string) ([]model.MCPAccessToken, error) {
	f.requestedUserId = userId
	return f.items, nil
}

func TestListMCPAccessTokensDecryptsPresentValues(t *testing.T) {
	const plain = "orbit_mcp_pat_test"
	encrypted, err := security.EncryptString(authTestSecretKey, plain)
	if err != nil {
		t.Fatal(err)
	}
	facts := &accessTokenFacts{items: []model.MCPAccessToken{
		{Id: "available", EncryptedToken: &encrypted},
		{Id: "empty"},
	}}
	service := New(nil, facts, jwt.TokenService{}, nil, authTestSecretKey)
	items, err := service.ListMCPAccessTokens(context.Background(), "owner")
	if err != nil {
		t.Fatal(err)
	}
	if facts.requestedUserId != "owner" || len(items) != 2 || items[0].Token == nil || *items[0].Token != plain || items[1].Token != nil {
		t.Fatal("expected owner-scoped decrypted and absent token values")
	}
	if *facts.items[0].EncryptedToken != encrypted {
		t.Fatal("listing must not replace persisted ciphertext with plaintext")
	}
}

func TestListMCPAccessTokensRejectsUndecryptableValues(t *testing.T) {
	ciphertext, err := security.EncryptString(authTestSecretKey, "orbit_mcp_pat_test")
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct{ name, key, value string }{
		{"invalid ciphertext", authTestSecretKey, "not-a-fernet-token"},
		{"wrong key", "AQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQE=", ciphertext},
	} {
		t.Run(test.name, func(t *testing.T) {
			facts := &accessTokenFacts{items: []model.MCPAccessToken{{EncryptedToken: &test.value}}}
			service := New(nil, facts, jwt.TokenService{}, nil, test.key)
			items, err := service.ListMCPAccessTokens(context.Background(), "owner")
			if !apperror.IsKind(err, apperror.KindInternal) || items != nil {
				t.Fatal("decryption failure must fail the request, not return an empty token")
			}
		})
	}
}

type mcpAuthFacts struct {
	repository.UserStore
	repository.AuthStore
	token    model.MCPAccessToken
	tokenErr error
	user     model.User
	userErr  error
	rolesErr error
	permsErr error
}

func (f *mcpAuthFacts) MCPAccessTokenByHash(context.Context, string) (model.MCPAccessToken, error) {
	if f.tokenErr != nil {
		return model.MCPAccessToken{}, f.tokenErr
	}
	return f.token, nil
}

func (f *mcpAuthFacts) UserById(context.Context, string) (model.User, error) {
	if f.userErr != nil {
		return model.User{}, f.userErr
	}
	return f.user, nil
}

func (f *mcpAuthFacts) UserRoles(context.Context, string) ([]string, error) {
	if f.rolesErr != nil {
		return nil, f.rolesErr
	}
	return []string{"admin"}, nil
}

func (f *mcpAuthFacts) UserPermissions(context.Context, string) ([]string, error) {
	if f.permsErr != nil {
		return nil, f.permsErr
	}
	return []string{"project:read"}, nil
}

func TestAuthenticateMCPAccessTokenErrorClassification(t *testing.T) {
	const validRawToken = "orbit_mcp_pat_valid"
	dsnErr := errors.New("dial tcp 10.0.0.5:5432: postgres://orbit:s3cr3t-dsn-pass@db.internal:5432/orbit: connection refused")
	past := time.Now().UTC().Add(-time.Minute)
	future := time.Now().UTC().Add(time.Hour)
	enabledUser := model.User{Id: "user-1", Username: "admin", Status: "enabled"}
	validToken := model.MCPAccessToken{Id: "tok-1", UserId: enabledUser.Id, ExpiresAt: &future}

	t.Run("invalid, missing, expired, and disabled cases return unauthorized", func(t *testing.T) {
		for _, tc := range []struct {
			name     string
			rawToken string
			facts    *mcpAuthFacts
		}{
			{
				name:     "blank token",
				rawToken: "   ",
				facts:    &mcpAuthFacts{},
			},
			{
				name:     "token not found",
				rawToken: validRawToken,
				facts:    &mcpAuthFacts{tokenErr: repository.ErrNotFound},
			},
			{
				name:     "expired token",
				rawToken: validRawToken,
				facts:    &mcpAuthFacts{token: model.MCPAccessToken{Id: "tok-1", UserId: enabledUser.Id, ExpiresAt: &past}},
			},
			{
				name:     "owner user not found",
				rawToken: validRawToken,
				facts:    &mcpAuthFacts{token: validToken, userErr: repository.ErrNotFound},
			},
			{
				name:     "owner user disabled",
				rawToken: validRawToken,
				facts:    &mcpAuthFacts{token: validToken, user: model.User{Id: enabledUser.Id, Status: "disabled"}},
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				service := New(tc.facts, tc.facts, jwt.TokenService{}, nil, authTestSecretKey)
				_, err := service.AuthenticateMCPAccessToken(context.Background(), tc.rawToken)
				if !apperror.IsKind(err, apperror.KindUnauthorized) {
					t.Fatalf("err = %v, want KindUnauthorized", err)
				}
			})
		}
	})

	t.Run("database failures map to unavailable without leaking DSN details in classified message", func(t *testing.T) {
		for _, tc := range []struct {
			name    string
			facts   *mcpAuthFacts
			wantErr error
		}{
			{
				name:    "token lookup connection refused",
				facts:   &mcpAuthFacts{tokenErr: dsnErr},
				wantErr: dsnErr,
			},
			{
				name:    "token lookup timeout",
				facts:   &mcpAuthFacts{tokenErr: context.DeadlineExceeded},
				wantErr: context.DeadlineExceeded,
			},
			{
				name:    "user lookup failure",
				facts:   &mcpAuthFacts{token: validToken, userErr: dsnErr},
				wantErr: dsnErr,
			},
			{
				name:    "user roles lookup timeout",
				facts:   &mcpAuthFacts{token: validToken, user: enabledUser, rolesErr: context.DeadlineExceeded},
				wantErr: context.DeadlineExceeded,
			},
			{
				name:    "user permissions lookup failure",
				facts:   &mcpAuthFacts{token: validToken, user: enabledUser, permsErr: dsnErr},
				wantErr: dsnErr,
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				service := New(tc.facts, tc.facts, jwt.TokenService{}, nil, authTestSecretKey)
				_, err := service.AuthenticateMCPAccessToken(context.Background(), validRawToken)
				if !apperror.IsKind(err, apperror.KindUnavailable) {
					t.Fatalf("err = %v, want KindUnavailable", err)
				}
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("errors.Is(err, %v) = false (got %v)", tc.wantErr, err)
				}
				classified := apperror.Classify(err)
				if classified.Code != "service_unavailable" || classified.Message != "Database is unavailable while authenticating MCP access token" {
					t.Fatalf("Classify(err) = %+v", classified)
				}
				for _, forbidden := range []string{"s3cr3t-dsn-pass", "db.internal", "10.0.0.5", "connection refused"} {
					if strings.Contains(classified.Message, forbidden) {
						t.Fatalf("classified message %q leaked %q", classified.Message, forbidden)
					}
				}
			})
		}
	})
}
