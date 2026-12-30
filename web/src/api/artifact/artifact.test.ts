import { beforeEach, describe, expect, it, vi } from 'vitest';
import request from '@/utils/request';
import { artifactApi } from './artifact';

vi.mock('@/utils/request', () => ({
  default: { get: vi.fn() },
}));

describe('artifact API', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('queries image artifacts with project scope and filters including storage_type', async () => {
    await artifactApi.list('project-1', {
      scope: 'project',
      storage_type: 'registry',
      artifact_registry_id: 'reg-1',
      repository_id: 'repo-1',
      pipeline_id: 'pipe-1',
      image_name: 'orders-api',
      search: 'run-01',
      page: 2,
      per_page: 20,
    });
    expect(request.get).toHaveBeenCalledWith('/api/artifact', {
      params: {
        project_id: 'project-1',
        scope: 'project',
        storage_type: 'registry',
        artifact_registry_id: 'reg-1',
        repository_id: 'repo-1',
        pipeline_id: 'pipe-1',
        image_name: 'orders-api',
        search: 'run-01',
        page: 2,
        per_page: 20,
      },
    });
  });

  it('passes scope=shared when querying shared registry artifacts', async () => {
    await artifactApi.list('project-1', {
      scope: 'shared',
      artifact_registry_id: 'reg-1',
      page: 1,
      per_page: 10,
    });
    expect(request.get).toHaveBeenCalledWith('/api/artifact', {
      params: {
        project_id: 'project-1',
        scope: 'shared',
        artifact_registry_id: 'reg-1',
        page: 1,
        per_page: 10,
      },
    });
  });

  it('passes storage_type=local when querying local image artifacts', async () => {
    await artifactApi.list('project-1', {
      storage_type: 'local',
      page: 1,
      per_page: 10,
    });
    expect(request.get).toHaveBeenCalledWith('/api/artifact', {
      params: {
        project_id: 'project-1',
        storage_type: 'local',
        page: 1,
        per_page: 10,
      },
    });
  });

  it('fetches a single image artifact by id with optional scope', async () => {
    await artifactApi.get('project-1', 'artifact-1');
    expect(request.get).toHaveBeenCalledWith('/api/artifact/artifact-1', {
      params: { project_id: 'project-1' },
    });

    const controller = new AbortController();
    await artifactApi.get('project-1', 'art/1', controller.signal, 'shared');
    expect(request.get).toHaveBeenLastCalledWith('/api/artifact/art%2F1', {
      params: { project_id: 'project-1', scope: 'shared' },
      signal: controller.signal,
    });
  });
});
