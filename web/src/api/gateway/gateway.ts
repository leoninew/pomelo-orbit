import type {
  GatewayPaginatedResp,
  GatewayResp,
  GatewayUpdateReq,
} from '@/gen/proto/orbit/v1/gateway/gateway';
import request from '@/utils/request';

export const gatewayApi = {
  list(
    projectId: string,
    params?: {
      page?: number;
      per_page?: number;
      search?: string;
    },
    signal?: AbortSignal
  ): Promise<GatewayPaginatedResp> {
    return request.get('/api/gateway', {
      params: { project_id: projectId, ...params },
      ...(signal ? { signal } : {}),
    });
  },

  get(projectId: string, id: string, signal?: AbortSignal): Promise<GatewayResp> {
    return request.get(`/api/gateway/${encodeURIComponent(id)}`, {
      params: { project_id: projectId },
      ...(signal ? { signal } : {}),
    });
  },

  update(
    projectId: string,
    id: string,
    data: GatewayUpdateReq,
    signal?: AbortSignal
  ): Promise<GatewayResp> {
    return request.put(`/api/gateway/${encodeURIComponent(id)}`, data, {
      params: { project_id: projectId },
      ...(signal ? { signal } : {}),
    });
  },

  delete(projectId: string, id: string, signal?: AbortSignal): Promise<void> {
    return request.delete(`/api/gateway/${encodeURIComponent(id)}`, {
      params: { project_id: projectId },
      ...(signal ? { signal } : {}),
    });
  },
};
