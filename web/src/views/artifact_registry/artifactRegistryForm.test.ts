import { describe, expect, it } from 'vitest';
import { isAbortError, validateArtifactRegistryForm } from './artifactRegistryForm';

const registry = {
  name: 'Build images',
  host: 'registry.example.com:5000',
  namespace: 'team/backend',
  credential_id: 'credential-test-id',
};

describe('validateArtifactRegistryForm', () => {
  it('accepts a host with a port and a nested namespace', () => {
    expect(validateArtifactRegistryForm(registry)).toEqual({ ok: true, value: registry });
  });

  it('accepts localhost, host with port, domain, IPv4, and IPv6 hosts', () => {
    for (const host of [
      'localhost',
      'LocalHost:5000',
      'registry:5000',
      'registry.example.com',
      '127.0.0.1:5000',
      '[2001:db8::1]',
      '[::1]:5000',
    ]) {
      const value = { ...registry, host };
      expect(validateArtifactRegistryForm(value)).toEqual({ ok: true, value });
    }
  });

  it('preserves an explicitly cleared namespace and trims name, host, namespace, and credential_id', () => {
    const result = validateArtifactRegistryForm({
      name: '  Build images  ',
      host: '  registry.example.com:5000  ',
      namespace: '   ',
      credential_id: '  credential-test-id  ',
    });
    expect(result).toEqual({
      ok: true,
      value: {
        name: 'Build images',
        host: 'registry.example.com:5000',
        namespace: '',
        credential_id: 'credential-test-id',
      },
    });
  });

  it('rejects empty and over-255-character names', () => {
    const empty = validateArtifactRegistryForm({ ...registry, name: '   ' });
    expect(empty).toEqual({
      ok: false,
      errors: { name: 'artifactRegistry.validation.nameRequired' },
    });

    const tooLong = validateArtifactRegistryForm({ ...registry, name: 'a'.repeat(256) });
    expect(tooLong).toEqual({
      ok: false,
      errors: { name: 'artifactRegistry.validation.nameTooLong' },
    });
  });

  it('rejects invalid hosts including scheme, path, bad ports, and invalid IPv4', () => {
    for (const host of [
      'https://registry.example.com',
      'registry.example.com/team',
      'registry.example.com:0',
      'registry.example.com:65536',
      'registry.example.com:05000',
      '999.999.999.999',
      'registry?foo=bar',
      'registry#hash',
      'user@registry.example.com',
    ]) {
      const result = validateArtifactRegistryForm({ ...registry, host });
      expect(result).toEqual({
        ok: false,
        errors: { host: 'artifactRegistry.validation.hostInvalid' },
      });
    }

    expect(validateArtifactRegistryForm({ ...registry, host: '  ' })).toEqual({
      ok: false,
      errors: { host: 'artifactRegistry.validation.hostRequired' },
    });
  });

  it('rejects invalid namespaces and missing credentials, and uses custom translator', () => {
    const result = validateArtifactRegistryForm(
      {
        name: 'Registry',
        host: 'registry.example.com',
        namespace: 'Team/UPPER',
        credential_id: '   ',
      },
      (key) => `i18n:${key}`
    );
    expect(result).toEqual({
      ok: false,
      errors: {
        namespace: 'i18n:artifactRegistry.validation.namespaceInvalid',
        credential_id: 'i18n:artifactRegistry.validation.credentialRequired',
      },
    });
  });

  it('detects abort errors cleanly', () => {
    expect(isAbortError({ code: 'ERR_CANCELED' })).toBe(true);
    expect(isAbortError(new DOMException('aborted', 'AbortError'))).toBe(true);
    expect(isAbortError(new Error('network'))).toBe(false);
  });
});
