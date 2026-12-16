// @vitest-environment happy-dom
import { createApp, h, nextTick, type App } from 'vue';
import { afterEach, describe, expect, it } from 'vitest';
import ServiceStatusBadge from '@/components/service/ServiceStatusBadge.vue';
import AppBadge, { type BadgeTone } from './AppBadge.vue';

let app: App | undefined;
let target: HTMLDivElement | undefined;

async function mount(view: () => ReturnType<typeof h>) {
  target = document.createElement('div');
  document.body.append(target);
  app = createApp({ render: view });
  app.mount(target);
  await nextTick();
  return target;
}

afterEach(() => {
  app?.unmount();
  target?.remove();
  app = undefined;
  target = undefined;
});

describe('AppBadge', () => {
  it.each<BadgeTone>(['default', 'primary', 'success', 'error', 'warning', 'info'])(
    'renders status capsule with signal dot and data-tone=%s',
    async (tone) => {
      const root = await mount(() => h(AppBadge, { variant: 'status', tone }, () => 'running'));
      const badge = root.querySelector('span');
      const dot = badge?.querySelector('.app-status-dot');

      expect(badge?.classList.contains('app-status-badge')).toBe(true);
      expect(badge?.getAttribute('data-tone')).toBe(tone);
      expect(dot?.getAttribute('aria-hidden')).toBe('true');
      expect(badge?.textContent?.trim()).toBe('running');
    }
  );

  it('keeps non-status variants free of status dot and uses semantic token styles', async () => {
    const root = await mount(() =>
      h('div', [
        h(AppBadge, { variant: 'default', tone: 'primary' }, () => 'gateway'),
        h(AppBadge, { variant: 'category', tone: 'info' }, () => 'http'),
        h(AppBadge, { variant: 'pill', tone: 'success' }, () => 'published'),
      ])
    );

    const badges = Array.from(root.querySelectorAll('div > span'));
    expect(badges).toHaveLength(3);

    for (const badge of badges) {
      expect(badge.classList.contains('app-status-badge')).toBe(false);
      expect(badge.hasAttribute('data-tone')).toBe(false);
      expect(badge.querySelector('.app-status-dot')).toBeNull();
      expect(badge.className).toContain('text-sm');
      expect(badge.className).toContain('font-normal');
    }

    expect(badges[0]?.className).toContain('text-[var(--workspace-brand-ink)]');
    expect(badges[0]?.className).toContain('bg-[var(--workspace-brand-soft)]');
    expect(badges[1]?.className).toContain('text-[var(--orbit-signal-info-ink)]');
    expect(badges[1]?.className).not.toContain('bg-[');
    expect(badges[2]?.className).toContain('rounded-full');
    expect(badges[2]?.className).toContain('bg-[var(--orbit-signal-success-soft)]');
  });
});

describe('ServiceStatusBadge', () => {
  it.each([
    ['running', 'success'],
    ['stopped', 'warning'],
    ['faulted', 'error'],
    ['undeployed', 'default'],
  ] as const)('renders %s as status capsule with tone %s', async (status, expectedTone) => {
    const root = await mount(() => h(ServiceStatusBadge, { status }));
    const badge = root.querySelector('span');

    expect(badge?.classList.contains('app-status-badge')).toBe(true);
    expect(badge?.getAttribute('data-tone')).toBe(expectedTone);
    expect(badge?.querySelector('.app-status-dot')).not.toBeNull();
    expect(badge?.querySelector('svg')).toBeNull();
    expect(badge?.textContent?.trim()).toBe(status);
  });
});
