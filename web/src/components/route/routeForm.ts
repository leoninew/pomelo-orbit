import type { BadgeTone } from '@/components/ui/AppBadge.vue';
import type { RouteCreateReq, RouteResp, RouteUpdateReq } from '@/gen/proto/orbit/v1/route/route';
import { isValidRouteCode } from '@/components/route/routeDomain';

export type RouteProtocol = 'http' | 'tcp';
export type RouteHttpsMode = 'http' | 'letsencrypt_http' | 'letsencrypt_dns' | 'mkcert' | 'manual';

export interface RouteAcmeCapabilities {
  http01_available: boolean;
  dns01_available: boolean;
  acme_challenge_hint: string;
}

export interface RouteFormState {
  name: string;
  protocol: RouteProtocol;
  domain: string;
  path_prefix: string;
  strip_prefix: boolean;
  target_url: string;
  custom_target: boolean;
  enabled: boolean;
  listen_port: number | undefined;
  service_id: string;
  component_name: string;
  endpoint_protocol: string;
  endpoint_container_port: number | undefined;
  https_mode: RouteHttpsMode;
  pem_content: string;
  regenerate_cert: boolean;
}

export type RouteFormErrorKey =
  | 'name'
  | 'domain'
  | 'target_url'
  | 'listen_port'
  | 'service_id'
  | 'component_name'
  | 'endpoint_protocol'
  | 'endpoint_container_port'
  | 'https_mode'
  | 'pem_content';

export type RouteFormErrors = Record<RouteFormErrorKey, string>;

export type RouteValidationErrorCode =
  | 'nameInvalid'
  | 'domainRequired'
  | 'targetUrlInvalid'
  | 'managedTargetRequired'
  | 'listenPortInvalid'
  | 'serviceIdRequired'
  | 'componentNameRequired'
  | 'endpointNameRequired'
  | 'httpsModeAcmeUnavailable'
  | 'httpsModePublicDomainRequired'
  | 'pemRequired';

const targetUrlPattern = /^https?:\/\/[a-zA-Z0-9.-]+(?::\d+)?$/;

export function emptyRouteFormState(): RouteFormState {
  return {
    name: '',
    protocol: 'http',
    domain: '',
    path_prefix: '/',
    strip_prefix: false,
    target_url: '',
    custom_target: false,
    enabled: true,
    listen_port: undefined,
    service_id: '',
    component_name: '',
    endpoint_protocol: '',
    endpoint_container_port: undefined,
    https_mode: 'http',
    pem_content: '',
    regenerate_cert: false,
  };
}

export function emptyRouteFormErrors(): RouteFormErrors {
  return {
    name: '',
    domain: '',
    target_url: '',
    listen_port: '',
    service_id: '',
    component_name: '',
    endpoint_protocol: '',
    endpoint_container_port: '',
    https_mode: '',
    pem_content: '',
  };
}

export function deriveRouteHttpsMode(
  route?: Pick<RouteResp, 'protocol' | 'https_enabled' | 'cert_type' | 'acme_challenge'>
): RouteHttpsMode {
  if (!route || route.protocol !== 'http' || !route.https_enabled) {
    return 'http';
  }
  if (route.cert_type === 'letsencrypt') {
    return route.acme_challenge === 'dns' ? 'letsencrypt_dns' : 'letsencrypt_http';
  }
  if (route.cert_type === 'mkcert') {
    return 'mkcert';
  }
  return 'manual';
}

export function canStripRoutePrefix(protocol: RouteProtocol, pathPrefix: string): boolean {
  if (protocol !== 'http') {
    return false;
  }
  return (pathPrefix.trim() || '/') !== '/';
}

export function routeFormStateFromRoute(route: RouteResp): RouteFormState {
  const protocol: RouteProtocol = route.protocol === 'tcp' ? 'tcp' : 'http';
  const pathPrefix = protocol === 'http' ? route.path_prefix || '/' : '';
  return {
    name: route.name,
    protocol,
    domain: route.domain,
    path_prefix: pathPrefix,
    strip_prefix: canStripRoutePrefix(protocol, pathPrefix) ? route.strip_prefix : false,
    target_url: route.target_url,
    custom_target: protocol === 'http' && !route.service_id,
    enabled: route.enabled,
    listen_port: route.listen_port,
    service_id: route.service_id ?? '',
    component_name: route.component_name ?? '',
    endpoint_protocol: route.endpoint_protocol ?? '',
    endpoint_container_port: route.endpoint_container_port,
    https_mode: deriveRouteHttpsMode(route),
    pem_content: '',
    regenerate_cert: false,
  };
}

export function isValidListenPort(port: number | undefined): boolean {
  return port !== undefined && Number.isInteger(port) && port >= 1 && port <= 65535;
}

export function canUseLetsEncryptDomain(domain: string): boolean {
  const normalized = domain.trim().toLowerCase().replace(/\.+$/, '');
  if (!normalized || !normalized.includes('.')) {
    return false;
  }
  if (
    normalized === 'localhost' ||
    normalized.endsWith('.localhost') ||
    normalized.endsWith('.local') ||
    normalized === 'lvh.me' ||
    normalized.endsWith('.lvh.me') ||
    /^\d+\.\d+\.\d+\.\d+$/.test(normalized) ||
    normalized.includes(':')
  ) {
    return false;
  }
  return true;
}

