import type {
  ServiceComponentDetailResp,
  ServiceComponentOverlayUpdateReq,
  ServiceComponentResp,
} from '@/gen/proto/orbit/v1/service/service';
import {
  componentEnvironmentOverlays,
  type ServiceComponentEnvironmentRow,
} from './serviceComponentEnvironment';
import { serviceIdentityDraft, serviceIdentityPayload } from './serviceComponentIdentity';
import {
  componentMountOverlays,
  componentMountRows,
  type ServiceComponentMountRow,
} from './serviceComponentMount';

export type EndpointValues = {
  mode: string;
  bind_address: string;
  listen_port: string;
  entrypoint: string;
  path_prefix: string;
};

export type EndpointField = {
  key: keyof EndpointValues;
  labelKey: string;
};

export type EndpointRow = {
  identity: string;
  protocol: string;
  container_port: number;
  base: EndpointValues;
  value: EndpointValues;
  deleted: boolean;
};

export type EndpointDialogErrors = {
  mode: string;
  listen_port: string;
};

export type ResourceFieldKey =
  'limit_cpus' | 'limit_memory' | 'reservation_cpus' | 'reservation_memory';

export type ResourceField = {
  key: ResourceFieldKey;
  labelKey: string;
  base: string;
  value: string;
};

export type RuntimeFieldKey =
  'entrypoint' | 'command' | 'pull_policy' | 'restart_policy' | 'user' | 'group_add';

export type RuntimeFieldState = {
  base: string;
  value: string;
  overridden: boolean;
};

export type RuntimeOverlayDraft = Record<RuntimeFieldKey, RuntimeFieldState>;

export interface ServiceComponentOverlayDraft {
  runtimeDraft: RuntimeOverlayDraft;
  environmentRows: ServiceComponentEnvironmentRow[];
  mountRows: ServiceComponentMountRow[];
  endpointRows: EndpointRow[];
  resourceDeleted: boolean;
  resourceFields: ResourceField[];
}

export const PULL_POLICY_VALUES = ['always', 'missing', 'never'];
export const RESTART_POLICY_VALUES = ['no', 'on-failure', 'always', 'unless-stopped'];
export const ENDPOINT_VALUE_KEYS: Array<keyof EndpointValues> = [
  'mode',
  'bind_address',
  'listen_port',
  'entrypoint',
  'path_prefix',
];

export function emptyEndpointValues(): EndpointValues {
  return { mode: '', bind_address: '', listen_port: '', entrypoint: '', path_prefix: '' };
}

export function endpointModeValues(protocol: string): string[] {
  return protocol === 'http'
    ? ['internal', 'local', 'host', 'gateway']
    : ['internal', 'local', 'host'];
}

export function endpointRequiresListenPort(mode: string): boolean {
  return mode === 'local' || mode === 'host';
}

export function endpointUsesGateway(protocol: string, mode: string): boolean {
  return protocol === 'http' && mode === 'gateway';
}

export function endpointFields(protocol: string, mode: string): EndpointField[] {
  const fields: EndpointField[] = [
    { key: 'mode', labelKey: 'service.componentDetail.endpointFields.mode' },
  ];
  if (endpointRequiresListenPort(mode)) {
    fields.push(
      { key: 'bind_address', labelKey: 'service.componentDetail.endpointFields.bindAddress' },
      { key: 'listen_port', labelKey: 'service.componentDetail.endpointFields.listenPort' }
    );
  }
  if (endpointUsesGateway(protocol, mode)) {
    fields.push(
      { key: 'entrypoint', labelKey: 'service.componentDetail.endpointFields.entrypoint' },
      { key: 'path_prefix', labelKey: 'service.componentDetail.endpointFields.pathPrefix' }
    );
  }
  return fields;
}

export function normalizeEndpointValues(protocol: string, values: EndpointValues): EndpointValues {
  const next: EndpointValues = { ...values };
  if (!endpointModeValues(protocol).includes(next.mode)) {
    next.mode = 'internal';
  }
  if (!endpointRequiresListenPort(next.mode)) {
    next.bind_address = '';
    next.listen_port = '';
  }
  if (!endpointUsesGateway(protocol, next.mode)) {
    next.entrypoint = '';
    next.path_prefix = '';
  }
  return next;
}

