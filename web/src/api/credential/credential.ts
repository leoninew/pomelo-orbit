import type {
  CredentialCreateReq,
  CredentialDetailResp,
  CredentialExportResp,
  CredentialImportReq,
  CredentialPaginatedResp,
  CredentialResp,
  CredentialUpdateReq,
} from '@/gen/proto/orbit/v1/credential/credential';
import request from '@/utils/request';

function requestConfig(params: Record<string, unknown>, signal?: AbortSignal) {
  return signal ? { params, signal } : { params };
}

export const credentialApi = {
  list(
    projectId: string,
    params?: {
      page?: number;
      per_page?: number;
      search?: string;
      type?: 'git' | 'registry';
    },
    signal?: AbortSignal
  ): Promise<CredentialPaginatedResp> {
    return request.get(
      '/api/repository-credential',
      requestConfig({ project_id: projectId, ...params }, signal)
    );
  },

  get(projectId: string, id: string, signal?: AbortSignal): Promise<CredentialDetailResp> {
    return request.get(
      `/api/repository-credential/${encodeURIComponent(id)}`,
      requestConfig({ project_id: projectId }, signal)
    );
  },

  create(
    projectId: string,
    data: CredentialCreateReq,
    signal?: AbortSignal
  ): Promise<CredentialResp> {
    return request.post(
      '/api/repository-credential',
      data,
      requestConfig({ project_id: projectId }, signal)
    );
  },

  update(
    projectId: string,
    id: string,
    data: CredentialUpdateReq,
    signal?: AbortSignal
  ): Promise<CredentialResp> {
    return request.put(
      `/api/repository-credential/${encodeURIComponent(id)}`,
      data,
      requestConfig({ project_id: projectId }, signal)
    );
  },

  delete(projectId: string, id: string, signal?: AbortSignal): Promise<void> {
    return request.delete(
      `/api/repository-credential/${encodeURIComponent(id)}`,
      requestConfig({ project_id: projectId }, signal)
    );
  },

  exportCredential(
    projectId: string,
    id: string,
    signal?: AbortSignal
  ): Promise<CredentialExportResp> {
    return request.get(
      `/api/repository-credential/${encodeURIComponent(id)}/export`,
      requestConfig({ project_id: projectId }, signal)
    );
  },

  importCredential(
    projectId: string,
    data: CredentialImportReq,
    signal?: AbortSignal
  ): Promise<CredentialResp> {
    return request.post(
      '/api/repository-credential/import',
      data,
      requestConfig({ project_id: projectId }, signal)
    );
  },
};
