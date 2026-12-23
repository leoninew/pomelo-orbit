import type { BadgeTone } from '@/components/ui/AppBadge.vue';
import type { ManagedDomainResp } from '@/gen/proto/orbit/v1/dns/dns';

const CLOUDFLARE_DASHBOARD_BASE = 'https://dash.cloudflare.com/';

export interface ManagedDomainStatusBadge {
  tone: BadgeTone;
  labelKey?: string;
  fallbackLabel?: string;
}

export function cloudflareDashboardUrl(
  domains: readonly Pick<ManagedDomainResp, 'account_id' | 'available'>[]
): string {
  const accountIds = new Set<string>();
  for (const domain of domains) {
    if (!domain.available) {
      continue;
    }
    const accountId = domain.account_id.trim();
    if (accountId) {
      accountIds.add(accountId);
    }
  }
  if (accountIds.size === 1) {
    const [accountId] = accountIds;
    return `${CLOUDFLARE_DASHBOARD_BASE}${encodeURIComponent(accountId)}`;
  }
  return CLOUDFLARE_DASHBOARD_BASE;
}

export function cloudflareZoneUrl(domain: Pick<ManagedDomainResp, 'account_id' | 'name'>): string {
  const accountId = domain.account_id.trim();
  const name = domain.name.trim();
  if (!accountId || !name) {
    return CLOUDFLARE_DASHBOARD_BASE;
  }
  return `${CLOUDFLARE_DASHBOARD_BASE}${encodeURIComponent(accountId)}/${encodeURIComponent(name)}`;
}

export function filterManagedDomains<T extends Pick<ManagedDomainResp, 'id' | 'name'>>(
  domains: readonly T[],
  keyword: string
): T[] {
  const query = keyword.trim().toLowerCase();
  if (!query) {
    return [...domains];
  }
  return domains.filter(
    (domain) => domain.name.toLowerCase().includes(query) || domain.id.toLowerCase().includes(query)
  );
}

export function managedDomainStatus(
  domain: Pick<ManagedDomainResp, 'available' | 'status'>
): ManagedDomainStatusBadge {
  if (!domain.available) {
    return { tone: 'warning', labelKey: 'dns.domainUnavailable' };
  }
  if (domain.status === 'active') {
    return { tone: 'success', labelKey: 'dns.domainStatusActive' };
  }
  if (domain.status === 'pending') {
    return { tone: 'warning', labelKey: 'dns.domainStatusPending' };
  }
  return { tone: 'default', fallbackLabel: domain.status || '-' };
}
