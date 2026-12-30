import { ref } from 'vue';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type {
  EnvironmentAccessResp,
  EnvironmentResp,
} from '@/gen/proto/orbit/v1/environment/environment';

const { mockApi } = vi.hoisted(() => ({
  mockApi: {
    createAccess: vi.fn(),
    updateAccess: vi.fn(),
    deleteAccess: vi.fn(),
  },
}));

vi.mock('@/api/project/environment', () => ({
  projectEnvironmentApi: mockApi,
}));

import { useEnvironmentAccessActions } from './useEnvironmentAccessActions';

const sampleAccess: EnvironmentAccessResp = {
  id: 'acc-1',
  environment_id: 'env-1',
  name: 'Primary SSH',
  target_type: 'ssh',
  ssh: {
    host: '10.0.0.2',
    port: 22,
    username: 'deploy',
    has_credential: true,
    host_key_fingerprint: '',
    host_identity_policy: 'negotiated',
  },
  target_may_be_shared: false,
  is_active_on_node: true,
  can_activate_on_node: true,
  needs_local_claim: false,
  revision: 1,
  created_at: '2026-12-15T00:00:00Z',
  updated_at: '2026-12-15T00:00:00Z',
};

const sampleEnv: EnvironmentResp = {
  id: 'env-1',
  project_id: 'proj-1',
  code: 'demo',
  platform: 'linux',
  workspace_root: '/srv/orbit',
  target_revision: 1,
  current_node_id: 'node-a',
  local_display: {
    node_id: 'node-a',
    platform: 'linux',
    host: 'localhost',
    username: 'ops',
  },
  accesses: [sampleAccess],
  created_at: '2026-12-15T00:00:00Z',
  updated_at: '2026-12-15T00:00:00Z',
};

function setup() {
  const environment = ref<EnvironmentResp | undefined>(sampleEnv);
  const operating = ref(false);
  const toast = { success: vi.fn(), warning: vi.fn(), error: vi.fn() };
  const actions = useEnvironmentAccessActions({
    environment,
    projectStore: { activeProjectId: 'proj-1' } as never,
    operating,
    executeOperation: async (task) => {
      operating.value = true;
      try {
        return await task();
      } finally {
        operating.value = false;
      }
    },
    isActive: () => true,
    isCurrentProject: (projectId) => projectId === 'proj-1',
    t: (key) => key,
    toast: toast as never,
  });
  return { actions, operating, toast };
}

describe('useEnvironmentAccessActions', () => {
  beforeEach(() => {
    mockApi.createAccess.mockReset();
    mockApi.updateAccess.mockReset();
    mockApi.deleteAccess.mockReset();
  });

  it('blocks dialog close and preserves state while operating, then clears on idle close', () => {
    const { actions, operating } = setup();
    actions.openEditAccessDialog(sampleAccess);
    actions.confirmDeleteAccess(sampleAccess);
    actions.accessSubmitError.value = 'err-a';
    actions.deleteSubmitError.value = 'err-d';

    operating.value = true;
    actions.handleAccessDialogOpenChange(false);
    actions.handleDeleteDialogOpenChange(false);
    expect(actions.isAccessDialogOpen.value).toBe(true);
    expect(actions.editingAccess.value).toEqual(sampleAccess);
    expect(actions.accessSubmitError.value).toBe('err-a');
    expect(actions.isDeleteDialogOpen.value).toBe(true);
    expect(actions.deletingAccess.value).toEqual(sampleAccess);
    expect(actions.deleteSubmitError.value).toBe('err-d');

    operating.value = false;
    actions.handleAccessDialogOpenChange(false);
    actions.handleDeleteDialogOpenChange(false);
    expect(actions.isAccessDialogOpen.value).toBe(false);
    expect(actions.editingAccess.value).toBeUndefined();
    expect(actions.accessSubmitError.value).toBe('');
    expect(actions.isDeleteDialogOpen.value).toBe(false);
    expect(actions.deletingAccess.value).toBeUndefined();
    expect(actions.deleteSubmitError.value).toBe('');
  });

  it('closes and clears dialog state directly on mutation success while operating is true', async () => {
    mockApi.createAccess.mockResolvedValue(sampleEnv);
    mockApi.updateAccess.mockResolvedValue(sampleEnv);
    mockApi.deleteAccess.mockResolvedValue({ ...sampleEnv, accesses: [] });

    const { actions } = setup();
    actions.openCreateAccessDialog();
    await actions.createAccess({
      name: 'Primary SSH',
      target_type: 'ssh',
      activate: true,
    });
    expect(actions.isAccessDialogOpen.value).toBe(false);
    expect(actions.editingAccess.value).toBeUndefined();

    actions.openEditAccessDialog(sampleAccess);
    await actions.updateAccess('acc-1', {
      name: 'Primary SSH',
      bind_to_node: false,
    });
    expect(actions.isAccessDialogOpen.value).toBe(false);
    expect(actions.editingAccess.value).toBeUndefined();

    actions.confirmDeleteAccess(sampleAccess);
    await actions.deleteAccess();
    expect(actions.isDeleteDialogOpen.value).toBe(false);
    expect(actions.deletingAccess.value).toBeUndefined();
  });
});
