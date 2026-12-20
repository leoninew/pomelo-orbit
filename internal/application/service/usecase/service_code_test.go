package servicesvc

import (
	"context"
	"strings"
	"testing"

	servicedto "github.com/leoninew/pomelo-orbit/internal/application/service/dto"
	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

type serviceCreateStoreFake struct {
	repository.ServiceStore
	serviceByProjectAndCodeErr error
	created                    model.Service
}

type serviceCreateProjectFake struct{}

func (serviceCreateProjectFake) Project(context.Context, string) (model.Project, error) {
	return model.Project{Id: "project-1"}, nil
}
func (serviceCreateProjectFake) IsProjectMember(context.Context, string, string) (bool, error) {
	return true, nil
}

func (f *serviceCreateStoreFake) ServiceByProjectAndCode(context.Context, string, string) (model.Service, error) {
	return model.Service{}, f.serviceByProjectAndCodeErr
}

func (f *serviceCreateStoreFake) CreateServiceWithComponents(_ context.Context, _ string, service model.Service, _ []model.ServiceComponent) error {
	f.created = service
	return nil
}

func (f *serviceCreateStoreFake) ServiceListItem(context.Context, string, string) (model.ServiceListItem, error) {
	return model.ServiceListItem{
		Id: f.created.Id, ApplicationId: f.created.ApplicationId, Code: f.created.Code,
		VersionId: f.created.VersionId, Status: f.created.Status, ApplicationName: "RAGFlow", ApplicationCode: "ragflow",
	}, nil
}

func (f *serviceCreateStoreFake) ServiceEnvByService(context.Context, string, string) ([]model.ServiceEnv, error) {
	return nil, nil
}

func (f *serviceCreateStoreFake) ServiceComponentsByService(context.Context, string, string) ([]model.ServiceComponent, error) {
	return nil, nil
}

func TestCreateServiceUsesSubmittedCode(t *testing.T) {
	store := &serviceCreateStoreFake{serviceByProjectAndCodeErr: repository.ErrNotFound}
	service := Service{
		project: serviceCreateProjectFake{},
		application: serviceApplicationFake{
			app:     model.Application{Id: "app-1", ProjectId: stringPtr("project-1"), Code: "ragflow"},
			version: model.Version{Id: "version-1", ApplicationId: "app-1"},
			declarations: []model.VersionComponent{{
				Id: "component-1", Name: "ragflow", Image: "ragflow:latest",
			}},
		},
		service:     store,
		transaction: serviceTestTxRunner{},
	}

	view, err := service.CreateService(context.Background(), "user-1", "project-1", servicedto.ServiceCreateInput{ApplicationId: "app-1", VersionId: "version-1", Code: "ragflow-preview"})
	if err != nil {
		t.Fatal(err)
	}
	if store.created.Code != "ragflow-preview" || view.Service.Code != "ragflow-preview" {
		t.Fatalf("service code was not preserved: created=%q view=%q", store.created.Code, view.Service.Code)
	}
}

func TestCreateServiceFromDefinitionPreservesSubmittedStatus(t *testing.T) {
	store := &serviceCreateStoreFake{serviceByProjectAndCodeErr: repository.ErrNotFound}
	service := Service{
		project: serviceCreateProjectFake{},
		application: serviceApplicationFake{
			app:     model.Application{Id: "app-1", ProjectId: stringPtr("project-1"), Code: "ragflow"},
			version: model.Version{Id: "version-1", ApplicationId: "app-1"},
		},
		service:     store,
		transaction: serviceTestTxRunner{},
	}

	view, err := service.CreateServiceFromDefinition(context.Background(), "user-1", "project-1", servicedto.ServiceDefinition{
		Service: model.Service{ApplicationId: "app-1", VersionId: "version-1", Code: "ragflow-imported", Status: status.ServiceStatusRunning},
	})
	if err != nil {
		t.Fatal(err)
	}
	if store.created.Status != status.ServiceStatusRunning || view.Service.Status != status.ServiceStatusRunning {
		t.Fatalf("service status was not preserved: created=%q view=%q", store.created.Status, view.Service.Status)
	}
}

func TestCreateServiceReportsExistingCodeConflict(t *testing.T) {
	store := &serviceCreateStoreFake{}
	service := Service{
		project: serviceCreateProjectFake{},
		application: serviceApplicationFake{
			app: model.Application{Id: "app-1", ProjectId: stringPtr("project-1"), Code: "ragflow"}, version: model.Version{Id: "version-1", ApplicationId: "app-1"},
		},
		service: store,
	}

	_, err := service.CreateService(context.Background(), "user-1", "project-1", servicedto.ServiceCreateInput{ApplicationId: "app-1", VersionId: "version-1", Code: "ragflow-default"})
	if err == nil || !strings.Contains(err.Error(), "Service code already exists") {
		t.Fatalf("create error = %v", err)
	}
}

func TestNormalizeServiceCode(t *testing.T) {
	code, err := normalizeServiceCode(" ragflow-default ")
	if err != nil || code != "ragflow-default" {
		t.Fatalf("code = %q, err = %v", code, err)
	}
	for _, input := range []string{"ragflow_default", "-ragflow", strings.Repeat("a", 64)} {
		if _, err := normalizeServiceCode(input); err == nil {
			t.Fatalf("service code %q must be rejected", input)
		}
	}
}
