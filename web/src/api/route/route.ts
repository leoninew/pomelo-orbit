import type {
  RouteCreateReq,
  RouteDisableResp,
  RouteEnableResp,
  RoutePaginatedResp,
  RouteResp,
  RouteStatusCheckResp,
  RouteSyncConfirmReq,
  RouteSyncConfirmResp,
  RouteSyncPreviewReq,
  RouteSyncPreviewResp,
  RouteUpdateReq,
} from '@/gen/proto/orbit/v1/route/route';
import request, { remoteRequestConfig } from '@/utils/request';

export const routeApi = {
  list(
    projectId: string,
    params?: {
      page?: number;
      per_page?: number;
      search?: string;
      status?: string;
    },
    signal?: AbortSignal
  ): Promise<RoutePaginatedResp> {
    return request.get('/api/route', {
      params: { project_id: projectId, ...params },
      ...(signal ? { signal } : {}),
    });
  },

  get(projectId: string, id: string, signal?: AbortSignal): Promise<RouteResp> {
    return request.get(`/api/route/${encodeURIComponent(id)}`, {
      params: { project_id: projectId },
      ...(signal ? { signal } : {}),
    });
  },

  create(projectId: string, data: RouteCreateReq, signal?: AbortSignal): Promise<RouteResp> {
    return request.post('/api/route', data, {
      params: { project_id: projectId },
      ...(signal ? { signal } : {}),
    });
  },

  update(
    projectId: string,
    id: string,
    data: RouteUpdateReq,
    signal?: AbortSignal
  ): Promise<RouteResp> {
    return request.put(`/api/route/${encodeURIComponent(id)}`, data, {
      params: { project_id: projectId },
      ...(signal ? { signal } : {}),
    });
  },

  delete(projectId: string, id: string, signal?: AbortSignal): Promise<void> {
    return request.delete(`/api/route/${encodeURIComponent(id)}`, {
      params: { project_id: projectId },
      ...(signal ? { signal } : {}),
    });
  },

  enable(projectId: string, id: string, signal?: AbortSignal): Promise<RouteEnableResp> {
    return request.post(
      `/api/route/${encodeURIComponent(id)}/enable`,
      {},
      {
        params: { project_id: projectId },
        ...(signal ? { signal } : {}),
      }
    );
  },

  disable(projectId: string, id: string, signal?: AbortSignal): Promise<RouteDisableResp> {
    return request.post(
      `/api/route/${encodeURIComponent(id)}/disable`,
      {},
      {
        params: { project_id: projectId },
        ...(signal ? { signal } : {}),
      }
    );
  },

  checkStatus(projectId: string, signal?: AbortSignal): Promise<RouteStatusCheckResp> {
    return request.get(
      '/api/route/status-check',
      remoteRequestConfig({
        params: { project_id: projectId },
        ...(signal ? { signal } : {}),
      })
    );
  },

  previewSync(
    projectId: string,
    data: RouteSyncPreviewReq,
    signal?: AbortSignal
  ): Promise<RouteSyncPreviewResp> {
    return request.post('/api/route/sync/preview', data, {
      params: { project_id: projectId },
      timeout: 0,
      ...(signal ? { signal } : {}),
    });
  },

  confirmSync(
    projectId: string,
    data: RouteSyncConfirmReq,
    signal?: AbortSignal
  ): Promise<RouteSyncConfirmResp> {
    return request.post('/api/route/sync/confirm', data, {
      params: { project_id: projectId },
      timeout: 0,
      ...(signal ? { signal } : {}),
    });
  },
};
