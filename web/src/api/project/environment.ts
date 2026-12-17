import type {
  EnvironmentAccessCreateReq,
  EnvironmentAccessSSHCommandResp,
  EnvironmentAccessUpdateReq,
  EnvironmentResp,
  EnvironmentTerminalTicketResp,
  ProjectEnvironmentUpdateReq,
} from '@/gen/proto/orbit/v1/environment/environment';
import request, { remoteRequestConfig } from '@/utils/request';

function accessPath(accessId: string, suffix = ''): string {
  return `/api/environment/access/${encodeURIComponent(accessId)}${suffix}`;
}

export const projectEnvironmentApi = {
  get(projectId: string, signal?: AbortSignal): Promise<EnvironmentResp> {
    return request.get('/api/environment', {
      params: { project_id: projectId },
      ...(signal ? { signal } : {}),
    });
  },

  update(projectId: string, data: ProjectEnvironmentUpdateReq): Promise<EnvironmentResp> {
    return request.put('/api/environment', data, { params: { project_id: projectId } });
  },

  createAccess(projectId: string, data: EnvironmentAccessCreateReq): Promise<EnvironmentResp> {
    return request.post('/api/environment/access', data, { params: { project_id: projectId } });
  },

  updateAccess(
    projectId: string,
    accessId: string,
    data: EnvironmentAccessUpdateReq
  ): Promise<EnvironmentResp> {
    return request.put(accessPath(accessId), data, { params: { project_id: projectId } });
  },

  deleteAccess(projectId: string, accessId: string): Promise<EnvironmentResp> {
    return request.delete(accessPath(accessId), { params: { project_id: projectId } });
  },

  activateAccess(projectId: string, accessId: string): Promise<EnvironmentResp> {
    return request.post(accessPath(accessId, '/activate'), undefined, {
      params: { project_id: projectId },
    });
  },

  prepareSSHCommand(projectId: string, accessId: string): Promise<EnvironmentAccessSSHCommandResp> {
    return request.post(accessPath(accessId, '/ssh-command'), undefined, {
      params: { project_id: projectId },
    });
  },

  probeAccess(projectId: string, accessId: string): Promise<EnvironmentResp> {
    return request.post(
      accessPath(accessId, '/probe'),
      undefined,
      remoteRequestConfig({ params: { project_id: projectId } })
    );
  },

  terminalTicket(projectId: string, signal?: AbortSignal): Promise<EnvironmentTerminalTicketResp> {
    return request.post('/api/environment/terminal/ticket', undefined, {
      params: { project_id: projectId },
      ...(signal ? { signal } : {}),
    });
  },
};
