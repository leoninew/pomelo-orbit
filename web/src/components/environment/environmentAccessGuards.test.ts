import { describe, expect, it } from 'vitest';
import type {
  EnvironmentAccessResp,
  EnvironmentResp,
} from '@/gen/proto/orbit/v1/environment/environment';
import {
  accessActivationDisabledReason,
  accessProbeDisabledReason,
  canCreateLocalAccess,
  canProbeEnvironmentAccess,
  findActiveEnvironmentAccess,
  hasLocalEnvironmentAccess,
  localPlatformMatchesEnvironment,
} from '@/components/environment/environmentAccessGuards';

function makeAccess(overrides: Partial<EnvironmentAccessResp> = {}): EnvironmentAccessResp {
  return {
    id: '01JACCESS00000000000000001',
    environment_id: '01JENV00000000000000000001',
    name: 'LAN SSH',
    target_type: 'ssh',
    ssh: {
      host: '192.0.2.10',
      port: 22,
      username: 'deploy',
      has_credential: true,
      host_key_fingerprint: 'SHA256:abc',
      host_identity_policy: 'negotiated',
    },
    target_may_be_shared: false,
    is_active_on_node: true,
    can_activate_on_node: true,
    needs_local_claim: false,
    revision: 1,
    created_at: '2026-12-15T00:00:00Z',
    updated_at: '2026-12-15T00:00:00Z',
    ...overrides,
  };
}

function makeEnvironment(overrides: Partial<EnvironmentResp> = {}): EnvironmentResp {
  return {
    id: '01JENV00000000000000000001',
    project_id: '01JPROJ0000000000000000001',
    code: 'demo',
    platform: 'linux',
    workspace_root: '/srv/orbit',
    target_revision: 1,
    current_node_id: 'node-a',
    local_display: {
      node_id: 'node-a',
      platform: 'linux',
      host: 'host-a',
      username: 'orbit',
    },
    active_access_id: '01JACCESS00000000000000001',
    accesses: [makeAccess()],
    created_at: '2026-12-15T00:00:00Z',
    updated_at: '2026-12-15T00:00:00Z',
    ...overrides,
  };
}

describe('environmentAccessGuards', () => {
  it('resolves active access and local creation capability across platforms and nodes', () => {
    const otherNodeLocal = makeAccess({
      id: '01JACCESS00000000000000002',
      name: 'Local',
      target_type: 'local',
      local_node_id: 'node-b',
      ssh: undefined,
      is_active_on_node: false,
      can_activate_on_node: false,
    });
    const envWithLocal = makeEnvironment({ accesses: [makeAccess(), otherNodeLocal] });

    expect(findActiveEnvironmentAccess(envWithLocal)?.id).toBe('01JACCESS00000000000000001');
    expect(hasLocalEnvironmentAccess(envWithLocal)).toBe(true);
    expect(canCreateLocalAccess(envWithLocal)).toBe(false);
    expect(canCreateLocalAccess(makeEnvironment({ accesses: [makeAccess()] }))).toBe(true);

    const mismatchedPlatformEnv = makeEnvironment({
      platform: 'windows',
      accesses: [makeAccess()],
      local_display: {
        node_id: 'node-a',
        platform: 'linux',
        host: 'host-a',
        username: 'orbit',
      },
    });
    expect(localPlatformMatchesEnvironment(mismatchedPlatformEnv)).toBe(false);
    expect(canCreateLocalAccess(mismatchedPlatformEnv)).toBe(false);
  });

  it('reports activation and probe disabled reasons for local and ssh accesses', () => {
    const otherNodeLocal = makeAccess({
      id: '01JACCESS00000000000000002',
      name: 'Local',
      target_type: 'local',
      local_node_id: 'node-b',
      ssh: undefined,
      is_active_on_node: false,
      can_activate_on_node: false,
      needs_local_claim: false,
    });
    const unboundLocal = makeAccess({
      id: '01JACCESS00000000000000003',
      name: 'Legacy Local',
      target_type: 'local',
      local_node_id: undefined,
      ssh: undefined,
      is_active_on_node: false,
      can_activate_on_node: false,
      needs_local_claim: true,
    });
    const env = makeEnvironment({ accesses: [makeAccess(), otherNodeLocal] });

    expect(accessActivationDisabledReason(otherNodeLocal, env)).toBe('other_node');
    expect(
      accessActivationDisabledReason(unboundLocal, {
        ...env,
        platform: 'windows',
      })
    ).toBe('platform_mismatch');
    expect(
      accessActivationDisabledReason(unboundLocal, {
        ...env,
        current_node_id: '',
      })
    ).toBe('missing_node_id');

    expect(canProbeEnvironmentAccess(otherNodeLocal, 'node-a')).toBe(false);
    expect(accessProbeDisabledReason(otherNodeLocal, 'node-a')).toBe('other_node');
    expect(canProbeEnvironmentAccess(unboundLocal, 'node-a')).toBe(false);
    expect(accessProbeDisabledReason(unboundLocal, 'node-a')).toBe('needs_local_claim');
    expect(accessProbeDisabledReason(unboundLocal, '')).toBe('missing_node_id');
    expect(canProbeEnvironmentAccess(makeAccess(), 'node-a')).toBe(true);
    expect(accessProbeDisabledReason(makeAccess(), 'node-a')).toBeNull();
  });
});
