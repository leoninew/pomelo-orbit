import { describe, expect, it } from 'vitest';
import type {
  EnvironmentAccessResp,
  EnvironmentResp,
} from '@/gen/proto/orbit/v1/environment/environment';
import {
  accessCreateRequestFromForm,
  accessUpdateRequestFromForm,
  applyAccessTargetType,
  applyEnvironmentPlatform,
  applyEnvironmentTargetType,
  emptyEnvironmentAccessForm,
  emptyEnvironmentBaseForm,
  emptyEnvironmentForm,
  environmentFormDirty,
  environmentUpdateRequestFromBaseForm,
  hasFormErrors,
  hydrateEnvironmentBaseForm,
  hydrateEnvironmentForm,
  initializationEnvironmentRequestFromForm,
  validateEnvironmentAccessForm,
  validateEnvironmentBaseForm,
  validateEnvironmentForm,
} from '@/components/environment/environmentForm';

const initMessages = {
  host: 'host',
  port: 'port',
  username: 'username',
  workspaceRoot: 'workspace',
};

const accessMessages = {
  name: 'name',
  nameDuplicate: 'duplicate',
  host: 'host',
  port: 'port',
  username: 'username',
};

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

describe('environmentForm', () => {
  it('validates and maps environment base update requests', () => {
    const base = hydrateEnvironmentBaseForm(
      makeEnvironment({ platform: 'windows', workspace_root: 'D:\\orbit' })
    );
    expect(validateEnvironmentBaseForm(base, { workspaceRoot: 'invalid' })).toEqual({
      workspaceRoot: '',
    });
    expect(environmentUpdateRequestFromBaseForm(base)).toEqual({
      platform: 'windows',
      workspace_root: 'D:\\orbit',
    });

    const invalid = emptyEnvironmentBaseForm();
    invalid.platform = 'linux';
    invalid.workspaceRoot = 'D:\\orbit';
    expect(validateEnvironmentBaseForm(invalid, { workspaceRoot: 'invalid' })).toEqual({
      workspaceRoot: 'invalid',
    });
  });

  it('validates access names, duplicate names, and shared ssh target fields', () => {
    const form = emptyEnvironmentAccessForm('ssh');
    const missingErrors = validateEnvironmentAccessForm(form, accessMessages, {
      existingNames: ['LAN SSH'],
    });
    expect(missingErrors).toEqual({
      name: 'name',
      host: 'host',
      port: '',
      username: 'username',
    });
    expect(hasFormErrors(missingErrors)).toBe(true);

    form.name = 'LAN SSH';
    form.host = '192.0.2.10';
    form.port = 70000;
    form.username = 'deploy';
    expect(
      validateEnvironmentAccessForm(form, accessMessages, { existingNames: ['LAN SSH'] })
    ).toEqual({
      name: 'duplicate',
      host: '',
      port: 'port',
      username: '',
    });

    const initSshForm = emptyEnvironmentForm();
    initSshForm.targetType = 'ssh';
    initSshForm.host = 'bad host';
    initSshForm.port = 0;
    initSshForm.username = 'user\nname';
    initSshForm.workspaceRoot = '/srv/orbit';
    expect(validateEnvironmentForm(initSshForm, initMessages)).toEqual({
      host: 'host',
      port: 'port',
      username: 'username',
      workspaceRoot: '',
    });
  });

  it('builds create and update access payloads cleanly for local and ssh', () => {
    const sshForm = emptyEnvironmentAccessForm('ssh');
    sshForm.name = '  Public SSH ';
    sshForm.host = ' 203.0.113.10 ';
    sshForm.port = 2222;
    sshForm.username = ' deploy ';
    sshForm.hostIdentityPolicy = 'stable';
    sshForm.activate = false;

    expect(accessCreateRequestFromForm(sshForm)).toEqual({
      name: 'Public SSH',
      target_type: 'ssh',
      activate: false,
      ssh: {
        host: '203.0.113.10',
        port: 2222,
        username: 'deploy',
        host_identity_policy: 'stable',
      },
    });

    const localForm = emptyEnvironmentAccessForm('local');
    localForm.name = 'Local';
    localForm.bindToNode = true;
    expect(accessUpdateRequestFromForm(localForm)).toEqual({
      name: 'Local',
      bind_to_node: true,
    });
  });

  it('builds local and ssh initialization requests and tracks dirty state', () => {
    const localForm = emptyEnvironmentForm();
    localForm.workspaceRoot = '~/.pomelo-orbit';
    expect(hasFormErrors(validateEnvironmentForm(localForm, initMessages))).toBe(false);
    expect(initializationEnvironmentRequestFromForm(localForm)).toEqual({
      target_type: 'local',
      platform: 'linux',
      workspace_root: '~/.pomelo-orbit',
      access_name: '',
    });

    const snapshot = makeEnvironment({
      platform: 'linux',
      workspace_root: '/srv/orbit',
      accesses: [
        makeAccess({
          ssh: {
            host: 'example.test',
            port: 22,
            username: 'deploy',
            has_credential: true,
            host_key_fingerprint: '',
            host_identity_policy: 'stable',
          },
        }),
      ],
    });
    const hydrated = hydrateEnvironmentForm(snapshot);
    expect(hydrated.hostIdentityPolicy).toBe('stable');
    expect(environmentFormDirty(hydrated, snapshot)).toBe(false);
    expect(initializationEnvironmentRequestFromForm(hydrated)).toEqual({
      target_type: 'ssh',
      platform: 'linux',
      workspace_root: '/srv/orbit',
      access_name: 'LAN SSH',
      ssh: {
        host: 'example.test',
        port: 22,
        username: 'deploy',
        host_identity_policy: 'stable',
      },
    });

    hydrated.hostIdentityPolicy = 'negotiated';
    expect(environmentFormDirty(hydrated, snapshot)).toBe(true);
  });

  it('prefills local ssh host and username only when control-plane platform matches', () => {
    const windowsDisplay = {
      node_id: 'desktop-orbit',
      platform: 'windows',
      host: 'DESKTOP-ORBIT',
      username: 'orbit',
    };

    const next = applyEnvironmentTargetType(
      emptyEnvironmentForm(),
      'ssh',
      windowsDisplay,
      '~/.pomelo-orbit'
    );
    expect(next).toMatchObject({
      targetType: 'ssh',
      platform: 'windows',
      host: 'DESKTOP-ORBIT',
      username: 'orbit',
      workspaceRoot: '~/.pomelo-orbit',
    });

    expect(emptyEnvironmentAccessForm('ssh', windowsDisplay, 'linux')).toMatchObject({
      host: '',
      username: '',
    });
    expect(
      applyAccessTargetType(emptyEnvironmentAccessForm('local'), 'ssh', windowsDisplay, 'windows')
    ).toMatchObject({
      host: 'DESKTOP-ORBIT',
      username: 'orbit',
    });
    expect(
      applyEnvironmentPlatform(
        { ...emptyEnvironmentForm(), targetType: 'ssh', platform: 'linux' },
        'windows',
        windowsDisplay
      )
    ).toMatchObject({
      host: 'DESKTOP-ORBIT',
      username: 'orbit',
    });
  });
});
