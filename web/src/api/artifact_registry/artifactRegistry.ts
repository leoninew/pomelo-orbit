import type {
  ArtifactRegistryCreateReq,
  ArtifactRegistryPaginatedResp,
  ArtifactRegistryResp,
  ArtifactRegistryUpdateReq,
} from '@/gen/proto/orbit/v1/artifact_registry/artifact_registry';
import request from '@/utils/request';

const endpoint = '/api/ci/artifact-registry';

export const artifactRegistryApi = {
  list(
    projectId: string,
    params: { page: number; per_page: number; search: string }
  ): Promise<ArtifactRegistryPaginatedResp> {
    return request.get(endpoint, { params: { project_id: projectId, ...params } });
  },

  get(projectId: string, id: string): Promise<ArtifactRegistryResp> {
    return request.get(`${endpoint}/${id}`, { params: { project_id: projectId } });
  },

  create(projectId: string, data: ArtifactRegistryCreateReq): Promise<ArtifactRegistryResp> {
    return request.post(endpoint, data, { params: { project_id: projectId } });
  },

  update(
    projectId: string,
    id: string,
    data: ArtifactRegistryUpdateReq
  ): Promise<ArtifactRegistryResp> {
    return request.put(`${endpoint}/${id}`, data, { params: { project_id: projectId } });
  },

  delete(projectId: string, id: string): Promise<void> {
    return request.delete(`${endpoint}/${id}`, { params: { project_id: projectId } });
  },
};
