import { describe, expect, it } from 'vitest';
import {
  cloudflareDashboardUrl,
  cloudflareZoneUrl,
  filterManagedDomains,
  managedDomainStatus,
} from './dnsDomain';

describe('dnsDomain helpers', () => {
  it('builds Cloudflare dashboard URL only when available domains share one account ID', () => {
    expect(cloudflareDashboardUrl([])).toBe('https://dash.cloudflare.com/');
    expect(
      cloudflareDashboardUrl([
        { account_id: 'acct-1', available: true },
        { account_id: ' acct-1 ', available: true },
        { account_id: 'acct-stale', available: false },
      ])
    ).toBe('https://dash.cloudflare.com/acct-1');
    expect(
      cloudflareDashboardUrl([
        { account_id: 'acct-1', available: true },
        { account_id: 'acct-2', available: true },
      ])
    ).toBe('https://dash.cloudflare.com/');
  });

  it('builds single-zone Cloudflare URL with encoded segments and falls back safely', () => {
    expect(cloudflareZoneUrl({ account_id: 'acct-1', name: 'example.test' })).toBe(
      'https://dash.cloudflare.com/acct-1/example.test'
    );
    expect(cloudflareZoneUrl({ account_id: '', name: 'example.test' })).toBe(
      'https://dash.cloudflare.com/'
    );
    expect(cloudflareZoneUrl({ account_id: 'acct-1', name: ' ' })).toBe(
      'https://dash.cloudflare.com/'
    );
  });

  it('filters domains by name or zone ID case-insensitively', () => {
    const items = [
      { id: 'aaaa1111', name: 'Alpha.Example.test' },
      { id: 'bbbb2222', name: 'beta.test' },
    ];
    expect(filterManagedDomains(items, '')).toHaveLength(2);
    expect(filterManagedDomains(items, '  ALPHA ')).toEqual([items[0]]);
    expect(filterManagedDomains(items, 'BBBB')).toEqual([items[1]]);
    expect(filterManagedDomains(items, 'missing')).toEqual([]);
  });

  it('maps managed domain status badges accurately', () => {
    expect(managedDomainStatus({ available: false, status: 'active' })).toEqual({
      tone: 'warning',
      labelKey: 'dns.domainUnavailable',
    });
    expect(managedDomainStatus({ available: true, status: 'active' })).toEqual({
      tone: 'success',
      labelKey: 'dns.domainStatusActive',
    });
    expect(managedDomainStatus({ available: true, status: 'pending' })).toEqual({
      tone: 'warning',
      labelKey: 'dns.domainStatusPending',
    });
    expect(managedDomainStatus({ available: true, status: 'moved' })).toEqual({
      tone: 'default',
      fallbackLabel: 'moved',
    });
    expect(managedDomainStatus({ available: true, status: '' })).toEqual({
      tone: 'default',
      fallbackLabel: '-',
    });
  });
});