export function validateEndpointValues(
  protocol: string,
  values: EndpointValues
): EndpointDialogErrors {
  const mode = endpointModeValues(protocol).includes(values.mode)
    ? ''
    : 'application.componentDetail.validation.invalidEndpoint';
  const listenPort = values.listen_port;
  const listen_port =
    !endpointRequiresListenPort(values.mode) ||
    (/^\d+$/.test(listenPort) && Number(listenPort) >= 1 && Number(listenPort) <= 65535)
      ? ''
      : 'application.componentDetail.validation.invalidPort';
  return { mode, listen_port };
}

export function endpointHasChanges(row: EndpointRow): boolean {
  return ENDPOINT_VALUE_KEYS.some((key) => row.value[key] !== row.base[key]);
}

export function emptyRuntimeOverlayDraft(): RuntimeOverlayDraft {
  return {
    entrypoint: { base: '', value: '', overridden: false },
    command: { base: '', value: '', overridden: false },
    pull_policy: { base: '', value: '', overridden: false },
    restart_policy: { base: '', value: '', overridden: false },
    user: { base: '', value: '', overridden: false },
    group_add: { base: '', value: '', overridden: false },
  };
}

export function runtimeFieldDiffers(state: RuntimeFieldState): boolean {
  return state.overridden && state.value !== state.base;
}

function overlayByKey<T extends { state: string }>(
  items: T[],
  key: string,
  select: (item: T) => string
) {
  return items.find((item) => select(item) === key);
}

export function buildServiceComponentOverlayDraft(
  value: ServiceComponentDetailResp
): ServiceComponentOverlayDraft {
  if (!value.version_component || !value.service_component) {
    throw new Error('service component detail is incomplete');
  }
  const declaration = value.version_component;
  const component = value.service_component;
  const identity = serviceIdentityDraft(declaration, component);

  const runtimeDraft: RuntimeOverlayDraft = {
    user: identity.user,
    group_add: identity.group_add,
    entrypoint: {
      base: declaration.entrypoint,
      value: component.entrypoint ?? '',
      overridden: component.entrypoint !== undefined,
    },
    command: {
      base: declaration.command,
      value: component.command ?? '',
      overridden: component.command !== undefined,
    },
    pull_policy: {
      base: declaration.pull_policy,
      value: component.pull_policy ?? '',
      overridden: component.pull_policy !== undefined,
    },
    restart_policy: {
      base: declaration.restart_policy ?? '',
      value: component.restart_policy ?? '',
      overridden: component.restart_policy !== undefined,
    },
  };

  const environmentRows: ServiceComponentEnvironmentRow[] = declaration.env.map((item) => {
    const overlay = overlayByKey(component.env, item.key, (candidate) => candidate.key);
    const inheritedValue = item.value;
    return {
      key: item.key,
      base: item.value,
      inheritedValue,
      value: overlay?.value ?? inheritedValue,
      deleted: overlay?.state === 'deleted',
      overridden: overlay?.state === 'override',
    };
  });

  const mountRows = componentMountRows(declaration.mounts, component.mounts);

  const endpointRows: EndpointRow[] = declaration.endpoints.map((item) => {
    const overlay = component.endpoints.find(
      (candidate) =>
        candidate.protocol === item.protocol && candidate.container_port === item.container_port
    );
    const base: EndpointValues = {
      mode: item.mode,
      bind_address: item.bind_address ?? '',
      listen_port: String(item.listen_port ?? ''),
      entrypoint: item.entrypoint ?? '',
      path_prefix: item.path_prefix ?? '',
    };
    return {
      identity: `${item.protocol}${item.container_port}`,
      protocol: item.protocol,
      container_port: item.container_port,
      base,
      value: {
        mode: overlay?.mode ?? base.mode,
        bind_address: overlay?.bind_address ?? base.bind_address,
        listen_port: String(overlay?.listen_port ?? base.listen_port),
        entrypoint: overlay?.entrypoint ?? base.entrypoint,
        path_prefix: overlay?.path_prefix ?? base.path_prefix,
      },
      deleted: overlay?.state === 'deleted',
    };
  });

  const resources = declaration.resources;
  const resourceOverlay = component.resources;
  const resourceDeleted = resourceOverlay?.state === 'deleted';
  const resourceFields: ResourceField[] = resources
    ? [
        {
          key: 'limit_cpus',
          labelKey: 'application.componentDetail.fields.limitCpus',
          base: resources.limit_cpus ?? '',
          value: resourceOverlay?.limit_cpus ?? resources.limit_cpus ?? '',
        },
        {
          key: 'limit_memory',
          labelKey: 'application.componentDetail.fields.limitMemory',
          base: resources.limit_memory ?? '',
          value: resourceOverlay?.limit_memory ?? resources.limit_memory ?? '',
        },
        {
          key: 'reservation_cpus',
          labelKey: 'application.componentDetail.fields.reservationCpus',
          base: resources.reservation_cpus ?? '',
          value: resourceOverlay?.reservation_cpus ?? resources.reservation_cpus ?? '',
        },
        {
          key: 'reservation_memory',
          labelKey: 'application.componentDetail.fields.reservationMemory',
          base: resources.reservation_memory ?? '',
          value: resourceOverlay?.reservation_memory ?? resources.reservation_memory ?? '',
        },
      ]
    : [];

  return {
    runtimeDraft,
    environmentRows,
    mountRows,
    endpointRows,
    resourceDeleted,
    resourceFields,
  };
}

