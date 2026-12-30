import type { VersionComponentResp } from '@/gen/proto/orbit/v1/application/version';
import { inputText } from './primitives';
import type { ComponentForm } from './types';

export function emptyComponentForm(): ComponentForm {
  return {
    name: '',
    image: '',
    artifact_registry_id: '',
    artifact_id: '',
    entrypoint: '',
    command: '',
    user: '',
    group_add: '',
    env: [],
    ports: [],
    mounts: [],
    dependencies: [],
    healthcheck_enabled: false,
    healthcheck_disabled: false,
    healthcheck_test_mode: '',
    healthcheck_test: '',
    healthcheck_interval: '',
    healthcheck_timeout: '',
    healthcheck_retries: '',
    healthcheck_start_period: '',
    healthcheck_start_interval: '',
    pull_policy: 'missing',
    restart_policy: 'unless-stopped',
    resources: {
      limit_cpus: '',
      limit_memory: '',
      reservation_cpus: '',
      reservation_memory: '',
    },
    tmpfs: [],
    ulimits: [],
    devices: [],
  };
}

export function componentFormFromResponse(component: VersionComponentResp): ComponentForm {
  const healthcheck = component.healthcheck;
  const resources = component.resources;
  return {
    name: component.name,
    image: component.image,
    artifact_registry_id: component.artifact_registry_id ?? '',
    artifact_id: component.artifact_id ?? '',
    entrypoint: component.entrypoint,
    command: component.command,
    user: component.user ?? '',
    group_add: component.group_add.join(', '),
    env: component.env.map((item) => ({ key: item.key, value: item.value })),
    ports: component.endpoints.map((item) => ({
      protocol: item.protocol,
      host_port: item.listen_port === undefined ? '' : String(item.listen_port),
      container_port: String(item.container_port),
      mode: item.mode,
      bind_address: inputText(item.bind_address),
      entrypoint: inputText(item.entrypoint),
      path_prefix: inputText(item.path_prefix),
    })),
    mounts: component.mounts.map((item) => ({
      source_type: item.source_type,
      source: item.source,
      target: item.target,
      read_only: item.read_only,
      source_is_host_path: item.source_is_host_path,
      shared: item.shared,
      content: inputText(item.content),
      mode: inputText(item.mode),
      ignore_if_exists: item.ignore_if_exists,
    })),
    dependencies: component.dependencies.map((item) => ({
      name: item.name,
      condition: item.condition,
    })),
    healthcheck_enabled: healthcheck !== undefined,
    healthcheck_disabled: healthcheck?.disabled === true,
    healthcheck_test_mode: inputText(healthcheck?.test_mode),
    healthcheck_test: inputText(healthcheck?.test),
    healthcheck_interval: inputText(healthcheck?.interval),
    healthcheck_timeout: inputText(healthcheck?.timeout),
    healthcheck_retries: healthcheck?.retries === undefined ? '' : String(healthcheck.retries),
    healthcheck_start_period: inputText(healthcheck?.start_period),
    healthcheck_start_interval: inputText(healthcheck?.start_interval),
    pull_policy: component.pull_policy,
    restart_policy: inputText(component.restart_policy),
    resources: {
      limit_cpus: inputText(resources?.limit_cpus),
      limit_memory: inputText(resources?.limit_memory),
      reservation_cpus: inputText(resources?.reservation_cpus),
      reservation_memory: inputText(resources?.reservation_memory),
    },
    tmpfs: component.tmpfs.map((item) => ({
      target: item.target,
      size_bytes: String(item.size_bytes),
      mode: item.mode,
    })),
    ulimits: component.ulimits.map((item) => ({
      name: item.name,
      soft: String(item.soft),
      hard: String(item.hard),
    })),
    devices: component.devices.map((item) => ({
      driver: item.driver,
      count: item.count,
      capabilities: [...item.capabilities],
    })),
  };
}
