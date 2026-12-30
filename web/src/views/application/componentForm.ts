import type {
  ComponentDeviceRequest,
  ComponentEndpoint,
  ComponentEnv,
  ComponentHealthcheck,
  ComponentMount,
  ComponentResources,
  ComponentTmpfs,
  ComponentUlimit,
  VersionComponentBasicUpdateReq,
  VersionComponentCreateReq,
  VersionComponentDependenciesUpdateReq,
  VersionComponentDevicesUpdateReq,
  VersionComponentEndpointsUpdateReq,
  VersionComponentIdentityUpdateReq,
  VersionComponentMountsUpdateReq,
  VersionComponentResp,
  VersionComponentRuntimeUpdateReq,
} from '@/gen/proto/orbit/v1/application/version';
import { parseGroupAdd, validComponentUser } from '@/utils/componentIdentity';

export const endpointProtocolValues = ['http', 'tcp', 'udp'];
export const componentPullPolicyValues = ['always', 'missing', 'never'];
export const componentRestartPolicyValues = ['no', 'on-failure', 'always', 'unless-stopped'];
export const mountSourceTypeValues = ['directory', 'file', 'named_volume', 'controlled_file'];
export const dependencyConditionValues = [
  'service_started',
  'service_healthy',
  'service_completed_successfully',
];
export const healthcheckTestModeValues = ['CMD', 'CMD-SHELL'];
export const ulimitNameValues = ['memlock', 'nofile'];

const componentNamePattern = /^[a-z][a-z0-9-]*$/;
const controlledFileModePattern = /^0[0-7]{3}$/;
const tmpfsModePattern = /^[0-7]{3,4}$/;
const positiveIntegerPattern = /^[1-9]\d*$/;
const minTmpfsSizeBytes = 1048576;
const maxTmpfsSizeBytes = 8589934592;

export function endpointModeValues(protocol?: string): string[] {
  return protocol === 'http'
    ? ['internal', 'local', 'host', 'gateway']
    : ['internal', 'local', 'host'];
}

export function endpointRequiresListenPort(mode?: string): boolean {
  return mode === 'local' || mode === 'host';
}

export function endpointUsesGateway(protocol?: string, mode?: string): boolean {
  return protocol === 'http' && mode === 'gateway';
}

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

function inputText(value: string | undefined): string {
  return value === undefined ? '' : value;
}

export function emptyPortRow(): PortRow {
  return {
    protocol: 'http',
    host_port: '',
    container_port: '',
    mode: 'internal',
    bind_address: '',
    entrypoint: '',
    path_prefix: '',
  };
}

export function emptyMountRow(): MountRow {
  return {
    source_type: '',
    source: '',
    target: '',
    read_only: false,
    source_is_host_path: false,
    shared: false,
    content: '',
    mode: '',
    ignore_if_exists: false,
  };
}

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

function isInteger(value: string): boolean {
  return /^-?\d+$/.test(value) && Number.isSafeInteger(Number(value));
}

function isValidPortNumber(value: string): boolean {
  if (!isInteger(value)) {
    return false;
  }
  const port = Number(value);
  return port >= 1 && port <= 65535;
}

function optionalText(value: string): string | undefined {
  return value === '' ? undefined : value;
}

function optionalNonNegativeInteger(value: string): number | undefined | null {
  if (value === '') {
    return undefined;
  }
  if (!isInteger(value) || Number(value) < 0) {
    return null;
  }
  return Number(value);
}

export function isAbsoluteMountSource(source: string): boolean {
  return source.startsWith('/') || /^[A-Za-z]:\//.test(source);
}

export function isExplicitMountSource(source: string): boolean {
  if (isAbsoluteMountSource(source)) {
    return true;
  }
  return source.startsWith('./') && !source.includes('\\') && !source.split('/').includes('..');
}

export function parseDeviceCapabilities(value: string): string[] {
  return value.split(',').map((item) => item.trim());
}

