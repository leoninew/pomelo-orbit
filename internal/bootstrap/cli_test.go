package bootstrap

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"testing"

	authdto "github.com/leoninew/pomelo-orbit/internal/application/auth/dto"
	authsvc "github.com/leoninew/pomelo-orbit/internal/application/auth/usecase"
	jwt "github.com/leoninew/pomelo-orbit/internal/auth/jwt"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/config"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

type stubProjectCodeStore struct {
	repository.ProjectStore
	project model.Project
	err     error
	code    string
}

func (s *stubProjectCodeStore) ProjectByCode(_ context.Context, code string) (model.Project, error) {
	s.code = code
	if s.err != nil {
		return model.Project{}, s.err
	}
	return s.project, nil
}

func TestCLIProjectResolver(t *testing.T) {
	if _, err := (cliProjectResolver{}).ProjectIdByCode(context.Background(), "   "); !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("blank code err = %v, want KindValidation", err)
	}
	if _, err := (cliProjectResolver{projects: &stubProjectCodeStore{err: repository.ErrNotFound}}).ProjectIdByCode(context.Background(), "missing"); !apperror.IsKind(err, apperror.KindNotFound) {
		t.Fatalf("missing code err = %v, want KindNotFound", err)
	}
	if _, err := (cliProjectResolver{projects: &stubProjectCodeStore{err: errors.New("db error")}}).ProjectIdByCode(context.Background(), "demo"); !apperror.IsKind(err, apperror.KindInternal) {
		t.Fatalf("db err = %v, want KindInternal", err)
	}
	store := &stubProjectCodeStore{project: model.Project{Id: "proj-1", Code: "demo"}}
	id, err := (cliProjectResolver{projects: store}).ProjectIdByCode(context.Background(), " demo ")
	if err != nil || id != "proj-1" || store.code != "demo" {
		t.Fatalf("resolved id=%q code=%q err=%v", id, store.code, err)
	}
}

func TestOpenCLIWiresDNSAndProjectResolver(t *testing.T) {
	cfg := config.Config{
		Database: config.DatabaseConfig{Url: "sqlite:///" + filepath.ToSlash(filepath.Join(t.TempDir(), "pomelo-orbit.db"))},
		Jwt:      config.JwtConfig{SecretKey: "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="},
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	app := New(cfg, logger)
	if err := app.Migrate(); err != nil {
		t.Fatal(err)
	}
	database, err := OpenDatabase(cfg)
	if err != nil {
		t.Fatal(err)
	}
	stores := newDomainStores(database, cfg.Jwt.SecretKey)
	ctx := context.Background()
	admin, err := stores.user.UserByEmail(ctx, "admin@lvh.me")
	if err != nil {
		_ = database.Close()
		t.Fatal(err)
	}
	if err := stores.project.CreateProject(ctx, model.Project{Id: "proj-cli-dns", Name: "Demo", Code: "demo", IsActive: true}, admin.Id); err != nil {
		_ = database.Close()
		t.Fatal(err)
	}
	auth := authsvc.New(stores.user, stores.auth, jwt.NewTokenService(cfg.Jwt.SecretKey), logger, cfg.Jwt.SecretKey)
	created, err := auth.CreateMCPAccessToken(ctx, admin.Id, authdto.MCPAccessTokenCreateInput{Name: "cli-test"})
	if err != nil {
		_ = database.Close()
		t.Fatal(err)
	}
	_ = database.Close()

	cfg.MCP.AccessToken = *created.Token
	app = New(cfg, logger)
	services, closeServices, err := app.openCLI(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer closeServices()

	if services.ActorId != admin.Id || services.DNS == nil || services.Projects == nil {
		t.Fatalf("unexpected openCLI services: actor=%q dns=%v projects=%v", services.ActorId, services.DNS != nil, services.Projects != nil)
	}
	projectId, err := services.Projects.ProjectIdByCode(ctx, "demo")
	if err != nil || projectId != "proj-cli-dns" {
		t.Fatalf("ProjectIdByCode(demo) = %q, err=%v", projectId, err)
	}
	if _, err := services.DNS.ListZones(ctx, services.ActorId, projectId); err == nil {
		t.Fatal("expected dns_not_configured validation error when gateway DNS token is unset")
	} else if classified := apperror.Classify(err); classified.Code != "dns_not_configured" {
		t.Fatalf("ListZones error classification = %+v, want dns_not_configured", classified)
	}
}
