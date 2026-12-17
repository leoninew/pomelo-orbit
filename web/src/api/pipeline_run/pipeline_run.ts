import type { PipelineRunOutputsResp } from '@/gen/proto/orbit/v1/pipeline_run/artifact';
import type {
  PipelineRunCancelReq,
  PipelineRunPaginatedResp,
  PipelineRunResp,
  PipelineRunRetryReq,
  PipelineRunTriggerReq,
} from '@/gen/proto/orbit/v1/pipeline_run/pipeline_run';
import request, { type AxiosRequestConfig } from '@/utils/request';

// PipelineRun API
export const pipelineRunApi = {
  list(
    projectId: string,
    params?: {
      page?: number;
      per_page?: number;
      repository_id?: string;
      pipeline_id?: string;
      search?: string;
      date_from?: string;
      date_to?: string;
    },
    config?: AxiosRequestConfig
  ): Promise<PipelineRunPaginatedResp> {
    return request.get('/api/pipeline-run', {
      ...config,
      params: { project_id: projectId, ...params, ...config?.params },
    });
  },

  get(projectId: string, id: string, config?: AxiosRequestConfig): Promise<PipelineRunResp> {
    return request.get(`/api/pipeline-run/${id}`, {
      ...config,
      params: { project_id: projectId, ...config?.params },
    });
  },

  delete(projectId: string, id: string): Promise<void> {
    return request.delete(`/api/pipeline-run/${id}`, { params: { project_id: projectId } });
  },

  trigger(projectId: string, id: string, data: PipelineRunTriggerReq): Promise<PipelineRunResp> {
    return request.post(`/api/pipeline/${id}/trigger`, data, { params: { project_id: projectId } });
  },

  retry(projectId: string, id: string, data: PipelineRunRetryReq): Promise<PipelineRunResp> {
    return request.post(`/api/pipeline-run/${id}/retry`, data, {
      params: { project_id: projectId },
    });
  },

  cancel(projectId: string, id: string, data: PipelineRunCancelReq): Promise<PipelineRunResp> {
    return request.post(`/api/pipeline-run/${id}/cancel`, data, {
      params: { project_id: projectId },
    });
  },

  listOutputs(
    projectId: string,
    runId: string,
    config?: AxiosRequestConfig
  ): Promise<PipelineRunOutputsResp> {
    return request.get(`/api/pipeline-run/${runId}/output`, {
      ...config,
      params: { project_id: projectId, ...config?.params },
    });
  },
};