export function validateComponentBasicFields(
  form: Pick<ComponentForm, 'name' | 'image' | 'pull_policy' | 'restart_policy'>
): ComponentBasicFieldErrors {
  const name = form.name.trim();
  const image = form.image.trim();
  return {
    name: !name
      ? 'application.componentDetail.validation.componentNameRequired'
      : componentNamePattern.test(name)
        ? ''
        : 'application.componentDetail.validation.componentName',
    image: image ? '' : 'application.componentDetail.validation.imageRequired',
    pullPolicy: componentPullPolicyValues.includes(form.pull_policy)
      ? ''
      : 'application.componentDetail.validation.pullPolicy',
    restartPolicy: componentRestartPolicyValues.includes(form.restart_policy)
      ? ''
      : 'application.componentDetail.validation.restartPolicy',
  };
}

export function validateHealthcheckFields(
  form: Pick<
    ComponentForm,
    'healthcheck_disabled' | 'healthcheck_test_mode' | 'healthcheck_test' | 'healthcheck_retries'
  >
): HealthcheckFieldErrors {
  if (form.healthcheck_disabled) {
    return { test_mode: '', test: '', retries: '' };
  }
  const invalidKey = 'application.componentDetail.validation.healthcheckTest';
  return {
    test_mode: healthcheckTestModeValues.includes(form.healthcheck_test_mode) ? '' : invalidKey,
    test: form.healthcheck_test.trim() ? '' : invalidKey,
    retries: optionalNonNegativeInteger(form.healthcheck_retries) === null ? invalidKey : '',
  };
}

export function validatePortRow(row: PortRow): PortFieldErrors {
  const protocol = row.protocol || 'tcp';
  const mode = row.mode || 'host';
  const needsListenPort = endpointRequiresListenPort(mode);
  const invalidEndpointKey = 'application.componentDetail.validation.invalidEndpoint';
  const invalidPortKey = 'application.componentDetail.validation.invalidPort';
  return {
    protocol:
      endpointProtocolValues.includes(protocol) && !(mode === 'gateway' && protocol !== 'http')
        ? ''
        : invalidEndpointKey,
    endpoint_mode: endpointModeValues(protocol).includes(mode) ? '' : invalidEndpointKey,
    host_port:
      (!needsListenPort && row.host_port === '') || isValidPortNumber(row.host_port)
        ? ''
        : invalidPortKey,
    container_port: isValidPortNumber(row.container_port) ? '' : invalidPortKey,
  };
}

export function validateDependencyRow(row: DependencyRow): DependencyFieldErrors {
  return {
    name: row.name ? '' : 'application.componentDetail.validation.rowIncomplete',
    condition: row.condition ? '' : 'application.componentDetail.validation.rowIncomplete',
  };
}

export function validateMountRow(row: MountRow): MountFieldErrors {
  const invalidMountKey = 'application.componentDetail.validation.rowIncomplete';
  const sourceTypeError = mountSourceTypeValues.includes(row.source_type) ? '' : invalidMountKey;
  const source = row.source.trim();
  let sourceError = source ? '' : invalidMountKey;
  if (
    source &&
    ['directory', 'file', 'controlled_file'].includes(row.source_type) &&
    (!isExplicitMountSource(source) || (row.source_is_host_path && !isAbsoluteMountSource(source)))
  ) {
    sourceError = invalidMountKey;
  }
  if (row.shared && (row.source_type !== 'directory' || !isAbsoluteMountSource(source))) {
    sourceError = 'application.componentDetail.validation.sharedSource';
  }
  return {
    source_type: sourceTypeError,
    source: sourceError,
    target: row.target.trim() ? '' : invalidMountKey,
  };
}

export function isValidControlledFileMode(mode: string): boolean {
  return controlledFileModePattern.test(mode);
}

export function validateTmpfsRow(row: TmpfsRow): TmpfsFieldErrors {
  const invalidKey = 'application.componentDetail.validation.invalidTmpfs';
  const validSize =
    isInteger(row.size_bytes) &&
    Number(row.size_bytes) >= minTmpfsSizeBytes &&
    Number(row.size_bytes) <= maxTmpfsSizeBytes;
  return {
    target: row.target.trim() ? '' : invalidKey,
    size_bytes: validSize ? '' : invalidKey,
    mode: tmpfsModePattern.test(row.mode) ? '' : invalidKey,
  };
}

export function validateUlimitRow(row: UlimitRow): UlimitFieldErrors {
  const invalidKey = 'application.componentDetail.validation.invalidUlimit';
  return {
    name: row.name ? '' : invalidKey,
    soft: isInteger(row.soft) ? '' : invalidKey,
    hard: isInteger(row.hard) ? '' : invalidKey,
  };
}

