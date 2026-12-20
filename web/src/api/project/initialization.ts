import type {
  ProjectInitializationEnvironmentReq,
  ProjectInitializationGatewayReq,
  ProjectInitializationSSHCommandResp,
  ProjectInitializationStatusResp,
} from '@/gen/proto/orbit/v1/project_initialization/project_initialization';
import request, { remoteRequestConfig } from '@/utils/request';

export const projectInitializationApi = {
  getStatus(projectId: string, signal?: AbortSignal): Promise<ProjectInitializationStatusResp> {
    return request.get('/api/project-initialization', {
      params: { project_id: projectId },
      ...(signal ? { signal } : {}),
    });
  },

  saveEnvironment(
    projectId: string,
    data: ProjectInitializationEnvironmentReq,
    signal?: AbortSignal
  ): Promise<ProjectInitializationStatusResp> {
    return request.post('/api/project-initialization/environment', data, {
      params: { project_id: projectId },
      ...(signal ? { signal } : {}),
    });
  },

  prepareSSHEnvironment(
    projectId: string,
    data: ProjectInitializationEnvironmentReq,
    signal?: AbortSignal
  ): Promise<ProjectInitializationSSHCommandResp> {
    return request.post('/api/project-initialization/environment/ssh-command', data, {
      params: { project_id: projectId },
      ...(signal ? { signal } : {}),
    });
  },

  probeEnvironment(
    projectId: string,
    signal?: AbortSignal
  ): Promise<ProjectInitializationStatusResp> {
    return request.post(
      '/api/project-initialization/probe',
      undefined,
      remoteRequestConfig({
        params: { project_id: projectId },
        ...(signal ? { signal } : {}),
      })
    );
  },

  createGateway(
    projectId: string,
    data: ProjectInitializationGatewayReq,
    signal?: AbortSignal
  ): Promise<ProjectInitializationStatusResp> {
    return request.post('/api/project-initialization/gateway', data, {
      params: { project_id: projectId },
      ...(signal ? { signal } : {}),
    });
  },
};
