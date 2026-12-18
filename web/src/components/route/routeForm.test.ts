import { describe, expect, it } from 'vitest';
import {
  buildRouteCreatePayload,
  buildRouteUpdatePayload,
  canStripRoutePrefix,
  canUseLetsEncryptDomain,
  deriveRouteHttpsMode,
  emptyRouteFormState,
  routeCertificateLabel,
  routeFormStateFromRoute,
  routeSyncStatusTone,
  validateRouteFormState,
} from './routeForm';
import type { RouteResp } from '@/gen/proto/orbit/v1/route/route';

function baseRoute(overrides: Partial<RouteResp> = {}): RouteResp {
  return {
    id: 'route-1',
    name: 'api',
    domain: 'api.example.com',
    path_prefix: '/',
    strip_prefix: false,
    target_url: '',
    enabled: true,
    https_enabled: false,
    cert_type: 'manual',
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
    protocol: 'http',
    service_id: 'service-1',
    component_name: 'web',
    endpoint_protocol: 'http',
    endpoint_container_port: 8080,
    acme_challenge: 'http',
    gateway_application_id: 'gw-1',
    http01_available: true,
    dns01_available: true,
    acme_challenge_hint: '',
    sync_status: 'synced',
    ...overrides,
  };
}

describe('routeForm helpers', () => {
  it('derives https_mode and certificate labels from route responses', () => {
    expect(deriveRouteHttpsMode(baseRoute())).toBe('http');
    expect(
      deriveRouteHttpsMode(
        baseRoute({ https_enabled: true, cert_type: 'letsencrypt', acme_challenge: 'dns' })
      )
    ).toBe('letsencrypt_dns');
    expect(deriveRouteHttpsMode(baseRoute({ https_enabled: true, cert_type: 'mkcert' }))).toBe(
      'mkcert'
    );
    expect(deriveRouteHttpsMode(baseRoute({ https_enabled: true, cert_type: 'manual' }))).toBe(
      'manual'
    );

    expect(routeCertificateLabel(baseRoute({ protocol: 'tcp' }))).toBe('TCP');
    expect(
      routeCertificateLabel(
        baseRoute({ https_enabled: true, cert_type: 'letsencrypt', acme_challenge: 'http' })
      )
    ).toBe("HTTPS · Let's Encrypt · HTTP-01");
  });

  it('rejects local or IP domains for Let’s Encrypt', () => {
    expect(canUseLetsEncryptDomain('api.example.com')).toBe(true);
    expect(canUseLetsEncryptDomain('localhost')).toBe(false);
    expect(canUseLetsEncryptDomain('app.local')).toBe(false);
    expect(canUseLetsEncryptDomain('api.lvh.me')).toBe(false);
    expect(canUseLetsEncryptDomain('127.0.0.1')).toBe(false);
  });

  it('validates PEM requirements for new manual vs existing manual routes', () => {
    const form = routeFormStateFromRoute(baseRoute({ https_enabled: true, cert_type: 'manual' }));
    const acme = { http01_available: true, dns01_available: true, acme_challenge_hint: '' };

    expect(
      validateRouteFormState(form, { isEdit: true, originalHttpsMode: 'manual', acme })
    ).toEqual({});

    expect(
      validateRouteFormState(form, { isEdit: false, originalHttpsMode: 'http', acme })
    ).toMatchObject({ pem_content: 'pemRequired' });

    form.pem_content = '-----BEGIN CERTIFICATE-----\n...';
    expect(
      validateRouteFormState(form, { isEdit: false, originalHttpsMode: 'http', acme })
    ).toEqual({});
  });

  it('validates ACME availability and public domain constraints', () => {
    const form = emptyRouteFormState();
    form.name = 'api';
    form.domain = 'api.lvh.me';
    form.custom_target = true;
    form.target_url = 'http://127.0.0.1:8080';
    form.https_mode = 'letsencrypt_dns';

    expect(
      validateRouteFormState(form, {
        isEdit: false,
        originalHttpsMode: 'http',
        acme: { http01_available: true, dns01_available: false, acme_challenge_hint: '' },
      })
    ).toMatchObject({ https_mode: 'httpsModeAcmeUnavailable' });

    expect(
      validateRouteFormState(form, {
        isEdit: false,
        originalHttpsMode: 'http',
        acme: { http01_available: true, dns01_available: true, acme_challenge_hint: '' },
      })
    ).toMatchObject({ https_mode: 'httpsModePublicDomainRequired' });
  });

  it('builds create and update payloads with regenerate_cert only when mkcert domain is unchanged', () => {
    const form = routeFormStateFromRoute(baseRoute({ https_enabled: true, cert_type: 'mkcert' }));
    form.regenerate_cert = true;

    expect(buildRouteCreatePayload(form)).toMatchObject({
      enabled: true,
      https_mode: 'mkcert',
      path_prefix: '/',
    });

    expect(
      buildRouteUpdatePayload(form, { domain: 'api.example.com', httpsMode: 'mkcert' })
        .regenerate_cert
    ).toBe(true);

    form.domain = 'new.example.com';
    expect(
      buildRouteUpdatePayload(form, { domain: 'api.example.com', httpsMode: 'mkcert' })
        .regenerate_cert
    ).toBeUndefined();
  });

  it('maps persisted sync_status to badge tones', () => {
    expect(routeSyncStatusTone('synced')).toBe('success');
    expect(routeSyncStatusTone('pending')).toBe('warning');
    expect(routeSyncStatusTone('not_synced')).toBe('default');
  });

  it('handles strip_prefix eligibility and clears it for root path or tcp protocol', () => {
    expect(canStripRoutePrefix('http', '/v1')).toBe(true);
    expect(canStripRoutePrefix('http', '/')).toBe(false);
    expect(canStripRoutePrefix('http', '   ')).toBe(false);
    expect(canStripRoutePrefix('tcp', '/v1')).toBe(false);

    const form = routeFormStateFromRoute(baseRoute({ path_prefix: '/v1', strip_prefix: true }));
    expect(form.strip_prefix).toBe(true);
    expect(buildRouteCreatePayload(form)).toMatchObject({
      path_prefix: '/v1',
      strip_prefix: true,
    });

    form.path_prefix = '/';
    expect(
      buildRouteUpdatePayload(form, { domain: 'api.example.com', httpsMode: 'http' })
    ).toMatchObject({
      path_prefix: '/',
      strip_prefix: false,
    });

    form.path_prefix = '/v1';
    form.protocol = 'tcp';
    expect(
      buildRouteUpdatePayload(form, { domain: 'api.example.com', httpsMode: 'http' })
    ).toMatchObject({
      protocol: 'tcp',
      path_prefix: '',
      strip_prefix: false,
    });
  });
});
