import { describe, expect, it } from 'vitest';
import { MAX_DNS_API_TOKEN_LENGTH, validateDNSToken } from './dnsTokenForm';

describe('validateDNSToken', () => {
  it('rejects empty or whitespace-only values unless allowEmpty is set', () => {
    expect(validateDNSToken('')).toBe('required');
    expect(validateDNSToken('   \t  ')).toBe('required');
    expect(validateDNSToken('', { allowEmpty: true })).toBe('');
    expect(validateDNSToken('   \t  ', { allowEmpty: true })).toBe('');
  });

  it('rejects embedded newlines and oversized tokens', () => {
    expect(validateDNSToken('abc\ndef')).toBe('invalid');
    expect(validateDNSToken('abc\rdef', { allowEmpty: true })).toBe('invalid');
    expect(validateDNSToken('a'.repeat(MAX_DNS_API_TOKEN_LENGTH + 1))).toBe('invalid');
  });

  it('accepts valid trimmed tokens up to the maximum length', () => {
    expect(validateDNSToken('  cf-token-123  ')).toBe('');
    expect(validateDNSToken('a'.repeat(MAX_DNS_API_TOKEN_LENGTH))).toBe('');
  });
});
