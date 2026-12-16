package gatewaysvc

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	gatewaydto "github.com/leoninew/pomelo-orbit/internal/application/gateway/dto"
	gatewayport "github.com/leoninew/pomelo-orbit/internal/application/gateway/port"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

type createProjectFacts struct{}

func (createProjectFacts) Project(_ context.Context, id string) (model.Project, error) {
	return model.Project{Id: id}, nil
}
func (createProjectFacts) IsProjectMember(context.Context, string, string) (bool, error) {
	return true, nil
}

type createEnvironmentFacts struct {
	gatewayport.EnvironmentStore
	environment model.Environment
	err         error
}

func (f createEnvironmentFacts) EnvironmentByProject(context.Context, string) (model.Environment, error) {
	return f.environment, f.err
}

type createApplicationFacts struct{ gatewayport.ApplicationStore }

func (createApplicationFacts) ApplicationByProjectAndName(context.Context, string, string) (model.Application, error) {
	return model.Application{}, repository.ErrNotFound
}
func (createApplicationFacts) ApplicationByProjectAndCode(context.Context, string, string) (model.Application, error) {
	return model.Application{}, repository.ErrNotFound
}

type recordingTransaction struct {
	calls int
}

func (t *recordingTransaction) RunInTransaction(ctx context.Context, fn func(context.Context) error) error {
	t.calls++
	return fn(ctx)
}

func validGatewayCreateInput() gatewaydto.GatewayCreateInput {
	image, entrypoint, tlsMode := "traefik:3.6", "web", "none"
	timeout := 20
	return gatewaydto.GatewayCreateInput{
		Code:                    "traefik",
		Name:                    "Traefik",
		InitialComponentImage:   &image,
		RestApiUrl:              model.GatewayRestApiContainerUrl,
		RestApiHostUrl:          model.GatewayRestApiHostUrl,
		InternalDomain:          "example.test",
		DefaultEntrypoint:       &entrypoint,
		TLSMode:                 &tlsMode,
		RestReadyTimeoutSeconds: &timeout,
	}
}

func TestCreateGatewayRequiresConfiguredEnvironment(t *testing.T) {
	txRunner := &recordingTransaction{}
	service := New(createProjectFacts{}, createEnvironmentFacts{err: repository.ErrNotFound}, createApplicationFacts{}, nil, nil, nil, nil, txRunner)
	_, err := service.CreateGateway(context.Background(), "user-1", "project-1", validGatewayCreateInput())
	if err == nil || !apperror.IsKind(err, apperror.KindValidation) || !strings.Contains(err.Error(), "environment is required") {
		t.Fatalf("CreateGateway error = %v, want configured environment validation", err)
	}
	if txRunner.calls != 0 {
		t.Fatalf("RunInTransaction calls = %d, want 0", txRunner.calls)
	}
}

func TestCreateGatewayRendersTemplateOutsideTransaction(t *testing.T) {
	for _, tc := range []struct {
		name      string
		content   string
		wantError string
	}{
		{name: "missing template file", content: "", wantError: "Failed to read Traefik static config template"},
		{name: "invalid template YAML", content: "providers: [", wantError: "Failed to render Traefik static config template"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "traefik.yml")
			if tc.content != "" {
				if err := os.WriteFile(path, []byte(tc.content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			txRunner := &recordingTransaction{}
			service := New(
				createProjectFacts{},
				createEnvironmentFacts{environment: model.Environment{Id: "env-1", ProjectId: "project-1"}},
				createApplicationFacts{},
				nil,
				nil,
				nil,
				nil,
				txRunner,
			).WithStaticConfigPath(path)

			_, err := service.CreateGateway(context.Background(), "user-1", "project-1", validGatewayCreateInput())
			if err == nil || !apperror.IsKind(err, apperror.KindInternal) || !strings.Contains(err.Error(), tc.wantError) {
				t.Fatalf("CreateGateway error = %v, want internal error containing %q", err, tc.wantError)
			}
			if txRunner.calls != 0 {
				t.Fatalf("RunInTransaction calls = %d, want 0 when template read/render fails", txRunner.calls)
			}
		})
	}
}
