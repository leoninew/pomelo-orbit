import { describe, expect, it } from 'vitest';
import {
  toArtifactRegistryCreateReq,
  toArtifactRegistryUpdateReq,
  validateArtifactRegistryForm,
} from './artifactRegistryForm';

const registry = {
  name: 'Build images',
  host: 'registry.example.com:5000',
  namespace: 'team/backend',
  push_credential_id: 'cred-push',
  pull_credential_id: 'cred-pull',
};

describe('validateArtifactRegistryForm', () => {
  it('accepts a host with a port, nested namespace, and optional dual credentials', () => {
    expect(validateArtifactRegistryForm(registry)).toEqual({ ok: true, value: registry });
    const noCreds = { ...registry, push_credential_id: '', pull_credential_id: '' };
    expect(validateArtifactRegistryForm(noCreds)).toEqual({ ok: true, value: noCreds });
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

  it('trims fields and maps empty credentials differently for create vs update', () => {
    const result = validateArtifactRegistryForm({
      name: '  Build images  ',
      host: '  registry.example.com:5000  ',
      namespace: '   ',
      push_credential_id: '  cred-push  ',
      pull_credential_id: '   ',
    });
    expect(result).toEqual({
      ok: true,
      value: {
        name: 'Build images',
        host: 'registry.example.com:5000',
        namespace: '',
        push_credential_id: 'cred-push',
        pull_credential_id: '',
      },
    });
    if (result.ok) {
      expect(toArtifactRegistryCreateReq(result.value)).toEqual({
        name: 'Build images',
        host: 'registry.example.com:5000',
        namespace: '',
        push_credential_id: 'cred-push',
        pull_credential_id: undefined,
      });
      expect(toArtifactRegistryUpdateReq(result.value)).toEqual({
        name: 'Build images',
        host: 'registry.example.com:5000',
        namespace: '',
        push_credential_id: 'cred-push',
        pull_credential_id: '',
      });
    }
  });

  it('rejects empty and over-255-character names', () => {
    expect(validateArtifactRegistryForm({ ...registry, name: '   ' })).toEqual({
      ok: false,
      errors: { name: 'artifactRegistry.validation.nameRequired' },
    });
    expect(validateArtifactRegistryForm({ ...registry, name: 'a'.repeat(256) })).toEqual({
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
      expect(validateArtifactRegistryForm({ ...registry, host })).toEqual({
        ok: false,
        errors: { host: 'artifactRegistry.validation.hostInvalid' },
      });
    }
    expect(validateArtifactRegistryForm({ ...registry, host: '  ' })).toEqual({
      ok: false,
      errors: { host: 'artifactRegistry.validation.hostRequired' },
    });
  });

  it('rejects invalid namespaces and uses custom translator', () => {
    const result = validateArtifactRegistryForm(
      {
        name: 'Registry',
        host: 'registry.example.com',
        namespace: 'Team/UPPER',
        push_credential_id: '',
        pull_credential_id: '',
      },
      (key) => `i18n:${key}`
    );
    expect(result).toEqual({
      ok: false,
      errors: {
        namespace: 'i18n:artifactRegistry.validation.namespaceInvalid',
      },
    });
  });
});
