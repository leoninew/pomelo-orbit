-- name: ProjectById :one
SELECT id, name, code, is_active, created_at, updated_at
FROM project
WHERE id = ?;

-- name: ProjectByCode :one
SELECT id, name, code, is_active, created_at, updated_at
FROM project
WHERE code = ?;

-- name: ListProjectsByMember :many
SELECT project.id, project.name, project.code, project.is_active, project.created_at, project.updated_at
FROM project
JOIN project_member ON project_member.project_id = project.id
WHERE project_member.user_id = ?
ORDER BY project.id DESC;

-- name: ListActiveProjectsByMember :many
SELECT project.id, project.name, project.code, project.is_active, project.created_at, project.updated_at
FROM project
JOIN project_member ON project_member.project_id = project.id
WHERE project_member.user_id = ? AND project.is_active = TRUE
ORDER BY project.id DESC;

-- name: IsProjectMember :one
SELECT COUNT(*)
FROM project_member
WHERE project_id = ? AND user_id = ?;

-- name: CreateProject :exec
INSERT INTO project (id, name, code, is_active, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?);

-- name: UpdateProject :exec
UPDATE project
SET name = ?, updated_at = ?
WHERE id = ?;

-- name: DeprecateProject :exec
UPDATE project
SET is_active = FALSE, updated_at = ?
WHERE id = ?;

-- name: RestoreProject :exec
UPDATE project
SET is_active = TRUE, updated_at = ?
WHERE id = ?;

-- name: CountProjectApplications :one
SELECT COUNT(*)
FROM application
WHERE project_id = sqlc.arg(project_id);

-- name: CountProjectServices :one
SELECT COUNT(*)
FROM service
WHERE project_id = sqlc.arg(project_id);

-- name: DeleteProjectPipelineStageRuns :exec
DELETE FROM pipeline_stage_run
WHERE EXISTS (
  SELECT 1 FROM pipeline_run
  WHERE pipeline_run.id = pipeline_stage_run.pipeline_run_id
    AND pipeline_run.project_id = sqlc.arg(project_id)
);

-- name: DeleteProjectPipelineRunVersionBindings :exec
DELETE FROM pipeline_run_version_binding
WHERE EXISTS (
  SELECT 1 FROM pipeline_run
  WHERE pipeline_run.id = pipeline_run_version_binding.pipeline_run_id
    AND pipeline_run.project_id = sqlc.arg(project_id)
);

-- name: DeleteProjectPipelineRuns :exec
DELETE FROM pipeline_run
WHERE project_id = sqlc.arg(project_id);

-- name: DeleteProjectPipelineSnapshots :exec
DELETE FROM pipeline_snapshot
WHERE project_id = sqlc.arg(project_id);

-- name: DeleteProjectPipelines :exec
DELETE FROM pipeline
WHERE project_id = sqlc.arg(project_id);

-- name: ClearProjectPipelineRunOutputSourceReferences :exec
UPDATE pipeline_run_output
SET source_output_id = NULL
WHERE project_id = sqlc.arg(project_id);

-- name: DeleteProjectPipelineRunOutputs :exec
DELETE FROM pipeline_run_output
WHERE project_id = sqlc.arg(project_id);

-- name: DeleteProjectRegistryArtifacts :exec
DELETE FROM registry_artifact
WHERE project_id = sqlc.arg(project_id);

-- name: ClearProjectDeploymentRollbackReferences :exec
UPDATE deployment
SET rollback_from_deployment_id = NULL
WHERE project_id = sqlc.arg(project_id);

-- name: DeleteProjectDeployments :exec
DELETE FROM deployment
WHERE project_id = sqlc.arg(project_id);

-- name: DeleteProjectRoutes :exec
DELETE FROM route
WHERE project_id = sqlc.arg(project_id);

-- name: DeleteProjectRepositories :exec
DELETE FROM repository
WHERE project_id = sqlc.arg(project_id);

-- name: DeleteProjectRepositoryCredentials :exec
DELETE FROM repository_credential
WHERE project_id = sqlc.arg(project_id);

-- name: DeleteProjectEnvironmentNodeAccesses :exec
DELETE FROM environment_node_access
WHERE EXISTS (
  SELECT 1 FROM environment
  WHERE environment.id = environment_node_access.environment_id
    AND environment.project_id = sqlc.arg(project_id)
);

-- name: DeleteProjectEnvironmentCredentials :exec
DELETE FROM environment_credential
WHERE EXISTS (
  SELECT 1 FROM environment_access
  JOIN environment ON environment.id = environment_access.environment_id
  WHERE environment_access.id = environment_credential.access_id
    AND environment.project_id = sqlc.arg(project_id)
);

-- name: DeleteProjectEnvironmentAccesses :exec
DELETE FROM environment_access
WHERE EXISTS (
  SELECT 1 FROM environment
  WHERE environment.id = environment_access.environment_id
    AND environment.project_id = sqlc.arg(project_id)
);

-- name: DeleteProjectEnvironments :exec
DELETE FROM environment
WHERE project_id = sqlc.arg(project_id);

-- name: DeleteProject :exec
DELETE FROM project
WHERE id = sqlc.arg(id);

-- name: ProjectMembers :many
SELECT u.id, u.username, u.password_hash, u.status, u.oauth_provider, u.oauth_provider_id,
       u.email, u.auth_source, u.created_at, u.updated_at, u.last_login_at
FROM `user` AS u
JOIN project_member ON project_member.user_id = u.id
WHERE project_member.project_id = ?
ORDER BY u.username;

-- name: AddProjectMember :exec
INSERT INTO project_member (project_id, user_id, created_at)
VALUES (?, ?, ?);

-- name: RemoveProjectMember :exec
DELETE FROM project_member
WHERE project_id = ? AND user_id = ?;

-- name: CountSoleMemberProjectsByUser :one
SELECT COUNT(*)
FROM project_member pm
WHERE pm.user_id = sqlc.arg(user_id)
  AND (
    SELECT COUNT(*)
    FROM project_member pm2
    WHERE pm2.project_id = pm.project_id
  ) <= 1;

-- name: RemoveUserFromAllProjects :exec
DELETE FROM project_member
WHERE user_id = ?;
