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
    }
  ): Promise<RoutePaginatedResp> {
    return request.get('/api/route', { params: { project_id: projectId, ...params } });
  },

  get(projectId: string, id: string): Promise<RouteResp> {
    return request.get(`/api/route/${id}`, { params: { project_id: projectId } });
  },

  create(projectId: string, data: RouteCreateReq): Promise<RouteResp> {
    return request.post('/api/route', data, { params: { project_id: projectId } });
  },

  update(projectId: string, id: string, data: RouteUpdateReq): Promise<RouteResp> {
    return request.put(`/api/route/${id}`, data, { params: { project_id: projectId } });
  },

  delete(projectId: string, id: string): Promise<void> {
    return request.delete(`/api/route/${id}`, { params: { project_id: projectId } });
  },

  enable(projectId: string, id: string): Promise<RouteEnableResp> {
    return request.post(`/api/route/${id}/enable`, {}, { params: { project_id: projectId } });
  },

  disable(projectId: string, id: string): Promise<RouteDisableResp> {
    return request.post(`/api/route/${id}/disable`, {}, { params: { project_id: projectId } });
  },

  checkStatus(projectId: string): Promise<RouteStatusCheckResp> {
    return request.get(
      '/api/route/status-check',
      remoteRequestConfig({ params: { project_id: projectId } })
    );
  },

  previewSync(projectId: string, data: RouteSyncPreviewReq): Promise<RouteSyncPreviewResp> {
    return request.post('/api/route/sync/preview', data, {
      params: { project_id: projectId },
      timeout: 0,
    });
  },

  confirmSync(projectId: string, data: RouteSyncConfirmReq): Promise<RouteSyncConfirmResp> {
    return request.post('/api/route/sync/confirm', data, {
      params: { project_id: projectId },
      timeout: 0,
    });
  },
};
