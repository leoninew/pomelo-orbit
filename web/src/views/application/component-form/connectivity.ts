import type {
  ComponentEndpoint,
  VersionComponentDependenciesUpdateReq,
  VersionComponentEndpointsUpdateReq,
} from '@/gen/proto/orbit/v1/application/version';
import {
  endpointModeValues,
  endpointProtocolValues,
  endpointRequiresListenPort,
  endpointUsesGateway,
} from './constants';
import { isValidPortNumber, optionalText } from './primitives';
import type {
  ComponentForm,
  ComponentFormValidation,
  DependencyFieldErrors,
  DependencyRow,
  PortFieldErrors,
  PortRow,
} from './types';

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

export function componentEndpointsRequestFromForm(
  form: Pick<ComponentForm, 'ports'>
): ComponentFormValidation<VersionComponentEndpointsUpdateReq> {
  const endpoints = buildPorts(form.ports);
  if (endpoints === null) {
    return { valid: false, error: 'ports' };
  }
  return { valid: true, value: { endpoints } };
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
