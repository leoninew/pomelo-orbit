import { describe, expect, it } from 'vitest';
import { validateDNSCreateForm, validateDNSRecordForm } from './dnsRecordForm';

describe('DNS A record editing', () => {
  it('accepts IPv4 with automatic or numeric TTL', () => {
    expect(validateDNSRecordForm({ content: ' 192.0.2.1 ', ttl: '1', proxied: false })).toEqual({});
    expect(validateDNSRecordForm({ content: '192.0.2.1', ttl: '300', proxied: false })).toEqual({});
  });
  it('leaves record value validation to Cloudflare', () => {
    expect(
      validateDNSRecordForm({ content: 'target.example.com', ttl: '29', proxied: false })
    ).toEqual({});
    expect(validateDNSRecordForm({ content: ' ', ttl: '1', proxied: false }).content).toBe(
      'requiredContent'
    );
  });
  it.each(['', '1.5', '3e2'])('rejects non-integer TTL %s', (ttl) => {
    expect(validateDNSRecordForm({ content: '192.0.2.1', ttl, proxied: false }).ttl).toBe(
      'invalidTTL'
    );
  });
  it('uses automatic TTL while proxying', () => {
    expect(validateDNSRecordForm({ content: '192.0.2.1', ttl: '', proxied: true })).toEqual({});
  });
});

describe('DNS A record creation', () => {
  it('requires a name and validates record fields', () => {
    expect(validateDNSCreateForm({ name: ' ', content: '', ttl: '1', proxied: false })).toEqual({
      name: 'invalidName',
      content: 'requiredContent',
    });
    expect(
      validateDNSCreateForm({ name: '@', content: '192.0.2.1', ttl: '1', proxied: false })
    ).toEqual({});
  });
});
