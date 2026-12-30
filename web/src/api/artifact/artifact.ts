import type {
  ArtifactPaginatedResp,
  ArtifactResp,
} from '@/gen/proto/orbit/v1/pipeline_run/artifact';
import request from '@/utils/request';

const endpoint = '/api/artifact';

export type ArtifactStorageType = 'registry' | 'local';
export type ArtifactScope = 'project' | 'shared';

export interface ArtifactListParams {
  page?: number;
  per_page?: number;
  scope?: ArtifactScope;
  storage_type?: ArtifactStorageType;
  artifact_registry_id?: string;
  repository_id?: string;
  pipeline_id?: string;
  image_name?: string;
  search?: string;
}

export const artifactApi = {
  list(
    projectId: string,
    params?: ArtifactListParams,
    signal?: AbortSignal
  ): Promise<ArtifactPaginatedResp> {
    return request.get(endpoint, {
      params: { project_id: projectId, ...params },
      ...(signal ? { signal } : {}),
    });
  },

  get(
    projectId: string,
    id: string,
    signal?: AbortSignal,
    scope?: ArtifactScope
  ): Promise<ArtifactResp> {
    return request.get(`${endpoint}/${encodeURIComponent(id)}`, {
      params: { project_id: projectId, ...(scope ? { scope } : {}) },
      ...(signal ? { signal } : {}),
    });
  },
};
