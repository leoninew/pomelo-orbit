import type { GatewayResp, GatewayUpdateReq } from '@/gen/proto/orbit/v1/gateway/gateway';
import type {
  ProjectInitializationDefaults,
  ProjectInitializationGatewayReq,
} from '@/gen/proto/orbit/v1/project_initialization/project_initialization';

export type GatewayConfigFormMode = 'initialize' | 'edit';
export type GatewayAcmeProfile = '' | 'http' | 'dns' | 'http-dns';
export type GatewayConfigSection =
  'basicInfo' | 'traefikApi' | 'ingressDefaults' | 'routeCertificates';

export interface GatewaySelectOption {
  value: string;
  label: string;
}

export interface GatewayConfigForm {
  name: string;
  code: string;
  rest_api_url: string;
  rest_api_host_url: string;
  rest_ready_timeout_seconds: string;
  internal_domain: string;
  external_domain: string;
  initial_component_image: string;
  default_entrypoint: string;
  tls_mode: string;
  acme_profile: GatewayAcmeProfile;
  acme_email: string;
  dns_api_token: string;
}

export type GatewayConfigFormErrors = Record<string, string>;

export const NO_ACME_PROFILE_VALUE = '__acme_disabled__';

export const GATEWAY_ENTRYPOINT_OPTIONS: GatewaySelectOption[] = [
  { value: 'web', label: 'web' },
  { value: 'websecure', label: 'websecure' },
];

export const GATEWAY_TLS_MODE_OPTIONS: GatewaySelectOption[] = [
  { value: 'none', label: 'none' },
  { value: 'tls', label: 'tls' },
  { value: 'letsencrypt', label: 'letsencrypt' },
];

export const GATEWAY_CONFIG_SECTION_FIELDS: Record<
  GatewayConfigSection,
  (keyof GatewayConfigForm)[]
> = {
  basicInfo: ['name', 'internal_domain', 'external_domain'],
  traefikApi: ['rest_api_url', 'rest_api_host_url', 'rest_ready_timeout_seconds'],
  ingressDefaults: ['default_entrypoint', 'tls_mode'],
  routeCertificates: ['acme_profile', 'acme_email', 'dns_api_token'],
};

export function emptyGatewayConfigForm(): GatewayConfigForm {
  return {
    name: '',
    code: '',
    rest_api_url: '',
    rest_api_host_url: '',
    rest_ready_timeout_seconds: '20',
    internal_domain: '',
    external_domain: '',
    initial_component_image: '',
    default_entrypoint: 'web',
    tls_mode: 'none',
    acme_profile: '',
    acme_email: '',
    dns_api_token: '',
  };
}

export function normalizeGatewayAcmeProfile(value: string): GatewayAcmeProfile {
  if (value === NO_ACME_PROFILE_VALUE) {
    return '';
  }
  return isGatewayAcmeProfile(value) ? value : '';
}

export function acmeProfileSelectValue(profile: string): string {
  return normalizeGatewayAcmeProfile(profile) || NO_ACME_PROFILE_VALUE;
}

export function acmeProfileLabelKey(profile: string): string {
  switch (profile) {
    case 'http':
      return 'gateway.acmeProfiles.http';
    case 'dns':
      return 'gateway.acmeProfiles.dns';
    case 'http-dns':
      return 'gateway.acmeProfiles.httpDns';
    default:
      return 'gateway.acmeProfiles.none';
  }
}

export function buildGatewayAcmeProfileOptions(t: (key: string) => string): GatewaySelectOption[] {
  return [
    { value: NO_ACME_PROFILE_VALUE, label: t(acmeProfileLabelKey('')) },
    { value: 'http', label: t(acmeProfileLabelKey('http')) },
    { value: 'dns', label: t(acmeProfileLabelKey('dns')) },
    { value: 'http-dns', label: t(acmeProfileLabelKey('http-dns')) },
  ];
}

