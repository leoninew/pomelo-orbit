export interface DNSRecordForm {
  content: string;
  ttl: string;
  proxied: boolean;
}

export type DNSRecordErrors = Partial<
  Record<'name' | 'content' | 'ttl', 'invalidName' | 'requiredContent' | 'invalidTTL'>
>;

export function isAbortError(error: unknown): boolean {
  if (!error || typeof error !== 'object') {
    return false;
  }
  const maybeError = error as { code?: unknown; name?: unknown };
  return maybeError.code === 'ERR_CANCELED' || maybeError.name === 'AbortError';
}

export function validateDNSRecordForm(form: DNSRecordForm): DNSRecordErrors {
  const errors: DNSRecordErrors = {};
  if (!form.content.trim()) {
    errors.content = 'requiredContent';
  }
  const ttl = Number(form.ttl.trim());
  if (
    !form.proxied &&
    (!/^-?\d+$/.test(form.ttl.trim()) ||
      !Number.isInteger(ttl) ||
      ttl < -2147483648 ||
      ttl > 2147483647)
  ) {
    errors.ttl = 'invalidTTL';
  }
  return errors;
}

export function validateDNSCreateForm(form: DNSRecordForm & { name: string }): DNSRecordErrors {
  return {
    ...validateDNSRecordForm(form),
    ...(!form.name.trim() ? { name: 'invalidName' as const } : {}),
  };
}
