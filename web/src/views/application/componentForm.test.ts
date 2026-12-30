import { describe, expect, it } from 'vitest';
import type { VersionComponentResp } from '@/gen/proto/orbit/v1/application/version';
import {
  componentBasicRequestFromForm,
  componentCreateRequestFromForm,
  componentDependenciesRequestFromForm,
  componentDevicesRequestFromForm,
  componentEndpointsRequestFromForm,
  componentFormErrorMessage,
  componentFormFromResponse,
  componentIdentityRequestFromForm,
  componentMountsRequestFromForm,
  componentResourcesRequestFromForm,
  componentRuntimeRequestFromForm,
  componentTmpfsRequestFromForm,
  componentUlimitsRequestFromForm,
  emptyComponentForm,
  validateComponentBasicFields,
  validateDeviceRow,
  validateHealthcheckFields,
  validateMountRow,
  validateTmpfsRow,
  validateUlimitRow,
} from './componentForm';

describe('componentForm', () => {
  it('creates and clears container identity with field validation', () => {
    const form = emptyComponentForm();
    form.name = 'orbit';
    form.image = 'orbit:1';
    form.user = '1000:1000';
    form.group_add = '988\ndocker';
    const result = componentCreateRequestFromForm(form);
    expect(result.valid).toBe(true);
    if (result.valid) {
      expect(result.value).toMatchObject({ user: '1000:1000', group_add: ['988', 'docker'] });
    }
    form.user = '1000:';
    expect(componentIdentityRequestFromForm(form)).toEqual({ valid: false, error: 'user' });
    form.user = '';
    form.group_add = '';
    const cleared = componentIdentityRequestFromForm(form);
    if (cleared.valid) {
      expect(cleared.value).toMatchObject({ user: undefined, group_add: [] });
    } else {
      throw new Error('Cannot clear identity');
    }
  });

  it('saves identity independently from basic fields', () => {
    const form = emptyComponentForm();
    form.user = '1000:1000';
    form.group_add = '988';
    expect(componentIdentityRequestFromForm(form)).toEqual({
      valid: true,
      value: { user: '1000:1000', group_add: ['988'] },
    });
    form.name = 'orbit';
    form.image = 'orbit:1';
    form.user = '1000:';
    form.group_add = '988,,docker';
    const basic = componentBasicRequestFromForm(form);
    expect(basic.valid).toBe(true);
    if (!basic.valid) {
      throw new Error('Identity errors blocked basic fields');
    }
    expect(basic.value).not.toHaveProperty('user');
    expect(basic.value).not.toHaveProperty('group_add');
  });

  it('allows explicit sharing only for absolute directory sources', () => {
    const form = emptyComponentForm();
    form.mounts.push({
      source_type: 'directory',
      source: '/srv/data',
      target: '/app/data',
      read_only: false,
      source_is_host_path: true,
      shared: true,
      content: '',
      mode: '',
      ignore_if_exists: false,
    });
    expect(componentMountsRequestFromForm(form)).toMatchObject({
      valid: true,
      value: { mounts: [{ shared: true }] },
    });
    const mount = form.mounts[0];
    if (!mount) {
      throw new Error('Missing mount');
    }
    mount.source = './data';
    expect(componentMountsRequestFromForm(form)).toEqual({ valid: false, error: 'mounts' });
  });
  it('preserves entered configuration text', () => {
    const form = emptyComponentForm();
    form.name = 'api';
    form.image = 'nginx:1.27';
    form.entrypoint = '  /docker-entrypoint.sh  ';
    form.command = '  nginx  ';
    form.env.push({ key: ' TOKEN ', value: ' ${TOKEN} ' });
    form.mounts.push({
      source_type: 'controlled_file',
      source: './config/app.conf',
      target: '/etc/app.conf',
      read_only: false,
      source_is_host_path: false,
      shared: false,
      content: ' key = value ',
      mode: '0644',
      ignore_if_exists: false,
    });

    expect(componentBasicRequestFromForm(form)).toMatchObject({
      valid: true,
      value: { entrypoint: '  /docker-entrypoint.sh  ', command: '  nginx  ' },
    });
    expect(componentMountsRequestFromForm(form)).toMatchObject({
      valid: true,
      value: {
        mounts: [{ content: ' key = value ', mode: '0644', ignore_if_exists: false }],
      },
    });
  });

  it('rejects managed mount sources without the explicit compose prefix', () => {
    const form = emptyComponentForm();
    form.mounts.push({
      source_type: 'controlled_file',
      source: 'config/app.conf',
      target: '/etc/app.conf',
      read_only: false,
      source_is_host_path: false,
      shared: false,
      content: 'key=value',
      mode: '0644',
      ignore_if_exists: false,
    });

    expect(componentMountsRequestFromForm(form)).toEqual({ valid: false, error: 'mounts' });
  });

  it('accepts absolute paths for non-volume mounts', () => {
    const form = emptyComponentForm();
    form.mounts.push({
      source_type: 'controlled_file',
      source: '/etc/app/app.env',
      target: '/app/.env',
      read_only: false,
      source_is_host_path: false,
      shared: false,
      content: 'key=value',
      mode: '0644',
      ignore_if_exists: false,
    });

    expect(componentMountsRequestFromForm(form)).toMatchObject({
      valid: true,
      value: { mounts: [{ source: '/etc/app/app.env' }] },
    });
  });

  it('rejects backslash mount paths', () => {
    const form = emptyComponentForm();
    form.mounts.push({
      source_type: 'directory',
      source: 'C:\\data',
      target: '/var/lib/app',
      read_only: false,
      source_is_host_path: false,
      shared: false,
      content: '',
      mode: '',
      ignore_if_exists: false,
    });

    expect(componentMountsRequestFromForm(form)).toEqual({ valid: false, error: 'mounts' });
  });

  it('rejects bare paths for directory mounts because Compose treats them as volumes', () => {
    const form = emptyComponentForm();
    form.mounts.push({
      source_type: 'directory',
      source: 'data',
      target: '/var/lib/app',
      read_only: false,
      source_is_host_path: false,
      shared: false,
      content: '',
      mode: '',
      ignore_if_exists: false,
    });

    expect(componentMountsRequestFromForm(form)).toEqual({ valid: false, error: 'mounts' });
  });

  it('rejects incomplete rows instead of dropping them', () => {
    const form = emptyComponentForm();
    form.name = 'api';
    form.image = 'nginx:1.27';
    form.ports.push({ host_port: '8080', container_port: '' });

    expect(componentEndpointsRequestFromForm(form)).toEqual({ valid: false, error: 'ports' });
  });

  it('serializes a group without validating other groups', () => {
    const form = emptyComponentForm();
    form.name = 'api';
    form.image = 'nginx:1.27';
    form.ports.push({ host_port: '8080', container_port: '' });

    expect(componentBasicRequestFromForm(form)).toEqual({
      valid: true,
      value: {
        name: 'api',
        image: 'nginx:1.27',
        entrypoint: '',
        command: '',
        pull_policy: 'missing',
        restart_policy: 'unless-stopped',
        artifact_registry_id: '',
        artifact_id: '',
      },
    });
  });

  it('uses the missing default in a new component create request', () => {
    const form = emptyComponentForm();
    form.name = 'api';
    form.image = 'nginx:1.27';

    expect(componentCreateRequestFromForm(form)).toEqual({
      valid: true,
      value: {
        name: 'api',
        image: 'nginx:1.27',
        entrypoint: '',
        command: '',
        pull_policy: 'missing',
        restart_policy: 'unless-stopped',
        artifact_registry_id: undefined,
        artifact_id: undefined,
        user: undefined,
        group_add: [],
      },
    });
  });

  it('preserves explicit registry and artifact binding on create and explicit clearing on update', () => {
    const form = emptyComponentForm();
    form.name = 'api';
    form.image = 'registry.example.com/team/api:v1';
    form.artifact_registry_id = 'reg-1';
    form.artifact_id = 'art-1';

    expect(componentCreateRequestFromForm(form)).toMatchObject({
      valid: true,
      value: {
        artifact_registry_id: 'reg-1',
        artifact_id: 'art-1',
      },
    });

    form.artifact_registry_id = '';
    form.artifact_id = '';
    expect(componentBasicRequestFromForm(form)).toMatchObject({
      valid: true,
      value: {
        artifact_registry_id: '',
        artifact_id: '',
      },
    });
  });

  it('rejects an omitted or unsupported pull policy', () => {
    const form = emptyComponentForm();
    form.name = 'api';
    form.image = 'nginx:1.27';

    form.pull_policy = '';
    expect(componentBasicRequestFromForm(form)).toEqual({ valid: false, error: 'pullPolicy' });

    form.pull_policy = 'on-demand';
    expect(componentBasicRequestFromForm(form)).toEqual({ valid: false, error: 'pullPolicy' });
  });

  it('rejects an omitted or unsupported restart policy', () => {
    const form = emptyComponentForm();
    form.name = 'api';
    form.image = 'nginx:1.27';

    form.restart_policy = '';
    expect(componentBasicRequestFromForm(form)).toEqual({ valid: false, error: 'restartPolicy' });

    form.restart_policy = 'on-demand';
    expect(componentBasicRequestFromForm(form)).toEqual({ valid: false, error: 'restartPolicy' });
  });

  it('keeps a health check as one command field', () => {
    const form = emptyComponentForm();
    form.healthcheck_enabled = true;
    form.healthcheck_test_mode = 'CMD-SHELL';
    form.healthcheck_test = 'wget -qO- http://localhost/health || exit 1';

    expect(componentRuntimeRequestFromForm(form)).toEqual({
      valid: true,
      value: {
        healthcheck: {
          test_mode: 'CMD-SHELL',
          test: 'wget -qO- http://localhost/health || exit 1',
          interval: undefined,
          timeout: undefined,
          retries: undefined,
          start_period: undefined,
          start_interval: undefined,
          disabled: false,
        },
      },
    });
  });

  it('serializes each network and storage card independently', () => {
    const form = emptyComponentForm();
    form.ports.push({ host_port: '8080', container_port: '80' });
    form.env.push({ key: 'TOKEN', value: '${TOKEN}' });
    form.mounts.push({
      source_type: 'directory',
      source: './data',
      target: '/var/lib/app',
      read_only: false,
      source_is_host_path: false,
      shared: false,
      content: '',
      mode: '',
      ignore_if_exists: false,
    });
    form.dependencies.push({ name: 'database', condition: 'service_healthy' });

    expect(componentEndpointsRequestFromForm(form)).toEqual({
      valid: true,
      value: {
        endpoints: [{ protocol: 'tcp', container_port: 80, mode: 'host', listen_port: 8080 }],
      },
    });
    expect(componentMountsRequestFromForm(form)).toEqual({
      valid: true,
      value: {
        mounts: [
          {
            source_type: 'directory',
            source: './data',
            target: '/var/lib/app',
            read_only: false,
            source_is_host_path: false,
            shared: false,
            content: undefined,
            mode: '',
            ignore_if_exists: false,
          },
        ],
      },
    });
    expect(componentDependenciesRequestFromForm(form)).toEqual({
      valid: true,
      value: { dependencies: [{ name: 'database', condition: 'service_healthy' }] },
    });
  });

  it('serializes a gateway HTTP endpoint without a host port', () => {
    const form = emptyComponentForm();
    form.ports.push({
      protocol: 'http',
      host_port: '',
      container_port: '80',
      mode: 'gateway',
      entrypoint: 'web',
      path_prefix: '/',
    });

    expect(componentEndpointsRequestFromForm(form)).toEqual({
      valid: true,
      value: {
        endpoints: [
          {
            protocol: 'http',
            container_port: 80,
            mode: 'gateway',
            entrypoint: 'web',
            path_prefix: '/',
          },
        ],
      },
    });
  });

  it.each(['tcp', 'udp'])('omits HTTP routing settings from %s endpoints', (protocol) => {
    const form = emptyComponentForm();
    form.ports.push({
      protocol,
      host_port: '5432',
      container_port: '5432',
      mode: 'host',
      bind_address: '127.0.0.1',
      entrypoint: 'web',
      path_prefix: '/database',
    });

    expect(componentEndpointsRequestFromForm(form)).toEqual({
      valid: true,
      value: {
        endpoints: [
          {
            protocol,
            container_port: 5432,
            mode: 'host',
            listen_port: 5432,
            bind_address: '127.0.0.1',
          },
        ],
      },
    });
  });

  it('serializes advanced cards independently', () => {
    const form = emptyComponentForm();
    form.resources.limit_memory = '512m';
    form.tmpfs.push({ target: '/tmp', size_bytes: '1048576', mode: '1777' });
    form.ulimits.push({ name: 'nofile', soft: '1024', hard: '2048' });

    expect(componentResourcesRequestFromForm(form.resources)).toEqual({
      limit_memory: '512m',
    });
    expect(componentTmpfsRequestFromForm(form.tmpfs)).toEqual({
      valid: true,
      value: [{ target: '/tmp', size_bytes: 1048576, mode: '1777' }],
    });
    expect(componentUlimitsRequestFromForm(form.ulimits)).toEqual({
      valid: true,
      value: [{ name: 'nofile', soft: 1024, hard: 2048 }],
    });
  });

  it('hydrates full form from component response and clears healthcheck when disabled', () => {
    const response: VersionComponentResp = {
      id: 'comp-1',
      version_id: 'ver-1',
      name: 'worker',
      image: 'busybox:1.36',
      entrypoint: '/bin/sh',
      command: '-c "sleep 10"',
      pull_policy: 'always',
      restart_policy: 'on-failure',
      user: '1000:1000',
      group_add: ['100', '200'],
      env: [{ key: 'MODE', value: 'prod' }],
      endpoints: [
        {
          protocol: 'http',
          container_port: 8080,
          mode: 'gateway',
          entrypoint: 'web',
          path_prefix: '/worker',
        },
      ],
      mounts: [],
      dependencies: [{ name: 'db', condition: 'service_healthy' }],
      healthcheck: {
        test_mode: 'CMD-SHELL',
        test: 'true',
        interval: '10s',
        timeout: '5s',
        retries: 3,
        start_period: '5s',
        start_interval: '2s',
        disabled: false,
      },
      resources: {
        limit_cpus: '2',
        limit_memory: '1g',
      },
      tmpfs: [{ target: '/tmp', size_bytes: 2097152, mode: '1777' }],
      ulimits: [{ name: 'nofile', soft: 1024, hard: 2048 }],
      devices: [{ driver: 'nvidia', count: 'all', capabilities: ['gpu', 'compute'] }],
      artifact_registry_id: 'reg-1',
      artifact_registry_name: 'Primary Registry',
      artifact_registry_host: 'registry.example.com',
      artifact_registry_namespace: 'team',
      artifact_id: 'art-1',
      artifact_image_ref: 'registry.example.com/team/worker:v1',
      created_at: '2026-12-16T00:00:00Z',
      updated_at: '2026-12-16T00:00:00Z',
    };

    const form = componentFormFromResponse(response);
    expect(form.name).toBe('worker');
    expect(form.artifact_registry_id).toBe('reg-1');
    expect(form.artifact_id).toBe('art-1');
    expect(form.group_add).toBe('100, 200');
    expect(form.healthcheck_enabled).toBe(true);
    expect(form.healthcheck_retries).toBe('3');
    expect(form.devices).toEqual([
      { driver: 'nvidia', count: 'all', capabilities: ['gpu', 'compute'] },
    ]);

    form.healthcheck_enabled = false;
    expect(componentRuntimeRequestFromForm(form)).toEqual({
      valid: true,
      value: { healthcheck: undefined },
    });
  });

  it('validates devices, unsafe integers, and trimmed basic fields consistently', () => {
    expect(
      componentDevicesRequestFromForm([{ driver: 'nvidia', count: 'all', capabilities: ['gpu'] }])
    ).toEqual({
      valid: true,
      value: { devices: [{ driver: 'nvidia', count: 'all', capabilities: ['gpu'] }] },
    });
    expect(
      componentDevicesRequestFromForm([
        { driver: 'nvidia', count: 'all', capabilities: ['compute'] },
      ])
    ).toEqual({ valid: false, error: 'devices' });

    expect(validateDeviceRow('nvidia', '0', 'compute')).toEqual({
      driver: '',
      count: 'application.componentDetail.validation.invalidDevice',
      capabilities: 'application.componentDetail.validation.invalidDevice',
    });
    expect(componentFormErrorMessage((key) => key, 'devices')).toBe(
      'application.componentDetail.validation.invalidDevice'
    );

    expect(
      validateComponentBasicFields({
        name: '   ',
        image: '   ',
        pull_policy: '',
        restart_policy: 'bad',
      })
    ).toEqual({
      name: 'application.componentDetail.validation.componentNameRequired',
      image: 'application.componentDetail.validation.imageRequired',
      pullPolicy: 'application.componentDetail.validation.pullPolicy',
      restartPolicy: 'application.componentDetail.validation.restartPolicy',
    });

    expect(
      validateHealthcheckFields({
        healthcheck_disabled: false,
        healthcheck_test_mode: 'CMD',
        healthcheck_test: 'true',
        healthcheck_retries: '99999999999999999999',
      }).retries
    ).toBe('application.componentDetail.validation.healthcheckTest');

    expect(validateTmpfsRow({ target: '   ', size_bytes: '1048576', mode: '1777' }).target).toBe(
      'application.componentDetail.validation.invalidTmpfs'
    );
    expect(
      validateUlimitRow({ name: 'nofile', soft: '99999999999999999999', hard: '1024' }).soft
    ).toBe('application.componentDetail.validation.invalidUlimit');
  });

  it('aligns validateMountRow with mount serialization constraints', () => {
    const baseMount = {
      source_type: 'controlled_file',
      source: '/etc/app.conf',
      target: '/etc/app.conf',
      read_only: false,
      source_is_host_path: false,
      shared: false,
      content: 'ok',
      mode: '0644',
      ignore_if_exists: false,
    };
    const invalidKey = 'application.componentDetail.validation.rowIncomplete';

    expect(validateMountRow(baseMount)).toEqual({ source_type: '', source: '', target: '' });
    expect(validateMountRow({ ...baseMount, read_only: true }).source_type).toBe(invalidKey);
    expect(validateMountRow({ ...baseMount, mode: '755' }).source_type).toBe(invalidKey);
    expect(
      validateMountRow({
        ...baseMount,
        source_type: 'named_volume',
        source: 'data-vol',
        content: '',
        mode: '',
        source_is_host_path: true,
      }).source_type
    ).toBe(invalidKey);
    expect(
      validateMountRow({
        ...baseMount,
        source_type: 'directory',
        source: '/data',
        content: 'unexpected',
        mode: '',
      }).source_type
    ).toBe(invalidKey);
    expect(componentMountsRequestFromForm({ mounts: [{ ...baseMount, read_only: true }] })).toEqual(
      { valid: false, error: 'mounts' }
    );
  });
});
