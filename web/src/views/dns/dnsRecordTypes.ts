import type { SelectOption, SelectOptionValue } from '@/components/ui/SelectControl.vue';
import type { RecordResp } from '@/gen/proto/orbit/v1/dns/dns';
import { ApiError } from '@/utils/api-error';

export const DNS_RECORD_TYPES = [
  'A',
  'CNAME',
  'AAAA',
  'TXT',
  'MX',
  'NS',
  'SRV',
  'CAA',
  'HTTPS',
  'SVCB',
  'PTR',
  'CERT',
  'DNSKEY',
  'DS',
  'LOC',
  'NAPTR',
  'OPENPGPKEY',
  'SMIMEA',
  'SSHFP',
  'TLSA',
  'URI',
] as const;

export type DNSRecordType = (typeof DNS_RECORD_TYPES)[number];

export const DEFAULT_RECORD_TYPES: readonly DNSRecordType[] = ['A', 'CNAME'];

export const recordTypeOptions: SelectOption[] = DNS_RECORD_TYPES.map((value) => ({
  value,
  label: value,
}));

export function normalizeRecordTypes(values: readonly SelectOptionValue[]): DNSRecordType[] {
  const selected = new Set(values);
  return DNS_RECORD_TYPES.filter((type) => selected.has(type));
}

export function isManageableRecord(record: RecordResp): boolean {
  return record.type === 'A' || record.type === 'CNAME';
}

export function dnsErrorMessage(error: unknown, t: (key: string) => string): string {
  if (error instanceof ApiError) {
    if (error.code === 'dns_not_configured') {
      return t('dns.tokenMissing');
    }
    if (error.code === 'dns_permission_denied') {
      return t('dns.permissionDenied');
    }
    if (error.code === 'dns_zone_not_enabled') {
      return t('dns.zoneNotEnabled');
    }
  }
  return error instanceof Error && error.message ? error.message : t('dns.loadFailed');
}