export function validateDeviceRow(
  driver: string,
  count: string,
  capabilitiesInput: string
): DeviceFieldErrors {
  const invalidKey = 'application.componentDetail.validation.invalidDevice';
  const capabilities = parseDeviceCapabilities(capabilitiesInput);
  return {
    driver: driver !== '' && !/\s/.test(driver) ? '' : invalidKey,
    count: count === 'all' || positiveIntegerPattern.test(count) ? '' : invalidKey,
    capabilities:
      capabilities.length > 0 &&
      capabilities.every((item) => item !== '' && !/\s/.test(item)) &&
      new Set(capabilities).size === capabilities.length &&
      (driver !== 'nvidia' || capabilities.includes('gpu'))
        ? ''
        : invalidKey,
  };
}

export function componentFormErrorMessage(
  t: (key: string, params?: Record<string, unknown>) => string,
  error: ComponentFormError
): string {
  switch (error) {
    case 'user':
    case 'groupAdd':
    case 'nameImage':
    case 'componentName':
    case 'pullPolicy':
    case 'restartPolicy':
      return t(`application.componentDetail.validation.${error}`);
    case 'ports':
      return t('application.componentDetail.validation.invalidPort');
    case 'tmpfs':
      return t('application.componentDetail.validation.invalidTmpfs');
    case 'ulimits':
      return t('application.componentDetail.validation.invalidUlimit');
    case 'devices':
      return t('application.componentDetail.validation.invalidDevice');
    case 'healthcheck':
      return t('application.componentDetail.validation.healthcheckTest');
    case 'dependencies':
      return t('application.componentDetail.validation.rowIncomplete', {
        section: t('application.componentDetail.fields.dependency'),
      });
    default: {
      const section = t(`application.componentDetail.sections.${error}`);
      return t('application.componentDetail.validation.rowIncomplete', { section });
    }
  }
}

function buildHealthcheck(form: ComponentForm): ComponentHealthcheck | undefined | null {
  if (!form.healthcheck_enabled) {
    return undefined;
  }
  const errors = validateHealthcheckFields(form);
  if (errors.test_mode || errors.test || errors.retries) {
    return null;
  }
  const retries = form.healthcheck_disabled
    ? optionalNonNegativeInteger(form.healthcheck_retries)
    : optionalNonNegativeInteger(form.healthcheck_retries);
  if (retries === null) {
    return null;
  }
  return {
    test_mode: form.healthcheck_test_mode,
    test: form.healthcheck_test,
    interval: optionalText(form.healthcheck_interval),
    timeout: optionalText(form.healthcheck_timeout),
    retries,
    start_period: optionalText(form.healthcheck_start_period),
    start_interval: optionalText(form.healthcheck_start_interval),
    disabled: form.healthcheck_disabled,
  };
}

function buildResources(resourceForm: ComponentForm['resources']): ComponentResources | undefined {
  const resources: ComponentResources = {
    limit_cpus: optionalText(resourceForm.limit_cpus),
    limit_memory: optionalText(resourceForm.limit_memory),
    reservation_cpus: optionalText(resourceForm.reservation_cpus),
    reservation_memory: optionalText(resourceForm.reservation_memory),
  };
  return Object.values(resources).some((value) => value !== undefined) ? resources : undefined;
}

function buildPorts(rows: PortRow[]): ComponentEndpoint[] | null {
  const endpoints: ComponentEndpoint[] = [];
  for (const row of rows) {
    const errors = validatePortRow(row);
    if (errors.protocol || errors.endpoint_mode || errors.host_port || errors.container_port) {
      return null;
    }
    const protocol = row.protocol || 'tcp';
    const mode = row.mode || 'host';
    const requiresListenPort = endpointRequiresListenPort(mode);
    const containerPort = Number(row.container_port);
    const hostPort = row.host_port === '' ? undefined : Number(row.host_port);
    endpoints.push({
      protocol,
      container_port: containerPort,
      mode,
      listen_port: requiresListenPort ? hostPort : undefined,
      bind_address: requiresListenPort ? optionalText(row.bind_address ?? '') : undefined,
      entrypoint: endpointUsesGateway(protocol, mode)
        ? optionalText(row.entrypoint ?? '')
        : undefined,
      path_prefix: endpointUsesGateway(protocol, mode)
        ? optionalText(row.path_prefix ?? '')
        : undefined,
    });
  }
  return endpoints;
}