function optional(value: string): string | undefined {
  return value === '' ? undefined : value;
}

function resourceOverride(fields: ResourceField[], key: ResourceFieldKey): string | undefined {
  const field = fields.find((item) => item.key === key);
  if (!field || field.value === field.base) {
    return undefined;
  }
  return optional(field.value);
}

export function buildServiceComponentOverlayPayload(
  draft: ServiceComponentOverlayDraft
): ServiceComponentOverlayUpdateReq {
  return {
    ...serviceIdentityPayload(draft.runtimeDraft.user, draft.runtimeDraft.group_add),
    entrypoint: draft.runtimeDraft.entrypoint.overridden
      ? draft.runtimeDraft.entrypoint.value
      : undefined,
    command: draft.runtimeDraft.command.overridden ? draft.runtimeDraft.command.value : undefined,
    pull_policy: draft.runtimeDraft.pull_policy.overridden
      ? optional(draft.runtimeDraft.pull_policy.value)
      : undefined,
    restart_policy: draft.runtimeDraft.restart_policy.overridden
      ? optional(draft.runtimeDraft.restart_policy.value)
      : undefined,
    env: componentEnvironmentOverlays(draft.environmentRows),
    mounts: componentMountOverlays(draft.mountRows),
    resources:
      draft.resourceFields.length === 0
        ? undefined
        : draft.resourceDeleted
          ? { state: 'deleted' }
          : {
              state: 'override',
              limit_cpus: resourceOverride(draft.resourceFields, 'limit_cpus'),
              limit_memory: resourceOverride(draft.resourceFields, 'limit_memory'),
              reservation_cpus: resourceOverride(draft.resourceFields, 'reservation_cpus'),
              reservation_memory: resourceOverride(draft.resourceFields, 'reservation_memory'),
            },
    endpoints: draft.endpointRows.map((row) => {
      if (row.deleted) {
        return { protocol: row.protocol, container_port: row.container_port, state: 'deleted' };
      }
      const requiresListenPort = endpointRequiresListenPort(row.value.mode);
      const usesGateway = endpointUsesGateway(row.protocol, row.value.mode);
      return {
        protocol: row.protocol,
        container_port: row.container_port,
        state: 'override',
        mode: row.value.mode,
        bind_address: requiresListenPort ? optional(row.value.bind_address) : undefined,
        listen_port:
          requiresListenPort && row.value.listen_port !== ''
            ? Number(row.value.listen_port)
            : undefined,
        entrypoint: usesGateway ? optional(row.value.entrypoint) : undefined,
        path_prefix: usesGateway ? optional(row.value.path_prefix) : undefined,
      };
    }),
  };
}

export function buildServiceComponentEnvironmentPayload(
  component: ServiceComponentResp,
  environmentRows: ServiceComponentEnvironmentRow[]
): ServiceComponentOverlayUpdateReq {
  return {
    entrypoint: component.entrypoint,
    command: component.command,
    pull_policy: component.pull_policy,
    restart_policy: component.restart_policy,
    user: component.user,
    group_add: component.group_add,
    env: componentEnvironmentOverlays(environmentRows),
    mounts: component.mounts,
    resources: component.resources,
    endpoints: component.endpoints,
  };
}
