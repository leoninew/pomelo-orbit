import { describe, expect, it } from 'vitest';
import type { ServiceComponentDetailResp } from '@/gen/proto/orbit/v1/service/service';
import {
  buildServiceComponentEnvironmentPayload,
  buildServiceComponentOverlayDraft,
  buildServiceComponentOverlayPayload,
  endpointFields,
  endpointHasChanges,
  normalizeEndpointValues,
  runtimeFieldDiffers,
  validateEndpointValues,
} from './serviceComponentOverlay';

function sampleDetail(): ServiceComponentDetailResp {
  return {
    version_component: {
      id: 'vc-1',
      name: 'api',
      image: 'nginx:1.27',
      pull_policy: 'missing',
      entrypoint: '/bin/sh',
      command: 'nginx -g "daemon off;"',
      restart_policy: 'unless-stopped',
      user: '1000:1000',
      group_add: ['100'],
      env: [
        { key: 'LOG_LEVEL', value: 'info' },
        { key: 'DEBUG', value: 'false' },
      ],
      mounts: [],
      resources: {
        limit_cpus: '1',
        limit_memory: '512m',
        reservation_cpus: '0.25',
        reservation_memory: '128m',
      },
      endpoints: [
        {
          protocol: 'http',
          container_port: 8080,
          mode: 'gateway',
          bind_address: '',
          listen_port: 0,
          entrypoint: 'web',
          path_prefix: '/api',
        },
        {
          protocol: 'tcp',
          container_port: 5432,
          mode: 'local',
          bind_address: '127.0.0.1',
          listen_port: 15432,
          entrypoint: '',
          path_prefix: '',
        },
      ],
    },
    service_component: {
      id: 'sc-1',
      service_id: 'svc-1',
      source_version_component_id: 'vc-1',
      component_name: 'api',
      status: 'running',
      image: 'nginx:1.27',
      container_name: 'api-1',
      effective_endpoints: [],
      created_at: '2026-12-16T00:00:00Z',
      updated_at: '2026-12-16T00:00:00Z',
      pull_policy: 'always',
      entrypoint: undefined,
      command: 'nginx -g "daemon off; error_log /dev/stderr;"',
      restart_policy: undefined,
      user: '1001:1001',
      group_add: { values: ['200', '300'] },
      env: [
        { key: 'LOG_LEVEL', value: 'debug', state: 'override' },
        { key: 'DEBUG', value: '', state: 'deleted' },
      ],
      mounts: [],
      resources: {
        state: 'override',
        limit_cpus: '2',
        limit_memory: undefined,
        reservation_cpus: undefined,
        reservation_memory: undefined,
      },
      endpoints: [
        {
          protocol: 'http',
          container_port: 8080,
          state: 'override',
          mode: 'gateway',
          entrypoint: 'websecure',
          path_prefix: '/v2',
        },
        {
          protocol: 'tcp',
          container_port: 5432,
          state: 'deleted',
        },
      ],
    },
  };
}

describe('serviceComponentOverlay', () => {
  it('builds draft and round-trips overlay update payload accurately', () => {
    const detail = sampleDetail();
    const draft = buildServiceComponentOverlayDraft(detail);

    expect(draft.runtimeDraft.pull_policy).toEqual({
      base: 'missing',
      value: 'always',
      overridden: true,
    });
    expect(runtimeFieldDiffers(draft.runtimeDraft.pull_policy)).toBe(true);
    expect(runtimeFieldDiffers(draft.runtimeDraft.entrypoint)).toBe(false);
    expect(draft.endpointRows[0] && endpointHasChanges(draft.endpointRows[0])).toBe(true);
    expect(draft.endpointRows[1]?.deleted).toBe(true);
    expect(draft.resourceFields.map((field) => field.labelKey)).toEqual([
      'application.componentDetail.fields.limitCpus',
      'application.componentDetail.fields.limitMemory',
      'application.componentDetail.fields.reservationCpus',
      'application.componentDetail.fields.reservationMemory',
    ]);
    expect(endpointFields('http', 'gateway').map((field) => field.labelKey)).toEqual([
      'service.componentDetail.endpointFields.mode',
      'service.componentDetail.endpointFields.entrypoint',
      'service.componentDetail.endpointFields.pathPrefix',
    ]);

    const payload = buildServiceComponentOverlayPayload(draft);
    expect(payload).toEqual({
      user: '1001:1001',
      group_add: { values: ['200', '300'] },
      entrypoint: undefined,
      command: 'nginx -g "daemon off; error_log /dev/stderr;"',
      pull_policy: 'always',
      restart_policy: undefined,
      env: [
        { key: 'LOG_LEVEL', value: 'debug', state: 'override' },
        { key: 'DEBUG', state: 'deleted' },
      ],
      mounts: [],
      resources: {
        state: 'override',
        limit_cpus: '2',
        limit_memory: undefined,
        reservation_cpus: undefined,
        reservation_memory: undefined,
      },
      endpoints: [
        {
          protocol: 'http',
          container_port: 8080,
          state: 'override',
          mode: 'gateway',
          bind_address: undefined,
          listen_port: undefined,
          entrypoint: 'websecure',
          path_prefix: '/v2',
        },
        {
          protocol: 'tcp',
          container_port: 5432,
          state: 'deleted',
        },
      ],
    });
  });

  it('normalizes and validates endpoint values by protocol and mode', () => {
    expect(
      normalizeEndpointValues('tcp', {
        mode: 'gateway',
        bind_address: '127.0.0.1',
        listen_port: '8080',
        entrypoint: 'web',
        path_prefix: '/api',
      })
    ).toEqual({
      mode: 'internal',
      bind_address: '',
      listen_port: '',
      entrypoint: '',
      path_prefix: '',
    });

    expect(
      validateEndpointValues('tcp', {
        mode: 'local',
        bind_address: '127.0.0.1',
        listen_port: '70000',
        entrypoint: '',
        path_prefix: '',
      })
    ).toEqual({
      mode: '',
      listen_port: 'application.componentDetail.validation.invalidPort',
    });

    expect(
      validateEndpointValues('tcp', {
        mode: 'gateway',
        bind_address: '',
        listen_port: '',
        entrypoint: '',
        path_prefix: '',
      })
    ).toEqual({
      mode: 'application.componentDetail.validation.invalidEndpoint',
      listen_port: '',
    });
  });

  it('builds environment-only update payload without clobbering sibling overlays', () => {
    const detail = sampleDetail();
    const serviceComponent = detail.service_component;
    if (!serviceComponent) {
      throw new Error('service_component fixture missing');
    }
    const draft = buildServiceComponentOverlayDraft(detail);
    const firstEnvRow = draft.environmentRows[0];
    if (!firstEnvRow) {
      throw new Error('environment row missing');
    }
    firstEnvRow.value = 'warn';
    firstEnvRow.overridden = true;

    const payload = buildServiceComponentEnvironmentPayload(
      serviceComponent,
      draft.environmentRows
    );
    expect(payload.pull_policy).toBe('always');
    expect(payload.env).toEqual([
      { key: 'LOG_LEVEL', value: 'warn', state: 'override' },
      { key: 'DEBUG', state: 'deleted' },
    ]);
    expect(payload.endpoints).toEqual(serviceComponent.endpoints);
  });
});