function buildMounts(rows: MountRow[]): ComponentMount[] | null {
  const mounts: ComponentMount[] = [];
  for (const row of rows) {
    const source = row.source.trim();
    const target = row.target.trim();
    const errors = validateMountRow(row);
    if (errors.source_type || errors.source || errors.target) {
      return null;
    }
    const contentOptionsAllowed = row.source_type === 'controlled_file';
    if (contentOptionsAllowed && row.read_only) {
      return null;
    }
    if (!contentOptionsAllowed && (row.content !== '' || row.mode !== '' || row.ignore_if_exists)) {
      return null;
    }
    if (row.source_is_host_path && row.source_type !== 'directory' && row.source_type !== 'file') {
      return null;
    }
    if (contentOptionsAllowed && !isValidControlledFileMode(row.mode)) {
      return null;
    }
    mounts.push({
      source_type: row.source_type,
      source,
      target,
      read_only: row.read_only,
      source_is_host_path: row.source_is_host_path,
      shared: row.shared,
      content: optionalText(row.content),
      mode: row.mode,
      ignore_if_exists: row.ignore_if_exists,
    });
  }
  return mounts;
}

function buildTmpfs(rows: TmpfsRow[]): ComponentTmpfs[] | null {
  const tmpfs: ComponentTmpfs[] = [];
  for (const row of rows) {
    const errors = validateTmpfsRow(row);
    if (errors.target || errors.size_bytes || errors.mode) {
      return null;
    }
    tmpfs.push({
      target: row.target.trim(),
      size_bytes: Number(row.size_bytes),
      mode: row.mode,
    });
  }
  return tmpfs;
}

function buildUlimits(rows: UlimitRow[]): ComponentUlimit[] | null {
  const ulimits: ComponentUlimit[] = [];
  for (const row of rows) {
    const errors = validateUlimitRow(row);
    if (errors.name || errors.soft || errors.hard) {
      return null;
    }
    ulimits.push({ name: row.name, soft: Number(row.soft), hard: Number(row.hard) });
  }
  return ulimits;
}

function buildDevices(rows: DeviceRow[]): ComponentDeviceRequest[] | null {
  const devices: ComponentDeviceRequest[] = [];
  for (const row of rows) {
    if (
      row.driver === '' ||
      /\s/.test(row.driver) ||
      (row.count !== 'all' && !positiveIntegerPattern.test(row.count)) ||
      row.capabilities.length === 0 ||
      row.capabilities.some((capability) => capability === '' || /\s/.test(capability)) ||
      new Set(row.capabilities).size !== row.capabilities.length ||
      (row.driver === 'nvidia' && !row.capabilities.includes('gpu'))
    ) {
      return null;
    }
    devices.push({
      driver: row.driver,
      count: row.count,
      capabilities: [...row.capabilities],
    });
  }
  return devices;
}

export function componentResourcesRequestFromForm(
  resources: ComponentForm['resources']
): ComponentResources | undefined {
  return buildResources(resources);
}

export function componentTmpfsRequestFromForm(
  tmpfsRows: TmpfsRow[]
): ComponentFormValidation<ComponentTmpfs[]> {
  const tmpfs = buildTmpfs(tmpfsRows);
  if (tmpfs === null) {
    return { valid: false, error: 'tmpfs' };
  }
  return { valid: true, value: tmpfs };
}

export function componentUlimitsRequestFromForm(
  ulimitRows: UlimitRow[]
): ComponentFormValidation<ComponentUlimit[]> {
  const ulimits = buildUlimits(ulimitRows);
  if (ulimits === null) {
    return { valid: false, error: 'ulimits' };
  }
  return { valid: true, value: ulimits };
}

export function componentDevicesRequestFromForm(
  deviceRows: DeviceRow[]
): ComponentFormValidation<VersionComponentDevicesUpdateReq> {
  const devices = buildDevices(deviceRows);
  if (devices === null) {
    return { valid: false, error: 'devices' };
  }
  return { valid: true, value: { devices } };
}

