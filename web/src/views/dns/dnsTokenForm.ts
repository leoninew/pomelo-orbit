export const MAX_DNS_API_TOKEN_LENGTH = 4096;

export type DNSTokenValidationError = '' | 'required' | 'invalid';

export function validateDNSToken(
  raw: string,
  options?: { allowEmpty?: boolean }
): DNSTokenValidationError {
  const trimmed = raw.trim();
  if (!trimmed) {
    return options?.allowEmpty ? '' : 'required';
  }
  if (trimmed.length > MAX_DNS_API_TOKEN_LENGTH || /[\r\n]/.test(trimmed)) {
    return 'invalid';
  }
  return '';
}
