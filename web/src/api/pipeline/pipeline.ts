import type {
  PipelineCreateReq,
  PipelineInstantiateReq,
  PipelinePaginatedResp,
  PipelineResp,
  PipelineTemplateUpdatePreviewResp,
  PipelineTemplateUpdateReq,
  PipelineUpdateReq,
} from '@/gen/proto/orbit/v1/pipeline/pipeline';
import type {
  PipelineStageImportReq,
  PipelineStageNodeUpdateReq,
  PipelineStageTemplateUpdatePreviewResp,
  PipelineStageTemplateUpdateReq,
} from '@/gen/proto/orbit/v1/pipeline/pipeline_stage';
import type { PipelineSnapshotResp } from '@/gen/proto/orbit/v1/pipeline/snapshot';
import request from '@/utils/request';

export const pipelineApi = {
  list(
    projectId: string,
    params?: {
      page?: number;
      per_page?: number;
      search?: string;
      kind?: string;
    },
    signal?: AbortSignal
  ): Promise<PipelinePaginatedResp> {
    return request.get('/api/pipeline', {
      params: { project_id: projectId, ...params },
      ...(signal ? { signal } : {}),
    });
  },

  get(projectId: string, id: string, signal?: AbortSignal): Promise<PipelineResp> {
    return request.get(`/api/pipeline/${encodeURIComponent(id)}`, {
      params: { project_id: projectId },
      ...(signal ? { signal } : {}),
    });
  },

  create(projectId: string, data: PipelineCreateReq, signal?: AbortSignal): Promise<PipelineResp> {
    return request.post('/api/pipeline', data, {
      params: { project_id: projectId },
      ...(signal ? { signal } : {}),
    });
  },

  update(
    projectId: string,
    id: string,
    data: PipelineUpdateReq,
    signal?: AbortSignal
  ): Promise<PipelineResp> {
    return request.put(`/api/pipeline/${encodeURIComponent(id)}`, data, {
      params: { project_id: projectId },
      ...(signal ? { signal } : {}),
    });
  },

  delete(projectId: string, id: string, signal?: AbortSignal): Promise<void> {
    return request.delete(`/api/pipeline/${encodeURIComponent(id)}`, {
      params: { project_id: projectId },
      ...(signal ? { signal } : {}),
    });
  },

  instantiate(
    projectId: string,
    id: string,
    data: PipelineInstantiateReq,
    signal?: AbortSignal
  ): Promise<PipelineResp> {
    return request.post(`/api/pipeline/${encodeURIComponent(id)}/instantiate`, data, {
      params: { project_id: projectId },
      ...(signal ? { signal } : {}),
    });
  },

  previewTemplateUpdate(
    projectId: string,
    pipelineId: string,
    signal?: AbortSignal
  ): Promise<PipelineTemplateUpdatePreviewResp> {
    return request.get(`/api/pipeline/${encodeURIComponent(pipelineId)}/template-update-preview`, {
      params: { project_id: projectId },
      ...(signal ? { signal } : {}),
    });
  },

  updateTemplate(
    projectId: string,
    pipelineId: string,
    data: PipelineTemplateUpdateReq,
    signal?: AbortSignal
  ): Promise<PipelineResp> {
    return request.post(`/api/pipeline/${encodeURIComponent(pipelineId)}/template-update`, data, {
      params: { project_id: projectId },
      ...(signal ? { signal } : {}),
    });
  },

  importStage(
    projectId: string,
    id: string,
    data: PipelineStageImportReq,
    signal?: AbortSignal
  ): Promise<PipelineResp> {
    return request.post(`/api/pipeline/${encodeURIComponent(id)}/stage`, data, {
      params: { project_id: projectId },
      ...(signal ? { signal } : {}),
    });
  },

  updateStage(
    projectId: string,
    pipelineId: string,
    stageId: string,
    data: PipelineStageNodeUpdateReq,
    signal?: AbortSignal
  ): Promise<PipelineResp> {
    return request.put(
      `/api/pipeline/${encodeURIComponent(pipelineId)}/stage/${encodeURIComponent(stageId)}`,
      data,
      {
        params: { project_id: projectId },
        ...(signal ? { signal } : {}),
      }
    );
  },

  deleteStage(
    projectId: string,
    pipelineId: string,
    stageId: string,
    signal?: AbortSignal
  ): Promise<PipelineResp> {
    return request.delete(
      `/api/pipeline/${encodeURIComponent(pipelineId)}/stage/${encodeURIComponent(stageId)}`,
      {
        params: { project_id: projectId },
        ...(signal ? { signal } : {}),
      }
    );
  },

  previewStageTemplateUpdate(
    projectId: string,
    pipelineId: string,
    stageId: string,
    signal?: AbortSignal
  ): Promise<PipelineStageTemplateUpdatePreviewResp> {
    return request.get(
      `/api/pipeline/${encodeURIComponent(pipelineId)}/stage/${encodeURIComponent(stageId)}/template-update-preview`,
      {
        params: { project_id: projectId },
        ...(signal ? { signal } : {}),
      }
    );
  },

  updateStageTemplate(
    projectId: string,
    pipelineId: string,
    stageId: string,
    data: PipelineStageTemplateUpdateReq,
    signal?: AbortSignal
  ): Promise<PipelineResp> {
    return request.post(
      `/api/pipeline/${encodeURIComponent(pipelineId)}/stage/${encodeURIComponent(stageId)}/template-update`,
      data,
      {
        params: { project_id: projectId },
        ...(signal ? { signal } : {}),
      }
    );
  },

  getSnapshot(projectId: string, id: string, signal?: AbortSignal): Promise<PipelineSnapshotResp> {
    return request.get(`/api/pipeline/snapshot/${encodeURIComponent(id)}`, {
      params: { project_id: projectId },
      ...(signal ? { signal } : {}),
    });
  },
};
