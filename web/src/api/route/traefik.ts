import type { TraefikConfigResp, TraefikRouteListResp } from '@/gen/proto/orbit/v1/route/traefik';
import request, { remoteRequestConfig } from '@/utils/request';

export const traefikRouteApi = {
  list(projectId: string, signal?: AbortSignal): Promise<TraefikRouteListResp> {
    return request.get(
      '/api/route/traefik',
      remoteRequestConfig({
        params: { project_id: projectId },
        ...(signal ? { signal } : {}),
      })
    );
  },
  getConfig(projectId: string, signal?: AbortSignal): Promise<TraefikConfigResp> {
    return request.get(
      '/api/route/traefik/config',
      remoteRequestConfig({
        params: { project_id: projectId },
        ...(signal ? { signal } : {}),
      })
    );
  },
};