export function gatewayConfigFormFromResponse(value: GatewayResp): GatewayConfigForm {
  return {
    name: value.name,
    code: value.code,
    rest_api_url: value.rest_api_url,
    rest_api_host_url: value.rest_api_host_url,
    rest_ready_timeout_seconds: String(value.rest_ready_timeout_seconds),
    internal_domain: value.internal_domain,
    external_domain: value.external_domain,
    initial_component_image: '',
    default_entrypoint: value.default_entrypoint,
    tls_mode: value.tls_mode,
    acme_profile: normalizeGatewayAcmeProfile(value.acme_profile),
    acme_email: value.acme_email,
    dns_api_token: '',
  };
}

export function gatewayConfigFormFromDefaults(
  defaults: ProjectInitializationDefaults
): GatewayConfigForm {
  return {
    ...emptyGatewayConfigForm(),
    rest_api_url: defaults.rest_api_url,
    rest_api_host_url: defaults.rest_api_host_url,
    rest_ready_timeout_seconds: String(defaults.rest_ready_timeout_seconds),
    internal_domain: defaults.internal_domain,
    external_domain: defaults.external_domain,
    initial_component_image: defaults.image,
    default_entrypoint: defaults.default_entrypoint,
    tls_mode: defaults.tls_mode,
    acme_profile: normalizeGatewayAcmeProfile(defaults.acme_profile),
    acme_email: defaults.acme_email,
    dns_api_token: '',
  };
}

function isGatewayAcmeProfile(value: string): value is GatewayAcmeProfile {
  return value === '' || value === 'http' || value === 'dns' || value === 'http-dns';
}

function profileUsesHTTP(profile: GatewayAcmeProfile): boolean {
  return profile === 'http' || profile === 'http-dns';
}

export function usesDNSProfile(profile: string): boolean {
  return profile === 'dns' || profile === 'http-dns';
}

function isValidURL(value: string): boolean {
  try {
    const url = new URL(value);
    return url.protocol === 'http:' || url.protocol === 'https:';
  } catch {
    return false;
  }
}

function isValidInternalDomain(value: string): boolean {
  return /^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?)+$/i.test(
    value
  );
}

function isValidExternalDomain(value: string): boolean {
  const finalLabel = value.slice(value.lastIndexOf('.') + 1);
  return value.length <= 220 && isValidInternalDomain(value) && /[a-z]/i.test(finalLabel);
}

function isValidEmail(value: string): boolean {
  return /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(value);
}

function isValidTimeout(value: string): boolean {
  const parsed = Number(value);
  return Number.isInteger(parsed) && parsed >= 1 && parsed <= 300;
}

export function validateGatewayConfigForm(
  form: GatewayConfigForm,
  mode: GatewayConfigFormMode,
  options?: { hasStoredDnsApiToken?: boolean }
): GatewayConfigFormErrors {
  const errors: GatewayConfigFormErrors = {};
  if (mode === 'edit' && !form.name.trim()) {
    errors.name = 'nameRequired';
  }
  if (mode === 'initialize' && !form.initial_component_image.trim()) {
    errors.initial_component_image = 'imageRequired';
  }
  if (!isValidURL(form.rest_api_url.trim())) {
    errors.rest_api_url = 'restApiUrlInvalid';
  }
  if (!isValidURL(form.rest_api_host_url.trim())) {
    errors.rest_api_host_url = 'restApiHostUrlInvalid';
  }
  if (!isValidInternalDomain(form.internal_domain.trim())) {
    errors.internal_domain = 'internalDomainInvalid';
  }
  if (form.external_domain.trim() && !isValidExternalDomain(form.external_domain.trim())) {
    errors.external_domain = 'externalDomainInvalid';
  }
  if (!isValidTimeout(form.rest_ready_timeout_seconds)) {
    errors.rest_ready_timeout_seconds = 'restReadyTimeoutInvalid';
  }
  if (!['web', 'websecure'].includes(form.default_entrypoint)) {
    errors.default_entrypoint = 'defaultEntrypointInvalid';
  }
  if (!['none', 'tls', 'letsencrypt'].includes(form.tls_mode)) {
    errors.tls_mode = 'tlsModeInvalid';
  }
  if (!isGatewayAcmeProfile(form.acme_profile)) {
    errors.acme_profile = 'acmeProfileInvalid';
  }
  if (form.acme_profile !== '' && !isValidEmail(form.acme_email.trim())) {
    errors.acme_email = 'acmeEmailInvalid';
  }
  if (
    usesDNSProfile(form.acme_profile) &&
    !form.dns_api_token.trim() &&
    !options?.hasStoredDnsApiToken
  ) {
    errors.dns_api_token = 'dnsApiTokenRequired';
  }
  if (form.tls_mode === 'letsencrypt' && !profileUsesHTTP(form.acme_profile)) {
    errors.tls_mode = 'tlsModeRequiresHttpProfile';
  }
  return errors;
}

