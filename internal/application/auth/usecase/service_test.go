package authsvc

import (
	"context"
	"errors"
	"strings"
	"testing"

	authdto "github.com/leoninew/pomelo-orbit/internal/application/auth/dto"
	jwt "github.com/leoninew/pomelo-orbit/internal/auth/jwt"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
	"golang.org/x/crypto/bcrypt"
)

const authTestSecretKey = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="

func TestLoginRejectsInvalidCSRFToken(t *testing.T) {
	service := New(nil, nil, jwt.TokenService{}, nil, authTestSecretKey)
	_, err := service.Login(context.Background(), authdto.LoginInput{Email: "admin@example.test", Password: "password", CSRFToken: "csrf"})
	if !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("invalid CSRF error=%v", err)
	}
}

type loginFacts struct {
	repository.UserStore
	email string
}

func (f *loginFacts) UserByEmail(_ context.Context, email string) (model.User, error) {
	f.email = email
	return model.User{}, repository.ErrNotFound
}

func TestLoginDoesNotAcceptUsername(t *testing.T) {
	facts := &loginFacts{}
	service := New(facts, nil, jwt.TokenService{}, nil, authTestSecretKey)
	token, err := service.NewCSRFToken()
	if err != nil {
		t.Fatal(err)
	}
	_, err = service.Login(context.Background(), authdto.LoginInput{Email: "admin", Password: "password", CSRFToken: token})
	if !apperror.IsKind(err, apperror.KindUnauthorized) || facts.email != "admin" {
		t.Fatalf("email=%q error=%v", facts.email, err)
	}
}

func TestChangePasswordRejectsWrongOldPassword(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("correct-password"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatal(err)
	}
	service := New(nil, nil, jwt.TokenService{}, nil, authTestSecretKey)
	err = service.ChangePassword(context.Background(), authdto.ChangePasswordInput{User: model.User{PasswordHash: string(hash)}, OldPassword: "wrong", NewPassword: "newpass1"})
	if !apperror.IsKind(err, apperror.KindUnauthorized) {
		t.Fatalf("wrong old password error=%v", err)
	}
	err = service.ChangePassword(context.Background(), authdto.ChangePasswordInput{User: model.User{PasswordHash: string(hash)}, OldPassword: "correct-password", NewPassword: "      "})
	if !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("whitespace-only new password error=%v, want validation", err)
	}
}

func TestLoginPropagatesDatabaseErrorsAndHandlesNilLogger(t *testing.T) {
	dbErr := errors.New("connection refused")
	store := &authServiceStubStore{emailErr: dbErr}
	service := New(store, store, jwt.NewTokenService(authTestSecretKey), nil, authTestSecretKey)
	csrfToken, err := service.NewCSRFToken()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Login(context.Background(), authdto.LoginInput{Email: "admin@example.test", Password: "password", CSRFToken: csrfToken}); !errors.Is(err, dbErr) {
		t.Fatalf("DB error should propagate without being masked as 401, got %v", err)
	}

	hash, err := bcrypt.GenerateFromPassword([]byte("valid-pass"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	okStore := &authServiceStubStore{
		user:         model.User{Id: "u-1", Username: "admin", Email: "admin@example.test", Status: "enabled", PasswordHash: string(hash)},
		markLoginErr: errors.New("warn mark"),
		saveHistErr:  errors.New("warn history"),
	}
	nilLoggerService := New(okStore, okStore, jwt.NewTokenService(authTestSecretKey), nil, authTestSecretKey)
	tok, err := nilLoggerService.Login(context.Background(), authdto.LoginInput{Email: "admin@example.test", Password: "valid-pass", CSRFToken: csrfToken})
	if err != nil || tok == "" {
		t.Fatalf("Login with nil logger failed: tok=%q err=%v", tok, err)
	}
}

func TestMCPAccessTokenNameValidationAndRevoke(t *testing.T) {
	store := &authServiceStubStore{
		user: model.User{Id: "u-1", Username: "admin", Status: "enabled"},
	}
	service := New(store, store, jwt.NewTokenService(authTestSecretKey), nil, authTestSecretKey)

	if _, err := service.CreateMCPAccessToken(context.Background(), "u-1", authdto.MCPAccessTokenCreateInput{Name: strings.Repeat("令", 100)}); err != nil {
		t.Fatalf("100 CJK runes token name should be valid, got %v", err)
	}
	if store.roleCalls != 0 || store.permCalls != 0 {
		t.Fatalf("CreateMCPAccessToken must not query roles/permissions: roles=%d perms=%d", store.roleCalls, store.permCalls)
	}
	for _, badName := range []string{"", "   ", strings.Repeat("令", 101), "bad\nname", "bad\x00name"} {
		if _, err := service.CreateMCPAccessToken(context.Background(), "u-1", authdto.MCPAccessTokenCreateInput{Name: badName}); !apperror.IsKind(err, apperror.KindValidation) {
			t.Fatalf("name %q err = %v, want validation", badName, err)
		}
	}

	if err := service.RevokeMCPAccessToken(context.Background(), "u-1", "   "); !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("blank tokenId err = %v, want validation", err)
	}
	store.deleteTokenErr = repository.ErrNotFound
	if err := service.RevokeMCPAccessToken(context.Background(), "u-1", " tok-missing "); !apperror.IsKind(err, apperror.KindNotFound) {
		t.Fatalf("missing tokenId err = %v, want not found", err)
	}
	if store.deletedUserId != "u-1" || store.deletedTokenId != "tok-missing" {
		t.Fatalf("RevokeMCPAccessToken delete args = (%q, %q)", store.deletedUserId, store.deletedTokenId)
	}
}

type authServiceStubStore struct {
	repository.UserStore
	repository.AuthStore
	user           model.User
	emailErr       error
	markLoginErr   error
	saveHistErr    error
	deleteTokenErr error
	deletedUserId  string
	deletedTokenId string
	roleCalls      int
	permCalls      int
}

func (s *authServiceStubStore) UserByEmail(context.Context, string) (model.User, error) {
	if s.emailErr != nil {
		return model.User{}, s.emailErr
	}
	return s.user, nil
}
func (s *authServiceStubStore) UserById(context.Context, string) (model.User, error) {
	return s.user, nil
}
func (s *authServiceStubStore) UserRoles(context.Context, string) ([]string, error) {
	s.roleCalls++
	return nil, nil
}
func (s *authServiceStubStore) UserPermissions(context.Context, string) ([]string, error) {
	s.permCalls++
	return nil, nil
}
func (s *authServiceStubStore) MarkUserLoggedIn(context.Context, string) error {
	return s.markLoginErr
}
func (s *authServiceStubStore) SaveLoginHistory(context.Context, model.LoginHistory) error {
	return s.saveHistErr
}
func (s *authServiceStubStore) CreateMCPAccessToken(context.Context, model.MCPAccessToken) error {
	return nil
}
func (s *authServiceStubStore) DeleteMCPAccessToken(_ context.Context, userId, tokenId string) error {
	s.deletedUserId, s.deletedTokenId = userId, tokenId
	return s.deleteTokenErr
}
