import type {
  CSRFTokenResp,
  GoogleCallbackReq,
  GoogleCallbackResp,
  LoginHistoryPaginatedResp,
  LoginReq,
  LogoutReq,
  MCPAccessTokenCreateReq,
  MCPAccessTokenListResp,
  MCPAccessTokenResp,
  MCPHTTPConfigResp,
  PasswordChangeReq,
  TokenResp,
  TurnstileConfigResp,
  UserInfoResp,
} from '@/gen/proto/orbit/v1/auth/auth';
import request from '@/utils/request';

export const authApi = {
  getCsrfToken(signal?: AbortSignal): Promise<CSRFTokenResp> {
    return request.get('/api/auth/csrf-token', { signal });
  },

  getTurnstileConfig(signal?: AbortSignal): Promise<TurnstileConfigResp> {
    return request.get('/api/auth/turnstile-config', { signal });
  },

  login(data: LoginReq, signal?: AbortSignal): Promise<TokenResp> {
    return request.post('/api/auth/login', data, { signal });
  },

  logout(data: LogoutReq, signal?: AbortSignal): Promise<void> {
    return request.post('/api/auth/logout', data, { signal });
  },

  getCurrentUser(signal?: AbortSignal): Promise<UserInfoResp> {
    return request.get('/api/auth/me', { signal });
  },

  changePassword(data: PasswordChangeReq, signal?: AbortSignal): Promise<void> {
    return request.put('/api/auth/password', data, { signal });
  },

  listLoginHistory(
    params?: {
      page?: number;
      per_page?: number;
      search?: string;
    },
    signal?: AbortSignal
  ): Promise<LoginHistoryPaginatedResp> {
    return request.get('/api/auth/login-history', { params, signal });
  },

  listMcpAccessTokens(signal?: AbortSignal): Promise<MCPAccessTokenListResp> {
    return request.get('/api/auth/mcp-access-token', { signal });
  },

  getMcpHttpConfig(signal?: AbortSignal): Promise<MCPHTTPConfigResp> {
    return request.get('/api/auth/mcp-http-config', { signal });
  },

  createMcpAccessToken(
    data: MCPAccessTokenCreateReq,
    signal?: AbortSignal
  ): Promise<MCPAccessTokenResp> {
    return request.post('/api/auth/mcp-access-token', data, { signal });
  },

  revokeMcpAccessToken(id: string, signal?: AbortSignal): Promise<void> {
    return request.delete(`/api/auth/mcp-access-token/${encodeURIComponent(id)}`, { signal });
  },

  googleCallback(data: GoogleCallbackReq, signal?: AbortSignal): Promise<GoogleCallbackResp> {
    return request.post('/api/auth/google/callback', data, { withCredentials: true, signal });
  },
};