export function validateRouteFormState(
  form: RouteFormState,
  options: {
    isEdit: boolean;
    originalHttpsMode: RouteHttpsMode;
    acme: RouteAcmeCapabilities;
  }
): Partial<Record<RouteFormErrorKey, RouteValidationErrorCode>> {
  const errors: Partial<Record<RouteFormErrorKey, RouteValidationErrorCode>> = {};

  if (!isValidRouteCode(form.name)) {
    errors.name = 'nameInvalid';
  }
  if (!form.domain.trim()) {
    errors.domain = 'domainRequired';
  }

  if (form.protocol === 'http') {
    if (form.custom_target) {
      if (!targetUrlPattern.test(form.target_url.trim())) {
        errors.target_url = 'targetUrlInvalid';
      }
    } else {
      if (!form.service_id.trim()) {
        errors.service_id = 'managedTargetRequired';
      }
      if (!form.component_name.trim()) {
        errors.component_name = 'managedTargetRequired';
      }
      if (!form.endpoint_protocol.trim()) {
        errors.endpoint_protocol = 'managedTargetRequired';
      }
      if (!isValidListenPort(form.endpoint_container_port)) {
        errors.endpoint_container_port = 'managedTargetRequired';
      }
    }

    if (form.https_mode === 'letsencrypt_http') {
      if (!options.acme.http01_available) {
        errors.https_mode = 'httpsModeAcmeUnavailable';
      } else if (form.domain.trim() && !canUseLetsEncryptDomain(form.domain)) {
        errors.https_mode = 'httpsModePublicDomainRequired';
      }
    } else if (form.https_mode === 'letsencrypt_dns') {
      if (!options.acme.dns01_available) {
        errors.https_mode = 'httpsModeAcmeUnavailable';
      } else if (form.domain.trim() && !canUseLetsEncryptDomain(form.domain)) {
        errors.https_mode = 'httpsModePublicDomainRequired';
      }
    } else if (form.https_mode === 'manual') {
      const hasExistingManual = options.isEdit && options.originalHttpsMode === 'manual';
      if (!hasExistingManual && !form.pem_content.trim()) {
        errors.pem_content = 'pemRequired';
      }
    }
  } else {
    if (!isValidListenPort(form.listen_port)) {
      errors.listen_port = 'listenPortInvalid';
    }
    if (!form.service_id.trim()) {
      errors.service_id = 'serviceIdRequired';
    }
    if (!form.component_name.trim()) {
      errors.component_name = 'componentNameRequired';
    }
    if (!form.endpoint_protocol.trim()) {
      errors.endpoint_protocol = 'endpointNameRequired';
    }
    if (!isValidListenPort(form.endpoint_container_port)) {
      errors.endpoint_container_port = 'endpointNameRequired';
    }
  }

  return errors;
}

export function buildRouteCreatePayload(form: RouteFormState): RouteCreateReq {
  const isHttp = form.protocol === 'http';
  const usesManagedTarget = !isHttp || !form.custom_target;
  const pathPrefix = isHttp ? form.path_prefix.trim() || '/' : '';
  return {
    name: form.name.trim(),
    protocol: form.protocol,
    domain: form.domain.trim(),
    path_prefix: pathPrefix,
    strip_prefix: canStripRoutePrefix(form.protocol, pathPrefix) ? form.strip_prefix : false,
    target_url: isHttp && form.custom_target ? form.target_url.trim() : '',
    listen_port: form.protocol === 'tcp' ? form.listen_port : undefined,
    service_id: usesManagedTarget ? form.service_id.trim() : '',
    component_name: usesManagedTarget ? form.component_name.trim() : '',
    endpoint_protocol: usesManagedTarget ? form.endpoint_protocol.trim() : '',
    endpoint_container_port: usesManagedTarget ? form.endpoint_container_port : undefined,
    enabled: form.enabled,
    https_mode: isHttp ? form.https_mode : 'http',
    pem_content:
      isHttp && form.https_mode === 'manual' && form.pem_content.trim()
        ? form.pem_content
        : undefined,
  };
}

export function buildRouteUpdatePayload(
  form: RouteFormState,
  original: { domain: string; httpsMode: RouteHttpsMode }
): RouteUpdateReq {
  const base = buildRouteCreatePayload(form);
  const canRegenerateMkcert =
    form.protocol === 'http' &&
    form.https_mode === 'mkcert' &&
    original.httpsMode === 'mkcert' &&
    form.domain.trim() === original.domain.trim() &&
    form.regenerate_cert;
  return {
    ...base,
    regenerate_cert: canRegenerateMkcert ? true : undefined,
  };
}

export function routeCertificateLabel(
  route: Pick<RouteResp, 'protocol' | 'https_enabled' | 'cert_type' | 'acme_challenge'>
): string {
  if (route.protocol === 'tcp') {
    return 'TCP';
  }
  if (!route.https_enabled) {
    return 'HTTP';
  }
  if (route.cert_type === 'letsencrypt') {
    return `HTTPS · Let's Encrypt · ${route.acme_challenge === 'dns' ? 'DNS-01' : 'HTTP-01'}`;
  }
  return route.cert_type === 'mkcert' ? 'HTTPS · mkcert' : 'HTTPS · PEM';
}

export function routeSyncStatusTone(syncStatus: string): BadgeTone {
  switch (syncStatus) {
    case 'synced':
      return 'success';
    case 'pending':
      return 'warning';
    default:
      return 'default';
  }
}

export function routeSyncStatusKey(syncStatus: string): string {
  switch (syncStatus) {
    case 'synced':
      return 'route.syncState.synced';
    case 'pending':
      return 'route.syncState.pending';
    default:
      return 'route.syncState.not_synced';
  }
}
