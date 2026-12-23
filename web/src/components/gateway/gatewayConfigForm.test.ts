import { describe, expect, it } from 'vitest';
import type { GatewayResp } from '@/gen/proto/orbit/v1/gateway/gateway';
import {
  acmeProfileLabelKey,
  acmeProfileSelectValue,
  buildGatewayAcmeProfileOptions,
  emptyGatewayConfigForm,
  gatewayConfigFormFromResponse,
  gatewayInitializeRequestFromForm,
  gatewaySectionUpdateRequest,
  NO_ACME_PROFILE_VALUE,
  normalizeGatewayAcmeProfile,
  usesDNSProfile,
  validateGatewayConfigForm,
  validateGatewayConfigSection,
} from './gatewayConfigForm';

function sampleGateway(overrides: Partial<GatewayResp> = {}): GatewayResp {
  return {
    id: 'gw-1',
    project_id: 'proj-1',
    code: 'gateway',
    name: 'Project Gateway',
    kind: 'gateway',
    rest_api_url: 'http://traefik:8080',
    rest_api_host_url: 'http://127.0.0.1:8080',
    rest_ready_timeout_seconds: 20,
    internal_domain: 'internal.example.test',
    external_domain: 'apps.example.com',
    default_entrypoint: 'web',
    tls_mode: 'none',
    acme_profile: '',
    acme_email: '',
    has_dns_api_token: false,
    created_at: '2026-12-16T00:00:00Z',
    updated_at: '2026-12-16T00:00:00Z',
    config_updated_at: '2026-12-16T00:00:00Z',
    exposures: [],
    service_id: 'svc-1',
    service_code: 'gateway',
    service_status: 'running',
    active_deployment: false,
    version_bindings: [],
    deployment_directory: '/srv/orbit/deployment/gateway',
    directory_target_revision: 1,
    runtime_directory: '/srv/orbit/deployment/gateway',
    runtime_target_revision: 1,
    ...overrides,
  };
}

