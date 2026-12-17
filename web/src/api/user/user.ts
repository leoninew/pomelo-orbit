import type {
  UserCreateReq,
  UserDisableReq,
  UserEnableReq,
  UserPaginatedResp,
  UserResp,
  UserRoleUpdateReq,
  UserUpdateReq,
} from '@/gen/proto/orbit/v1/user/user';
import request from '@/utils/request';

function encodeSegment(value: string): string {
  return encodeURIComponent(value);
}

export const userApi = {
  list(
    params: { page: number; per_page: number; search?: string },
    signal?: AbortSignal
  ): Promise<UserPaginatedResp> {
    return request.get('/api/user', signal ? { params, signal } : { params });
  },

  get(id: string, signal?: AbortSignal): Promise<UserResp> {
    return request.get(`/api/user/${encodeSegment(id)}`, signal ? { signal } : undefined);
  },

  create(data: UserCreateReq, signal?: AbortSignal): Promise<UserResp> {
    return request.post('/api/user', data, signal ? { signal } : undefined);
  },

  update(id: string, data: UserUpdateReq, signal?: AbortSignal): Promise<UserResp> {
    return request.put(`/api/user/${encodeSegment(id)}`, data, signal ? { signal } : undefined);
  },

  updateRoles(id: string, data: UserRoleUpdateReq, signal?: AbortSignal): Promise<UserResp> {
    return request.put(
      `/api/user/${encodeSegment(id)}/role`,
      data,
      signal ? { signal } : undefined
    );
  },

  disable(id: string, data: UserDisableReq, signal?: AbortSignal): Promise<void> {
    return request.post(
      `/api/user/${encodeSegment(id)}/disable`,
      data,
      signal ? { signal } : undefined
    );
  },

  enable(id: string, data: UserEnableReq, signal?: AbortSignal): Promise<void> {
    return request.post(
      `/api/user/${encodeSegment(id)}/enable`,
      data,
      signal ? { signal } : undefined
    );
  },

  delete(id: string, signal?: AbortSignal): Promise<void> {
    return request.delete(`/api/user/${encodeSegment(id)}`, signal ? { signal } : undefined);
  },
};