export function validateGatewayConfigSection(
  gateway: GatewayResp,
  section: GatewayConfigSection,
  draft: GatewayConfigForm
): GatewayConfigFormErrors {
  const merged = gatewayConfigFormFromResponse(gateway);
  for (const field of GATEWAY_CONFIG_SECTION_FIELDS[section]) {
    Object.assign(merged, { [field]: draft[field] });
  }
  const allErrors = validateGatewayConfigForm(merged, 'edit', {
    hasStoredDnsApiToken: gateway.has_dns_api_token,
  });
  if (section === 'routeCertificates' && allErrors.tls_mode) {
    allErrors.acme_profile = allErrors.tls_mode;
  }
  const sectionErrors: GatewayConfigFormErrors = {};
  for (const field of GATEWAY_CONFIG_SECTION_FIELDS[section]) {
    if (allErrors[field]) {
      sectionErrors[field] = allErrors[field];
    }
  }
  return sectionErrors;
}

export function gatewaySectionUpdateRequest(
  section: GatewayConfigSection,
  form: GatewayConfigForm
): GatewayUpdateReq {
  switch (section) {
    case 'basicInfo':
      return {
        name: form.name.trim(),
        internal_domain: form.internal_domain.trim(),
        external_domain: form.external_domain.trim(),
      };
    case 'traefikApi':
      return {
        rest_api_url: form.rest_api_url.trim(),
        rest_api_host_url: form.rest_api_host_url.trim(),
        rest_ready_timeout_seconds: Number(form.rest_ready_timeout_seconds),
      };
    case 'ingressDefaults':
      return {
        default_entrypoint: form.default_entrypoint,
        tls_mode: form.tls_mode,
      };
    case 'routeCertificates': {
      const dnsEnabled = usesDNSProfile(form.acme_profile);
      const trimmedToken = form.dns_api_token.trim();
      const payload: GatewayUpdateReq = {
        acme_profile: form.acme_profile,
        acme_email: form.acme_profile ? form.acme_email.trim() : '',
      };
      if (!dnsEnabled) {
        payload.dns_api_token = '';
      } else if (trimmedToken) {
        payload.dns_api_token = trimmedToken;
      }
      return payload;
    }
  }
}

export function gatewayInitializeRequestFromForm(
  form: GatewayConfigForm,
  hasDefaultDnsApiToken = false
): ProjectInitializationGatewayReq {
  const dnsEnabled = usesDNSProfile(form.acme_profile);
  const trimmedToken = form.dns_api_token.trim();
  return {
    image: form.initial_component_image.trim(),
    rest_api_url: form.rest_api_url.trim(),
    rest_api_host_url: form.rest_api_host_url.trim(),
    rest_ready_timeout_seconds: Number(form.rest_ready_timeout_seconds),
    internal_domain: form.internal_domain.trim(),
    external_domain: form.external_domain.trim(),
    default_entrypoint: form.default_entrypoint,
    tls_mode: form.tls_mode,
    acme_profile: form.acme_profile,
    acme_email: form.acme_profile === '' ? '' : form.acme_email.trim(),
    dns_api_token: dnsEnabled ? trimmedToken : '',
    use_default_dns_api_token: dnsEnabled && !trimmedToken && hasDefaultDnsApiToken,
  };
}