describe('gatewayConfigForm', () => {
  it('accepts external subdomains with a nonnumeric final label', () => {
    const form = emptyGatewayConfigForm();
    form.external_domain = '123.sub.example.com';
    expect(validateGatewayConfigForm(form, 'initialize').external_domain).toBeUndefined();

    form.external_domain = 'example.123';
    expect(validateGatewayConfigForm(form, 'initialize').external_domain).toBe(
      'externalDomainInvalid'
    );
  });

  it('requires an email for a selected ACME profile', () => {
    const form = emptyGatewayConfigForm();
    form.acme_profile = 'http';

    expect(validateGatewayConfigForm(form, 'initialize')).toMatchObject({
      acme_email: 'acmeEmailInvalid',
    });

    form.acme_email = 'ops@example.com';
    expect(validateGatewayConfigForm(form, 'initialize').acme_email).toBeUndefined();
  });

  it('requires a Gateway DNS token for DNS profiles', () => {
    const form = emptyGatewayConfigForm();
    form.acme_profile = 'dns';
    form.acme_email = 'ops@example.com';

    expect(validateGatewayConfigForm(form, 'initialize')).toMatchObject({
      dns_api_token: 'dnsApiTokenRequired',
    });

    form.dns_api_token = 'cfat_gateway_token';
    expect(validateGatewayConfigForm(form, 'initialize').dns_api_token).toBeUndefined();

    form.dns_api_token = '';
    expect(
      validateGatewayConfigForm(form, 'initialize', { hasStoredDnsApiToken: true }).dns_api_token
    ).toBeUndefined();
  });

  it('requires an HTTP-capable profile for the letsencrypt TLS mode', () => {
    const form = emptyGatewayConfigForm();
    form.tls_mode = 'letsencrypt';
    form.acme_profile = 'dns';
    form.acme_email = 'ops@example.com';
    form.dns_api_token = 'cfat_gateway_token';

    expect(validateGatewayConfigForm(form, 'initialize')).toMatchObject({
      tls_mode: 'tlsModeRequiresHttpProfile',
    });

    form.acme_profile = 'http-dns';
    expect(validateGatewayConfigForm(form, 'initialize').tls_mode).toBeUndefined();
  });

  it('normalizes ACME profile values, labels, and select options', () => {
    expect(normalizeGatewayAcmeProfile(NO_ACME_PROFILE_VALUE)).toBe('');
    expect(normalizeGatewayAcmeProfile('base')).toBe('');
    expect(normalizeGatewayAcmeProfile('http-dns')).toBe('http-dns');

    expect(acmeProfileSelectValue('')).toBe(NO_ACME_PROFILE_VALUE);
    expect(acmeProfileSelectValue('base')).toBe(NO_ACME_PROFILE_VALUE);
    expect(acmeProfileSelectValue('dns')).toBe('dns');

    expect(acmeProfileLabelKey('http')).toBe('gateway.acmeProfiles.http');
    expect(acmeProfileLabelKey('dns')).toBe('gateway.acmeProfiles.dns');
    expect(acmeProfileLabelKey('http-dns')).toBe('gateway.acmeProfiles.httpDns');
    expect(acmeProfileLabelKey('base')).toBe('gateway.acmeProfiles.none');

    expect(usesDNSProfile('dns')).toBe(true);
    expect(usesDNSProfile('http-dns')).toBe(true);
    expect(usesDNSProfile('http')).toBe(false);

    expect(buildGatewayAcmeProfileOptions((key) => key)).toEqual([
      { value: NO_ACME_PROFILE_VALUE, label: 'gateway.acmeProfiles.none' },
      { value: 'http', label: 'gateway.acmeProfiles.http' },
      { value: 'dns', label: 'gateway.acmeProfiles.dns' },
      { value: 'http-dns', label: 'gateway.acmeProfiles.httpDns' },
    ]);
  });

  it('requires a project DNS token for DNS profiles on edit without sending token in payload', () => {
    const missingTokenGateway = sampleGateway({
      acme_profile: 'http',
      acme_email: 'ops@example.com',
      has_dns_api_token: false,
    });
    const draft = gatewayConfigFormFromResponse(missingTokenGateway);
    draft.acme_profile = 'dns';
    expect(validateGatewayConfigSection(missingTokenGateway, 'routeCertificates', draft)).toEqual({
      acme_profile: 'dnsApiTokenRequiredInDomainManagement',
    });

    const configuredGateway = sampleGateway({
      acme_profile: 'dns',
      acme_email: 'ops@example.com',
      has_dns_api_token: true,
    });
    const keepDraft = gatewayConfigFormFromResponse(configuredGateway);
    expect(validateGatewayConfigSection(configuredGateway, 'routeCertificates', keepDraft)).toEqual(
      {}
    );
  });

  it('validates section edits in isolation and attributes letsencrypt conflicts to acme_profile', () => {
    const gateway = sampleGateway({
      tls_mode: 'letsencrypt',
      acme_profile: 'http',
      acme_email: 'ops@example.com',
      has_dns_api_token: true,
    });

    const basicDraft = gatewayConfigFormFromResponse(gateway);
    basicDraft.name = '   ';
    basicDraft.rest_api_url = 'not-a-url';
    expect(validateGatewayConfigSection(gateway, 'basicInfo', basicDraft)).toEqual({
      name: 'nameRequired',
    });

    const certDraft = gatewayConfigFormFromResponse(gateway);
    certDraft.acme_profile = 'dns';
    expect(validateGatewayConfigSection(gateway, 'routeCertificates', certDraft)).toEqual({
      acme_profile: 'tlsModeRequiresHttpProfile',
    });
  });

  it('builds minimal section update payloads and never includes dns_api_token', () => {
    const form = gatewayConfigFormFromResponse(sampleGateway());
    form.name = '  Edge Gateway  ';
    form.internal_domain = '  edge.local  ';
    form.external_domain = '  edge.example.com  ';
    expect(gatewaySectionUpdateRequest('basicInfo', form)).toEqual({
      name: 'Edge Gateway',
      internal_domain: 'edge.local',
      external_domain: 'edge.example.com',
    });

    form.rest_api_url = ' http://traefik:8081 ';
    form.rest_api_host_url = ' http://127.0.0.1:8081 ';
    form.rest_ready_timeout_seconds = '45';
    expect(gatewaySectionUpdateRequest('traefikApi', form)).toEqual({
      rest_api_url: 'http://traefik:8081',
      rest_api_host_url: 'http://127.0.0.1:8081',
      rest_ready_timeout_seconds: 45,
    });

    form.default_entrypoint = 'websecure';
    form.tls_mode = 'tls';
    expect(gatewaySectionUpdateRequest('ingressDefaults', form)).toEqual({
      default_entrypoint: 'websecure',
      tls_mode: 'tls',
    });

    form.acme_profile = 'http';
    form.acme_email = ' ops@example.com ';
    form.dns_api_token = 'stale-token';
    const httpPayload = gatewaySectionUpdateRequest('routeCertificates', form);
    expect(httpPayload).toEqual({
      acme_profile: 'http',
      acme_email: 'ops@example.com',
    });
    expect('dns_api_token' in httpPayload).toBe(false);

    form.acme_profile = '';
    const emptyPayload = gatewaySectionUpdateRequest('routeCertificates', form);
    expect(emptyPayload).toEqual({
      acme_profile: '',
      acme_email: '',
    });
    expect('dns_api_token' in emptyPayload).toBe(false);

    form.acme_profile = 'dns';
    form.acme_email = ' ops@example.com ';
    form.dns_api_token = '  cfat_new  ';
    const dnsPayload = gatewaySectionUpdateRequest('routeCertificates', form);
    expect(dnsPayload).toEqual({
      acme_profile: 'dns',
      acme_email: 'ops@example.com',
    });
    expect('dns_api_token' in dnsPayload).toBe(false);
  });

  it('sets use_default_dns_api_token only when DNS-01 leaves a server default token blank', () => {
    const form = emptyGatewayConfigForm();
    form.acme_profile = 'dns';
    form.acme_email = 'ops@example.com';

    expect(gatewayInitializeRequestFromForm(form, true)).toMatchObject({
      dns_api_token: '',
      use_default_dns_api_token: true,
    });

    form.dns_api_token = ' cfat_override ';
    expect(gatewayInitializeRequestFromForm(form, true)).toMatchObject({
      dns_api_token: 'cfat_override',
      use_default_dns_api_token: false,
    });

    form.acme_profile = 'http';
    expect(gatewayInitializeRequestFromForm(form, true)).toMatchObject({
      dns_api_token: '',
      use_default_dns_api_token: false,
    });
  });
});
