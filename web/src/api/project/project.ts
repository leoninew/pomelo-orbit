import type {
  ProjectCreateReq,
  ProjectDeprecateReq,
  ProjectListResp,
  ProjectMemberListResp,
  ProjectMemberReq,
  ProjectResp,
  ProjectRestoreReq,
  ProjectSaveReq,
} from '@/gen/proto/orbit/v1/project/project';
import request from '@/utils/request';

const HANDOVER_TIMEOUT = 60_000;

function encodeSegment(value: string): string {
  return encodeURIComponent(value);
}

export const projectApi = {
  list(signal?: AbortSignal): Promise<ProjectListResp> {
    return signal ? request.get('/api/project', { signal }) : request.get('/api/project');
  },

  get(id: string): Promise<ProjectResp> {
    return request.get(`/api/project/${encodeSegment(id)}`);
  },

  create(data: ProjectCreateReq): Promise<ProjectResp> {
    return request.post('/api/project', data);
  },

  update(id: string, data: ProjectSaveReq): Promise<ProjectResp> {
    return request.put(`/api/project/${encodeSegment(id)}`, data);
  },

  deprecate(id: string, data: ProjectDeprecateReq): Promise<void> {
    return request.post(`/api/project/${encodeSegment(id)}/deprecate`, data);
  },

  restore(id: string, data: ProjectRestoreReq): Promise<void> {
    return request.post(`/api/project/${encodeSegment(id)}/restore`, data);
  },

  delete(id: string): Promise<void> {
    return request.delete(`/api/project/${encodeSegment(id)}`);
  },

  exportHandover(id: string): Promise<Blob> {
    return request.get(`/api/project/${encodeSegment(id)}/handover`, {
      responseType: 'blob',
      timeout: HANDOVER_TIMEOUT,
    });
  },

  importHandover(
    file: File,
    input: {
      mode: 'new' | 'replace';
      name?: string;
      code?: string;
      targetProjectId?: string;
      decryptionKey?: string;
      overrideEnvironment: boolean;
    }
  ): Promise<ProjectResp> {
    const formData = new FormData();
    formData.append('file', file);
    formData.append('mode', input.mode);
    if (input.mode === 'new') {
      formData.append('name', input.name ?? '');
      formData.append('code', input.code ?? '');
    }
    if (input.overrideEnvironment && input.decryptionKey) {
      formData.append('decryption_key', input.decryptionKey);
    }
    formData.append('override_environment', String(input.overrideEnvironment));
    const path =
      input.mode === 'replace'
        ? `/api/project/${encodeSegment(input.targetProjectId ?? '')}/handover`
        : '/api/project/handover';
    return request.post(path, formData, {
      headers: { 'Content-Type': 'multipart/form-data' },
      timeout: HANDOVER_TIMEOUT,
    });
  },

  listMembers(id: string): Promise<ProjectMemberListResp> {
    return request.get(`/api/project/${encodeSegment(id)}/member`);
  },

  addMember(id: string, data: ProjectMemberReq): Promise<ProjectMemberListResp> {
    return request.post(`/api/project/${encodeSegment(id)}/member`, data);
  },

  removeMember(id: string, userId: string): Promise<ProjectMemberListResp> {
    return request.delete(`/api/project/${encodeSegment(id)}/member/${encodeSegment(userId)}`);
  },
};