export function componentBasicRequestFromForm(
  form: Pick<
    ComponentForm,
    | 'name'
    | 'image'
    | 'artifact_registry_id'
    | 'artifact_id'
    | 'entrypoint'
    | 'command'
    | 'pull_policy'
    | 'restart_policy'
  >
): ComponentFormValidation<VersionComponentBasicUpdateReq> {
  const name = form.name.trim();
  const image = form.image.trim();
  if (name === '' || image === '') {
    return { valid: false, error: 'nameImage' };
  }
  if (!componentNamePattern.test(name)) {
    return { valid: false, error: 'componentName' };
  }
  if (!componentPullPolicyValues.includes(form.pull_policy)) {
    return { valid: false, error: 'pullPolicy' };
  }
  if (!componentRestartPolicyValues.includes(form.restart_policy)) {
    return { valid: false, error: 'restartPolicy' };
  }
  return {
    valid: true,
    value: {
      name,
      image,
      entrypoint: form.entrypoint,
      command: form.command,
      pull_policy: form.pull_policy,
      restart_policy: form.restart_policy,
      artifact_registry_id: form.artifact_registry_id.trim(),
      artifact_id: form.artifact_id.trim(),
    },
  };
}

export function componentIdentityRequestFromForm(
  form: Pick<ComponentForm, 'user' | 'group_add'>
): ComponentFormValidation<VersionComponentIdentityUpdateReq> {
  if (!validComponentUser(form.user)) {
    return { valid: false, error: 'user' };
  }
  const groupAdd = parseGroupAdd(form.group_add);
  if (groupAdd === null) {
    return { valid: false, error: 'groupAdd' };
  }
  return { valid: true, value: { user: optionalText(form.user), group_add: groupAdd } };
}

export function componentCreateRequestFromForm(
  form: Pick<
    ComponentForm,
    | 'name'
    | 'image'
    | 'artifact_registry_id'
    | 'artifact_id'
    | 'entrypoint'
    | 'command'
    | 'pull_policy'
    | 'restart_policy'
    | 'user'
    | 'group_add'
  >
): ComponentFormValidation<VersionComponentCreateReq> {
  const basic = componentBasicRequestFromForm(form);
  if (!basic.valid) {
    return basic;
  }
  const identity = componentIdentityRequestFromForm(form);
  if (!identity.valid) {
    return identity;
  }
  return {
    valid: true,
    value: {
      ...basic.value,
      ...identity.value,
      artifact_registry_id: basic.value.artifact_registry_id || undefined,
      artifact_id: basic.value.artifact_id || undefined,
    },
  };
}

export function componentRuntimeRequestFromForm(
  form: ComponentForm
): ComponentFormValidation<VersionComponentRuntimeUpdateReq> {
  const healthcheck = buildHealthcheck(form);
  if (healthcheck === null) {
    return { valid: false, error: 'healthcheck' };
  }
  return {
    valid: true,
    value: {
      healthcheck,
    },
  };
}

export function componentEndpointsRequestFromForm(
  form: Pick<ComponentForm, 'ports'>
): ComponentFormValidation<VersionComponentEndpointsUpdateReq> {
  const endpoints = buildPorts(form.ports);
  if (endpoints === null) {
    return { valid: false, error: 'ports' };
  }
  return { valid: true, value: { endpoints } };
}

export function componentMountsRequestFromForm(
  form: Pick<ComponentForm, 'mounts'>
): ComponentFormValidation<VersionComponentMountsUpdateReq> {
  const mounts = buildMounts(form.mounts);
  if (mounts === null) {
    return { valid: false, error: 'mounts' };
  }
  return { valid: true, value: { mounts } };
}

export function componentDependenciesRequestFromForm(
  form: Pick<ComponentForm, 'dependencies'>
): ComponentFormValidation<VersionComponentDependenciesUpdateReq> {
  if (form.dependencies.some((item) => item.name === '' || item.condition === '')) {
    return { valid: false, error: 'dependencies' };
  }
  return {
    valid: true,
    value: {
      dependencies: form.dependencies.map((item) => ({
        name: item.name,
        condition: item.condition,
      })),
    },
  };
}
