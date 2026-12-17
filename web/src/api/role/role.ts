import type {
  PermissionListResp,
  RoleCreateReq,
  RolePaginatedResp,
  RoleResp,
  RoleUpdateReq,
} from '@/gen/proto/orbit/v1/role/role';
import request from '@/utils/request';

export const roleApi = {
  list(
    params: { page: number; per_page: number; search?: string },
    signal?: AbortSignal
  ): Promise<RolePaginatedResp> {
    return request.get('/api/role', signal ? { params, signal } : { params });
  },

  get(id: string, signal?: AbortSignal): Promise<RoleResp> {
    const url = `/api/role/${encodeURIComponent(id)}`;
    return signal ? request.get(url, { signal }) : request.get(url);
  },

  listPermissions(signal?: AbortSignal): Promise<PermissionListResp> {
    return signal
      ? request.get('/api/role/permission', { signal })
      : request.get('/api/role/permission');
  },

  create(data: RoleCreateReq, signal?: AbortSignal): Promise<RoleResp> {
    return signal ? request.post('/api/role', data, { signal }) : request.post('/api/role', data);
  },

  update(id: string, data: RoleUpdateReq, signal?: AbortSignal): Promise<RoleResp> {
    const url = `/api/role/${encodeURIComponent(id)}`;
    return signal ? request.put(url, data, { signal }) : request.put(url, data);
  },

  delete(id: string, signal?: AbortSignal): Promise<void> {
    const url = `/api/role/${encodeURIComponent(id)}`;
    return signal ? request.delete(url, { signal }) : request.delete(url);
  },
};
