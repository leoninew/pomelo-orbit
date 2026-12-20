import type {
  RepositoryCreateReq,
  RepositoryPaginatedResp,
  RepositoryResp,
  RepositoryUpdateReq,
} from '@/gen/proto/orbit/v1/repository/repository';
import request from '@/utils/request';

function encodeSegment(value: string): string {
  return encodeURIComponent(value);
}

export const repositoryApi = {
  list(
    projectId: string,
    params?: {
      page?: number;
      per_page?: number;
      search?: string;
    },
    signal?: AbortSignal
  ): Promise<RepositoryPaginatedResp> {
    return request.get('/api/repository', {
      params: { project_id: projectId, ...params },
      ...(signal ? { signal } : {}),
    });
  },

  get(projectId: string, id: string, signal?: AbortSignal): Promise<RepositoryResp> {
    return request.get(`/api/repository/${encodeSegment(id)}`, {
      params: { project_id: projectId },
      ...(signal ? { signal } : {}),
    });
  },

  create(projectId: string, data: RepositoryCreateReq): Promise<RepositoryResp> {
    return request.post('/api/repository', data, { params: { project_id: projectId } });
  },

  update(projectId: string, id: string, data: RepositoryUpdateReq): Promise<RepositoryResp> {
    return request.put(`/api/repository/${encodeSegment(id)}`, data, {
      params: { project_id: projectId },
    });
  },

  delete(projectId: string, id: string): Promise<void> {
    return request.delete(`/api/repository/${encodeSegment(id)}`, {
      params: { project_id: projectId },
    });
  },
};
