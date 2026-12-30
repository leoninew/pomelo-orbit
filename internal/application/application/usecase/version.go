package applicationsvc

import (
	"context"
	"errors"
	"strings"

	applicationdto "github.com/leoninew/pomelo-orbit/internal/application/application/dto"
	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	idutil "github.com/leoninew/pomelo-orbit/internal/common/util"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

type definitionVersionsPlan struct {
	ordered     []applicationdto.VersionDefinition
	returnOrder []string
	bySourceId  map[string]applicationdto.VersionDefinition
}

func optionalText(value *string) *string {
	if value == nil {
		return nil
	}
	text := *value
	return &text
}

func versionWriteError(action string, label string, err error) error {
	if errors.Is(err, repository.ErrDuplicate) {
		return apperror.New(apperror.KindValidation, "Version label '"+strings.TrimSpace(label)+"' already exists")
	}
	if errors.Is(err, repository.ErrMissingReference) {
		return apperror.New(apperror.KindValidation, "Artifact registry does not exist")
	}
	return apperror.Wrap(apperror.KindInternal, action, err)
}

func (s Service) ListVersions(ctx context.Context, userId string, projectId string, applicationId string) ([]applicationdto.VersionView, error) {
	app, err := s.loadApplicationForUser(ctx, userId, projectId, applicationId)
	if err != nil {
		return nil, err
	}
	versions, err := s.application.ListVersions(ctx, projectId, app.Id)
	if err != nil {
		return nil, apperror.Wrap(apperror.KindInternal, "Failed to list versions", err)
	}
	views := make([]applicationdto.VersionView, 0, len(versions))
	for _, version := range versions {
		view, err := s.versionView(ctx, projectId, version)
		if err != nil {
			return nil, err
		}
		views = append(views, view)
	}
	return views, nil
}

func (s Service) ListVersionsPage(ctx context.Context, userId string, projectId string, applicationId string, page int, perPage int, search string) (repository.Page[applicationdto.VersionView], error) {
	app, err := s.loadApplicationForUser(ctx, userId, projectId, applicationId)
	if err != nil {
		return repository.Page[applicationdto.VersionView]{}, err
	}
	versions, err := s.application.ListVersionsPage(ctx, projectId, app.Id, page, perPage, search)
	if err != nil {
		return repository.Page[applicationdto.VersionView]{}, apperror.Wrap(apperror.KindInternal, "Failed to list versions", err)
	}
	views := make([]applicationdto.VersionView, 0, len(versions.Items))
	for _, version := range versions.Items {
		views = append(views, applicationdto.VersionView{Version: version})
	}
	return repository.Page[applicationdto.VersionView]{Items: views, Total: versions.Total, Page: versions.Page, PerPage: versions.PerPage}, nil
}

func (s Service) VersionForUser(ctx context.Context, userId string, projectId string, versionId string) (applicationdto.VersionView, error) {
	version, err := s.loadVersionForUser(ctx, userId, projectId, versionId)
	if err != nil {
		return applicationdto.VersionView{}, err
	}
	return s.versionView(ctx, projectId, version)
}

func (s Service) CreateVersion(ctx context.Context, userId string, projectId string, input applicationdto.VersionCreateInput) (applicationdto.VersionView, error) {
	app, err := s.loadApplicationForUser(ctx, userId, projectId, input.ApplicationId)
	if err != nil {
		return applicationdto.VersionView{}, err
	}
	label := input.Label
	if strings.TrimSpace(label) == "" || len(label) > 128 {
		return applicationdto.VersionView{}, apperror.New(apperror.KindValidation, "Invalid version label")
	}
	components, err := s.versionComponentsFromInputs(ctx, userId, projectId, input.Components)
	if err != nil {
		return applicationdto.VersionView{}, err
	}
	if err := validateVersionComponents(components); err != nil {
		return applicationdto.VersionView{}, apperror.New(apperror.KindValidation, err.Error())
	}
	version := model.Version{
		Id:            idutil.NewId(),
		ApplicationId: app.Id,
		Label:         label,
		Status:        status.VersionStatusUnpublished,
		Note:          optionalText(input.Note),
	}
	for i := range components {
		components[i].Id = idutil.NewId()
		components[i].VersionId = version.Id
	}
	if err := s.application.CreateVersionWithVersionComponents(ctx, projectId, version, components); err != nil {
		return applicationdto.VersionView{}, versionWriteError("Failed to create version", label, err)
	}
	return s.versionViewById(ctx, projectId, version.Id)
}

// CreateVersionFromDefinition creates an unpublished Version from its parsed
// component specification. The caller may choose an existing parent Version
// from the same Application to establish Version lineage.
func (s Service) CreateVersionFromDefinition(ctx context.Context, userId string, projectId string, applicationId string, input applicationdto.VersionDefinitionInput) (applicationdto.VersionView, error) {
	app, err := s.loadApplicationForUser(ctx, userId, projectId, applicationId)
	if err != nil {
		return applicationdto.VersionView{}, err
	}
	label := strings.TrimSpace(input.Label)
	if label == "" || len(label) > 128 {
		return applicationdto.VersionView{}, apperror.New(apperror.KindValidation, "Invalid version label")
	}
	var createdFromVersionId *string
	if input.CreatedFromVersionId != nil {
		value := *input.CreatedFromVersionId
		if value != "" {
			createdFromVersionId = &value
		}
	}
	if createdFromVersionId != nil {
		parent, err := s.application.Version(ctx, projectId, *createdFromVersionId)
		if err != nil {
			if errors.Is(err, repository.ErrNotFound) {
				return applicationdto.VersionView{}, apperror.New(apperror.KindNotFound, "Version "+*createdFromVersionId+" not found")
			}
			return applicationdto.VersionView{}, apperror.Wrap(apperror.KindInternal, "Failed to load parent version", err)
		}
		if parent.ApplicationId != app.Id {
			return applicationdto.VersionView{}, apperror.New(apperror.KindValidation, "Parent version does not belong to the application")
		}
	}
	components := cloneVersionDefinitionComponents(input.Components)
	if err := validateVersionDefinitionComponents(components); err != nil {
		return applicationdto.VersionView{}, apperror.New(apperror.KindValidation, err.Error())
	}
	version := model.Version{
		Id:                   idutil.NewId(),
		ApplicationId:        app.Id,
		Label:                label,
		Status:               status.VersionStatusUnpublished,
		CreatedFromVersionId: createdFromVersionId,
		Note:                 optionalText(input.Note),
	}
	for index := range components {
		components[index].Id = idutil.NewId()
		components[index].VersionId = version.Id
	}
	if err := s.application.CreateVersionWithVersionComponents(ctx, projectId, version, components); err != nil {
		return applicationdto.VersionView{}, versionWriteError("Failed to create version", label, err)
	}
	return s.versionViewById(ctx, projectId, version.Id)
}

func planDefinitionVersions(applicationId string, definitions []applicationdto.VersionDefinition) (definitionVersionsPlan, error) {
	if len(definitions) == 0 {
		return definitionVersionsPlan{}, apperror.New(apperror.KindValidation, "Application definition requires at least one Version")
	}
	bySourceId := make(map[string]applicationdto.VersionDefinition, len(definitions))
	returnOrder := make([]string, 0, len(definitions))
	seenLabels := make(map[string]struct{}, len(definitions))
	for _, definition := range definitions {
		sourceId := definition.Version.Id
		if sourceId == "" {
			return definitionVersionsPlan{}, apperror.New(apperror.KindValidation, "Application definition Version id is required")
		}
		if _, exists := bySourceId[sourceId]; exists {
			return definitionVersionsPlan{}, apperror.New(apperror.KindValidation, "Application definition has duplicate Version id")
		}
		bySourceId[sourceId] = definition
		returnOrder = append(returnOrder, sourceId)
	}

	plannedBySourceId := make(map[string]applicationdto.VersionDefinition, len(definitions))
	ordered := make([]applicationdto.VersionDefinition, 0, len(definitions))
	visiting := make(map[string]bool, len(definitions))
	var plan func(string) error
	plan = func(sourceId string) error {
		if _, exists := plannedBySourceId[sourceId]; exists {
			return nil
		}
		if visiting[sourceId] {
			return apperror.New(apperror.KindValidation, "Application definition Version lineage contains a cycle")
		}
		definition, exists := bySourceId[sourceId]
		if !exists {
			return apperror.New(apperror.KindValidation, "Application definition Version lineage references an unknown Version")
		}
		visiting[sourceId] = true
		var parentId *string
		if definition.Version.CreatedFromVersionId != nil {
			parentSourceId := *definition.Version.CreatedFromVersionId
			if parentSourceId == "" {
				return apperror.New(apperror.KindValidation, "Application definition Version parent id is invalid")
			}
			if err := plan(parentSourceId); err != nil {
				return err
			}
			parent := plannedBySourceId[parentSourceId].Version.Id
			parentId = &parent
		}
		components := cloneVersionDefinitionComponents(definition.Components)
		for index := range components {
			components[index].ArtifactId = nil
			components[index].Artifact = nil
		}
		if err := validateVersionDefinitionComponents(components); err != nil {
			return apperror.New(apperror.KindValidation, err.Error())
		}
		label := strings.TrimSpace(definition.Version.Label)
		if label == "" || len(label) > 128 {
			return apperror.New(apperror.KindValidation, "Invalid version label")
		}
		if _, duplicate := seenLabels[label]; duplicate {
			return apperror.New(apperror.KindValidation, "Version label '"+label+"' already exists")
		}
		seenLabels[label] = struct{}{}
		if definition.Version.Status != status.VersionStatusUnpublished && definition.Version.Status != status.VersionStatusPublished {
			return apperror.New(apperror.KindValidation, "Invalid version status")
		}
		version := model.Version{
			Id: idutil.NewId(), ApplicationId: applicationId, Label: label, Status: definition.Version.Status,
			CreatedFromVersionId: parentId, Note: optionalText(definition.Version.Note),
			ComponentSummary: model.VersionComponentSummary(components),
		}
		for index := range components {
			components[index].Id = idutil.NewId()
			components[index].VersionId = version.Id
		}
		planned := applicationdto.VersionDefinition{Version: version, Components: components}
		plannedBySourceId[sourceId] = planned
		ordered = append(ordered, planned)
		visiting[sourceId] = false
		return nil
	}
	for _, sourceId := range returnOrder {
		if err := plan(sourceId); err != nil {
			return definitionVersionsPlan{}, err
		}
	}
	return definitionVersionsPlan{
		ordered:     ordered,
		returnOrder: returnOrder,
		bySourceId:  plannedBySourceId,
	}, nil
}

func (s Service) persistDefinitionVersions(ctx context.Context, projectId string, plan definitionVersionsPlan) ([]applicationdto.VersionDefinition, error) {
	for _, planned := range plan.ordered {
		if err := s.application.CreateVersionWithVersionComponents(ctx, projectId, planned.Version, planned.Components); err != nil {
			return nil, versionWriteError("Failed to create Version definition", planned.Version.Label, err)
		}
	}
	created := make([]applicationdto.VersionDefinition, 0, len(plan.returnOrder))
	for _, sourceId := range plan.returnOrder {
		created = append(created, plan.bySourceId[sourceId])
	}
	return created, nil
}

func (s Service) UpdateVersion(ctx context.Context, userId string, projectId string, versionId string, input applicationdto.VersionUpdateInput) (applicationdto.VersionView, error) {
	version, err := s.loadVersionForUser(ctx, userId, projectId, versionId)
	if err != nil {
		return applicationdto.VersionView{}, err
	}
	if input.Label != nil {
		label := *input.Label
		if strings.TrimSpace(label) == "" || len(label) > 128 {
			return applicationdto.VersionView{}, apperror.New(apperror.KindValidation, "Invalid version label")
		}
		version.Label = label
	}
	if input.Note != nil {
		version.Note = optionalText(input.Note)
	}
	if err := s.application.UpdateVersion(ctx, projectId, version); err != nil {
		return applicationdto.VersionView{}, versionWriteError("Failed to update version", version.Label, err)
	}
	return s.versionViewById(ctx, projectId, version.Id)
}

func (s Service) PublishVersion(ctx context.Context, userId string, projectId string, versionId string) (applicationdto.VersionView, error) {
	version, err := s.loadVersionForUser(ctx, userId, projectId, versionId)
	if err != nil {
		return applicationdto.VersionView{}, err
	}
	if version.Status == status.VersionStatusPublished {
		return s.versionView(ctx, projectId, version)
	}
	components, err := s.application.VersionComponentsByVersion(ctx, projectId, version.Id)
	if err != nil {
		return applicationdto.VersionView{}, apperror.Wrap(apperror.KindInternal, "Failed to list components", err)
	}
	if len(components) == 0 {
		return applicationdto.VersionView{}, apperror.New(apperror.KindValidation, "At least one component is required")
	}
	if err := validateVersionComponents(components); err != nil {
		return applicationdto.VersionView{}, apperror.New(apperror.KindValidation, err.Error())
	}
	version.Status = status.VersionStatusPublished
	if err := s.application.UpdateVersion(ctx, projectId, version); err != nil {
		return applicationdto.VersionView{}, apperror.Wrap(apperror.KindInternal, "Failed to publish version", err)
	}
	return s.versionViewById(ctx, projectId, version.Id)
}

func (s Service) UnpublishVersion(ctx context.Context, userId string, projectId string, versionId string) (applicationdto.VersionView, error) {
	version, err := s.loadVersionForUser(ctx, userId, projectId, versionId)
	if err != nil {
		return applicationdto.VersionView{}, err
	}
	if version.Status == status.VersionStatusUnpublished {
		return s.versionView(ctx, projectId, version)
	}
	version.Status = status.VersionStatusUnpublished
	if err := s.application.UpdateVersion(ctx, projectId, version); err != nil {
		return applicationdto.VersionView{}, apperror.Wrap(apperror.KindInternal, "Failed to unpublish version", err)
	}
	return s.versionViewById(ctx, projectId, version.Id)
}

func (s Service) DeleteVersion(ctx context.Context, userId string, projectId string, versionId string) error {
	version, err := s.loadVersionForUser(ctx, userId, projectId, versionId)
	if err != nil {
		return err
	}
	if s.service == nil {
		return apperror.New(apperror.KindInternal, "application service reader is not configured")
	}
	services, err := s.service.ListServicesByVersion(ctx, projectId, version.Id)
	if err != nil {
		return apperror.Wrap(apperror.KindInternal, "Failed to check version references", err)
	}
	if len(services) > 0 {
		return apperror.New(apperror.KindValidation, "Version is referenced and cannot be deleted")
	}
	if err := s.application.DeleteVersion(ctx, projectId, version.Id); err != nil {
		if errors.Is(err, repository.ErrReferenced) {
			return apperror.New(apperror.KindValidation, "Version is referenced and cannot be deleted")
		}
		return apperror.Wrap(apperror.KindInternal, "Failed to delete version", err)
	}
	return nil
}

func (s Service) ForkVersion(ctx context.Context, userId string, projectId string, versionId string, label string) (applicationdto.VersionView, error) {
	source, err := s.loadVersionForUser(ctx, userId, projectId, versionId)
	if err != nil {
		return applicationdto.VersionView{}, err
	}
	if strings.TrimSpace(label) == "" || len(label) > 128 {
		return applicationdto.VersionView{}, apperror.New(apperror.KindValidation, "Invalid version label")
	}
	version, err := forkVersion(ctx, s.application, projectId, source, label, nil)
	if err != nil {
		return applicationdto.VersionView{}, versionWriteError("Failed to fork version", label, err)
	}
	return s.versionViewById(ctx, projectId, version.Id)
}

func (s Service) versionView(ctx context.Context, projectId string, version model.Version) (applicationdto.VersionView, error) {
	components, err := s.application.VersionComponentsByVersion(ctx, projectId, version.Id)
	if err != nil {
		return applicationdto.VersionView{}, apperror.Wrap(apperror.KindInternal, "Failed to list components", err)
	}
	return applicationdto.VersionView{Version: version, Components: components}, nil
}

func (s Service) versionViewById(ctx context.Context, projectId string, versionId string) (applicationdto.VersionView, error) {
	version, err := s.application.Version(ctx, projectId, versionId)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return applicationdto.VersionView{}, apperror.New(apperror.KindNotFound, "Version "+versionId+" not found")
		}
		return applicationdto.VersionView{}, apperror.Wrap(apperror.KindInternal, "Failed to load version", err)
	}
	return s.versionView(ctx, projectId, version)
}

func (s Service) loadVersionForUser(ctx context.Context, userId string, projectId string, versionId string) (model.Version, error) {
	if projectId == "" {
		return model.Version{}, apperror.New(apperror.KindValidation, "project_id is required")
	}
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return model.Version{}, err
	}
	version, err := s.application.Version(ctx, projectId, versionId)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return model.Version{}, apperror.New(apperror.KindNotFound, "Version "+versionId+" not found")
		}
		return model.Version{}, apperror.Wrap(apperror.KindInternal, "Failed to load version", err)
	}
	return version, nil
}
