import type {
  ArtifactRegistryCreateReq,
  ArtifactRegistryPaginatedResp,
  ArtifactRegistryResp,
  ArtifactRegistryUpdateReq,
} from '@/gen/proto/orbit/v1/artifact_registry/artifact_registry';
import type { ArtifactPaginatedResp } from '@/gen/proto/orbit/v1/pipeline_run/artifact';
import request from '@/utils/request';

const endpoint = '/api/artifact-registry';

export interface ArtifactRegistryArtifactListParams {
  page?: number;
  per_page?: number;
  repository_id?: string;
  pipeline_id?: string;
  image_name?: string;
  search?: string;
}

function encodeSegment(value: string): string {
  return encodeURIComponent(value);
}

export const artifactRegistryApi = {
  list(
    projectId: string,
    params: { page: number; per_page: number; search?: string },
    signal?: AbortSignal
  ): Promise<ArtifactRegistryPaginatedResp> {
    const queryParams = { project_id: projectId, ...params };
    return request.get(
      endpoint,
      signal ? { params: queryParams, signal } : { params: queryParams }
    );
  },

  get(projectId: string, id: string, signal?: AbortSignal): Promise<ArtifactRegistryResp> {
    const queryParams = { project_id: projectId };
    return request.get(
      `${endpoint}/${encodeSegment(id)}`,
      signal ? { params: queryParams, signal } : { params: queryParams }
    );
  },

  listArtifacts(
    projectId: string,
    registryId: string,
    params?: ArtifactRegistryArtifactListParams,
    signal?: AbortSignal
  ): Promise<ArtifactPaginatedResp> {
    const queryParams = { project_id: projectId, ...params };
    return request.get(
      `${endpoint}/${encodeSegment(registryId)}/artifact`,
      signal ? { params: queryParams, signal } : { params: queryParams }
    );
  },

  create(
    projectId: string,
    data: ArtifactRegistryCreateReq,
    signal?: AbortSignal
  ): Promise<ArtifactRegistryResp> {
    const queryParams = { project_id: projectId };
    return request.post(
      endpoint,
      data,
      signal ? { params: queryParams, signal } : { params: queryParams }
    );
  },

  update(
    projectId: string,
    id: string,
    data: ArtifactRegistryUpdateReq,
    signal?: AbortSignal
  ): Promise<ArtifactRegistryResp> {
    const queryParams = { project_id: projectId };
    return request.put(
      `${endpoint}/${encodeSegment(id)}`,
      data,
      signal ? { params: queryParams, signal } : { params: queryParams }
    );
  },

  delete(projectId: string, id: string, signal?: AbortSignal): Promise<void> {
    const queryParams = { project_id: projectId };
    return request.delete(
      `${endpoint}/${encodeSegment(id)}`,
      signal ? { params: queryParams, signal } : { params: queryParams }
    );
  },
};
