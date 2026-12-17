package orbit

import (
	"context"

	applicationdto "github.com/leoninew/pomelo-orbit/internal/application/application/dto"
	deploymentdto "github.com/leoninew/pomelo-orbit/internal/application/deployment/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
)

func (c *core) registerApplicationTools(reg toolRegistry) {
	addWriteTool(reg, "orbit_update_application", "Change the selected Application's name or code.", func(ctx context.Context, input struct {
		ApplicationId string  `json:"application_id"`
		Name          *string `json:"name,omitempty"`
		Code          *string `json:"code,omitempty"`
	}) (map[string]any, error) {
		projectId, err := c.currentProjectId(ctx)
		if err != nil {
			return nil, err
		}
		if input.Name == nil && input.Code == nil {
			return nil, apperror.New(apperror.KindValidation, "at least one Application field must be supplied")
		}
		app, err := c.deps.Application.UpdateApplication(ctx, c.actorUserId(), projectId, input.ApplicationId, applicationdto.ApplicationUpdateInput{Name: input.Name, Code: input.Code})
		if err != nil {
			return nil, err
		}
		return writeResult("update_application", map[string]string{"application_id": app.Id}, map[string]any{"application": applicationOutput(app)}), nil
	})
	addReadTool(reg, "orbit_preview_version", "Render the Version's Compose configuration.", func(ctx context.Context, input struct {
		VersionId          string `json:"version_id"`
		JoinTraefikNetwork *bool  `json:"join_traefik_network,omitempty"`
	}) (map[string]any, error) {
		projectId, err := c.currentProjectId(ctx)
		if err != nil {
			return nil, err
		}
		preview, err := c.deps.Deployment.PreviewVersion(ctx, c.actorUserId(), projectId, input.VersionId, deploymentdto.PreviewComposeInput{JoinTraefikNetwork: input.JoinTraefikNetwork})
		if err != nil {
			return nil, err
		}
		return map[string]any{"version_id": input.VersionId, "preview": preview}, nil
	})
	addWriteTool(reg, "orbit_fork_version", "Copy a Version and its Components to a new draft.", func(ctx context.Context, input struct {
		VersionId string `json:"version_id"`
		Label     string `json:"label"`
	}) (map[string]any, error) {
		projectId, err := c.currentProjectId(ctx)
		if err != nil {
			return nil, err
		}
		version, err := c.deps.Application.ForkVersion(ctx, c.actorUserId(), projectId, input.VersionId, input.Label)
		if err != nil {
			return nil, err
		}
		return writeResult("fork_version", map[string]string{"source_version_id": input.VersionId, "version_id": version.Version.Id}, map[string]any{"version": versionOutput(version)}), nil
	})
	addWriteTool(reg, "orbit_unpublish_version", "Return a published Version to draft status.", func(ctx context.Context, input struct {
		VersionId string `json:"version_id"`
	}) (map[string]any, error) {
		projectId, err := c.currentProjectId(ctx)
		if err != nil {
			return nil, err
		}
		version, err := c.deps.Application.UnpublishVersion(ctx, c.actorUserId(), projectId, input.VersionId)
		if err != nil {
			return nil, err
		}
		return writeResult("unpublish_version", map[string]string{"version_id": input.VersionId}, map[string]any{"version": versionOutput(version)}), nil
	})
	addReadTool(reg, "orbit_list_applications", "List paginated Orbit Applications in the selected Project, optionally filtered by application kind and search.", func(ctx context.Context, input struct {
		Kind    string `json:"kind,omitempty"`
		Search  string `json:"search,omitempty"`
		Page    int    `json:"page,omitempty"`
		PerPage int    `json:"per_page,omitempty"`
	}) (map[string]any, error) {
		projectId, err := c.currentProjectId(ctx)
		if err != nil {
			return nil, err
		}
		kind := input.Kind
		if kind == "" {
			kind = "standard"
		}
		page, perPage := input.Page, input.PerPage
		if page == 0 {
			page = 1
		}
		if perPage == 0 {
			perPage = 100
		}
		apps, err := c.deps.Application.ListApplications(ctx, c.actorUserId(), projectId, page, perPage, input.Search, kind)
		if err != nil {
			return nil, err
		}
		items := make([]map[string]any, 0, len(apps.Items))
		for _, app := range apps.Items {
			items = append(items, applicationOutput(app))
		}
		return map[string]any{"kind": kind, "applications": items, "page": apps.Page, "per_page": apps.PerPage, "total": apps.Total}, nil
	})

	addWriteTool(reg, "orbit_create_application", "Create a standard Application in the selected Project and return its initial unpublished Version.", func(ctx context.Context, input struct {
		Name string `json:"name"`
		Code string `json:"code"`
		Kind string `json:"kind,omitempty"`
	}) (map[string]any, error) {
		projectId, err := c.currentProjectId(ctx)
		if err != nil {
			return nil, err
		}
		kind := input.Kind
		if kind == "" {
			kind = "standard"
		}
		if kind != "standard" {
			return nil, apperror.New(apperror.KindValidation, "MCP creation only supports kind=standard")
		}
		app, err := c.deps.Application.CreateApplication(ctx, c.actorUserId(), applicationdto.ApplicationCreateInput{ProjectId: projectId, Name: input.Name, Code: input.Code, Kind: kind})
		if err != nil {
			return nil, err
		}
		versions, err := c.deps.Application.ListVersions(ctx, c.actorUserId(), projectId, app.Id)
		if err != nil {
			return nil, err
		}
		var initial map[string]any
		var initialVersionId string
		for _, version := range versions {
			if version.Version.Status == "unpublished" {
				initial = versionOutput(version)
				initialVersionId = version.Version.Id
				break
			}
		}
		ids := map[string]string{"application_id": app.Id}
		if initialVersionId != "" {
			ids["initial_version_id"] = initialVersionId
		}
		data := map[string]any{"application": applicationOutput(app), "initial_version": initial}
		return writeResult("create_application", ids, data), nil
	})

	addReadTool(reg, "orbit_get_application", "Read one Application in the selected Project.", func(ctx context.Context, input struct {
		ApplicationId string `json:"application_id"`
	}) (map[string]any, error) {
		projectId, err := c.currentProjectId(ctx)
		if err != nil {
			return nil, err
		}
		app, err := c.deps.Application.ApplicationForUser(ctx, c.actorUserId(), projectId, input.ApplicationId)
		if err != nil {
			return nil, err
		}
		return map[string]any{"application": applicationOutput(app)}, nil
	})

	addWriteTool(reg, "orbit_delete_application", "Delete an Orbit Application after its Services have been removed.", func(ctx context.Context, input struct {
		ApplicationId string `json:"application_id"`
	}) (map[string]any, error) {
		projectId, err := c.currentProjectId(ctx)
		if err != nil {
			return nil, err
		}
		if err := c.deps.Application.RemoveApplication(ctx, c.actorUserId(), projectId, input.ApplicationId); err != nil {
			return nil, err
		}
		return writeResult("delete_application", map[string]string{"application_id": input.ApplicationId}, nil), nil
	})

	addReadTool(reg, "orbit_list_versions", "List Versions for an Orbit Application.", func(ctx context.Context, input struct {
		ApplicationId string `json:"application_id"`
	}) (map[string]any, error) {
		projectId, err := c.currentProjectId(ctx)
		if err != nil {
			return nil, err
		}
		versions, err := c.deps.Application.ListVersions(ctx, c.actorUserId(), projectId, input.ApplicationId)
		if err != nil {
			return nil, err
		}
		items := make([]map[string]any, 0, len(versions))
		for _, version := range versions {
			items = append(items, versionOutput(version))
		}
		return map[string]any{"application_id": input.ApplicationId, "versions": items}, nil
	})

	addReadTool(reg, "orbit_get_version", "Read a Version with its Components.", func(ctx context.Context, input struct {
		VersionId string `json:"version_id"`
	}) (map[string]any, error) {
		projectId, err := c.currentProjectId(ctx)
		if err != nil {
			return nil, err
		}
		version, err := c.deps.Application.VersionForUser(ctx, c.actorUserId(), projectId, input.VersionId)
		if err != nil {
			return nil, err
		}
		return map[string]any{"version": versionOutput(version)}, nil
	})

	addWriteTool(reg, "orbit_create_version", "Create a Version using a complete Component collection. Each component must include valid pull_policy and restart_policy values.", func(ctx context.Context, input struct {
		ApplicationId string                   `json:"application_id"`
		Label         string                   `json:"label"`
		Components    []versionComponentFields `json:"components"`
		Note          *string                  `json:"note,omitempty"`
	}) (map[string]any, error) {
		projectId, err := c.currentProjectId(ctx)
		if err != nil {
			return nil, err
		}
		components := make([]applicationdto.VersionComponentInput, 0, len(input.Components))
		for _, item := range input.Components {
			components = append(components, componentInput(item))
		}
		version, err := c.deps.Application.CreateVersion(ctx, c.actorUserId(), projectId, applicationdto.VersionCreateInput{ApplicationId: input.ApplicationId, Label: input.Label, Note: input.Note, Components: components})
		if err != nil {
			return nil, err
		}
		return writeResult("create_version", map[string]string{"application_id": input.ApplicationId, "version_id": version.Version.Id}, map[string]any{"version": versionOutput(version)}), nil
	})

	addWriteTool(reg, "orbit_update_version", "Update Version metadata; Components have dedicated tools.", func(ctx context.Context, input struct {
		VersionId string  `json:"version_id"`
		Label     *string `json:"label,omitempty"`
		Note      *string `json:"note,omitempty"`
	}) (map[string]any, error) {
		projectId, err := c.currentProjectId(ctx)
		if err != nil {
			return nil, err
		}
		if input.Label == nil && input.Note == nil {
			return nil, apperror.New(apperror.KindValidation, "at least one Version field must be supplied")
		}
		version, err := c.deps.Application.UpdateVersion(ctx, c.actorUserId(), projectId, input.VersionId, applicationdto.VersionUpdateInput{Label: input.Label, Note: input.Note})
		if err != nil {
			return nil, err
		}
		return writeResult("update_version", map[string]string{"version_id": input.VersionId}, map[string]any{"version": versionOutput(version)}), nil
	})

	addWriteTool(reg, "orbit_publish_version", "Publish a Version through Orbit. Published Components are read-only; Version metadata remains editable and unreferenced Versions can be deleted.", func(ctx context.Context, input struct {
		VersionId string `json:"version_id"`
	}) (map[string]any, error) {
		projectId, err := c.currentProjectId(ctx)
		if err != nil {
			return nil, err
		}
		version, err := c.deps.Application.PublishVersion(ctx, c.actorUserId(), projectId, input.VersionId)
		if err != nil {
			return nil, err
		}
		return writeResult("publish_version", map[string]string{"version_id": input.VersionId}, map[string]any{"version": versionOutput(version)}), nil
	})

	addWriteTool(reg, "orbit_delete_version", "Delete an unreferenced Version through Orbit regardless of its published marker.", func(ctx context.Context, input struct {
		VersionId string `json:"version_id"`
	}) (map[string]any, error) {
		projectId, err := c.currentProjectId(ctx)
		if err != nil {
			return nil, err
		}
		if err := c.deps.Application.DeleteVersion(ctx, c.actorUserId(), projectId, input.VersionId); err != nil {
			return nil, err
		}
		return writeResult("delete_version", map[string]string{"version_id": input.VersionId}, nil), nil
	})
}
