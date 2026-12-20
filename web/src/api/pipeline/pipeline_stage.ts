import type {
  PipelineStageCreateReq,
  PipelineStagePaginatedResp,
  PipelineStageResp,
  PipelineStageUpdateReq,
} from '@/gen/proto/orbit/v1/pipeline/pipeline_stage';
import request from '@/utils/request';

export const pipelineStageApi = {
  list(
    projectId: string,
    params?: {
      page?: number;
      per_page?: number;
      search?: string;
    },
    signal?: AbortSignal
  ): Promise<PipelineStagePaginatedResp> {
    return request.get('/api/pipeline-stage', {
      params: { project_id: projectId, ...params },
      ...(signal ? { signal } : {}),
    });
  },
  get(projectId: string, id: string, signal?: AbortSignal): Promise<PipelineStageResp> {
    return request.get(`/api/pipeline-stage/${encodeURIComponent(id)}`, {
      params: { project_id: projectId },
      ...(signal ? { signal } : {}),
    });
  },
  create(
    projectId: string,
    data: PipelineStageCreateReq,
    signal?: AbortSignal
  ): Promise<PipelineStageResp> {
    return request.post('/api/pipeline-stage', data, {
      params: { project_id: projectId },
      ...(signal ? { signal } : {}),
    });
  },
  update(
    projectId: string,
    id: string,
    data: PipelineStageUpdateReq,
    signal?: AbortSignal
  ): Promise<PipelineStageResp> {
    return request.put(`/api/pipeline-stage/${encodeURIComponent(id)}`, data, {
      params: { project_id: projectId },
      ...(signal ? { signal } : {}),
    });
  },
  delete(projectId: string, id: string, signal?: AbortSignal): Promise<void> {
    return request.delete(`/api/pipeline-stage/${encodeURIComponent(id)}`, {
      params: { project_id: projectId },
      ...(signal ? { signal } : {}),
    });
  },
};
