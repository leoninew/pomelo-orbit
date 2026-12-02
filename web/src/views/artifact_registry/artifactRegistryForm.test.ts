import { describe, expect, it } from 'vitest';
import { validateArtifactRegistryForm } from './artifactRegistryForm';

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

  it('accepts localhost, host with port, domain, and IPv6 hosts', () => {
    for (const host of ['localhost', 'registry:5000', 'registry.example.com', '[2001:db8::1]']) {
      const value = { ...registry, host };
      expect(validateArtifactRegistryForm(value)).toEqual({ ok: true, value });
    }
  });

  it('preserves an explicitly cleared namespace when saving', () => {
    const value = { ...registry, namespace: '' };
    expect(validateArtifactRegistryForm(value)).toEqual({ ok: true, value });
  });
});
