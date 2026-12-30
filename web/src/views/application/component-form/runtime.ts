import type {
  ComponentDeviceRequest,
  ComponentHealthcheck,
  ComponentResources,
  ComponentTmpfs,
  ComponentUlimit,
  VersionComponentDevicesUpdateReq,
  VersionComponentRuntimeUpdateReq,
} from '@/gen/proto/orbit/v1/application/version';
import {
  healthcheckTestModeValues,
  maxTmpfsSizeBytes,
  minTmpfsSizeBytes,
  positiveIntegerPattern,
  tmpfsModePattern,
} from './constants';
import { isInteger, optionalNonNegativeInteger, optionalText } from './primitives';
import type {
  ComponentForm,
  ComponentFormValidation,
  DeviceFieldErrors,
  DeviceRow,
  HealthcheckFieldErrors,
  TmpfsFieldErrors,
  TmpfsRow,
  UlimitFieldErrors,
  UlimitRow,
} from './types';

export function parseDeviceCapabilities(value: string): string[] {
  return value.split(',').map((item) => item.trim());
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
