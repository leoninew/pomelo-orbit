import type { ComponentEnv } from '@/gen/proto/orbit/v1/application/version';

export interface PortRow {
  protocol?: string;
  host_port: string;
  container_port: string;
  mode?: string;
  bind_address?: string;
  entrypoint?: string;
  path_prefix?: string;
}

export interface MountRow {
  source_type: string;
  source: string;
  target: string;
  read_only: boolean;
  source_is_host_path: boolean;
  shared: boolean;
  content: string;
  mode: string;
  ignore_if_exists: boolean;
}

export interface DependencyRow {
  name: string;
  condition: string;
}

export interface TmpfsRow {
  target: string;
  size_bytes: string;
  mode: string;
}

export interface UlimitRow {
  name: string;
  soft: string;
  hard: string;
}

export interface DeviceRow {
  driver: string;
  count: string;
  capabilities: string[];
}

export interface ComponentForm {
  name: string;
  image: string;
  artifact_registry_id: string;
  artifact_id: string;
  entrypoint: string;
  command: string;
  user: string;
  group_add: string;
  env: ComponentEnv[];
  ports: PortRow[];
  mounts: MountRow[];
  dependencies: DependencyRow[];
  healthcheck_enabled: boolean;
  healthcheck_disabled: boolean;
  healthcheck_test_mode: string;
  healthcheck_test: string;
  healthcheck_interval: string;
  healthcheck_timeout: string;
  healthcheck_retries: string;
  healthcheck_start_period: string;
  healthcheck_start_interval: string;
  pull_policy: string;
  restart_policy: string;
  resources: {
    limit_cpus: string;
    limit_memory: string;
    reservation_cpus: string;
    reservation_memory: string;
  };
  tmpfs: TmpfsRow[];
  ulimits: UlimitRow[];
  devices: DeviceRow[];
}

export type ComponentFormValidation<T> =
  { valid: true; value: T } | { valid: false; error: ComponentFormError };

export type ComponentFormError =
  | 'nameImage'
  | 'componentName'
  | 'pullPolicy'
  | 'restartPolicy'
  | 'user'
  | 'groupAdd'
  | 'env'
  | 'ports'
  | 'mounts'
  | 'dependencies'
  | 'healthcheck'
  | 'tmpfs'
  | 'ulimits'
  | 'devices';

export interface ComponentBasicFieldErrors {
  name: string;
  image: string;
  pullPolicy: string;
  restartPolicy: string;
}

export interface HealthcheckFieldErrors {
  test_mode: string;
  test: string;
  retries: string;
}

export interface PortFieldErrors {
  protocol: string;
  endpoint_mode: string;
  host_port: string;
  container_port: string;
}

export interface DependencyFieldErrors {
  name: string;
  condition: string;
}

export interface MountFieldErrors {
  source_type: string;
  source: string;
  target: string;
}

export interface TmpfsFieldErrors {
  target: string;
  size_bytes: string;
  mode: string;
}

export interface UlimitFieldErrors {
  name: string;
  soft: string;
  hard: string;
}

export interface DeviceFieldErrors {
  driver: string;
  count: string;
  capabilities: string;
}
