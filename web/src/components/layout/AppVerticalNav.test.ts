// @vitest-environment happy-dom
import { createApp, h, nextTick, reactive, type SetupContext } from 'vue';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { Layers } from '@lucide/vue';
import i18n from '@/i18n';
import type { ResolvedNavigationBranch } from '@/navigation';
import AppVerticalNav from './AppVerticalNav.vue';

vi.mock('@/components/ui/AppTruncatedText.vue', () => ({
  default: (_props: Record<string, unknown>, { slots }: SetupContext) =>
    h('span', slots.default?.()),
}));

vi.mock('reka-ui', () => ({
  CollapsibleRoot: (props: Record<string, unknown>, { attrs, slots }: SetupContext) =>
    h(
      'div',
      {
        'data-testid': 'collapsible',
        'data-open': String(Boolean(props.open ?? attrs.open)),
      },
      slots.default?.()
    ),
  CollapsibleTrigger: (_props: Record<string, unknown>, { attrs, slots }: SetupContext) =>
    h('button', { type: 'button', ...attrs }, slots.default?.()),
  CollapsibleContent: (_props: Record<string, unknown>, { slots }: SetupContext) =>
    h('div', slots.default?.()),
}));

describe('AppVerticalNav', () => {
  const containers: HTMLElement[] = [];

  const branches: ResolvedNavigationBranch[] = [
    {
      key: 'delivery',
      label: 'Application Delivery',
      icon: Layers,
      path: '/applications',
      children: [
        { key: 'applications', label: 'Applications', path: '/applications' },
        { key: 'services', label: 'Services', path: '/services' },
      ],
    },
  ];

  function mountNav(initial: { selectedKey: string; collapsed?: boolean }) {
    const container = document.createElement('div');
    document.body.appendChild(container);
    containers.push(container);
    const state = reactive({
      items: branches,
      selectedKey: initial.selectedKey,
      collapsed: initial.collapsed ?? false,
    });
    const app = createApp(() =>
      h(AppVerticalNav, {
        items: state.items,
        selectedKey: state.selectedKey,
        collapsed: state.collapsed,
      })
    );
    app.component(
      'RouterLink',
      (props: Record<string, unknown>, { attrs, slots }: Pick<SetupContext, 'attrs' | 'slots'>) =>
        h('a', { href: String(props.to ?? attrs.to ?? '#'), ...attrs }, slots.default?.())
    );
    app.use(i18n);
    app.mount(container);
    return { container, state, unmount: () => app.unmount() };
  }

  afterEach(() => {
    for (const container of containers.splice(0)) {
      container.remove();
    }
  });

  it('sets nav aria-label and marks only the active child with aria-current="page"', async () => {
    const { container, state, unmount } = mountNav({ selectedKey: 'services' });

    const nav = container.querySelector('nav');
    expect(nav?.getAttribute('aria-label')).toBe(i18n.global.t('app.secondaryNavAria'));

    const links = Array.from(container.querySelectorAll('a'));
    expect(links.length).toBe(2);
    expect(links[0]?.getAttribute('aria-current')).toBeNull();
    expect(links[1]?.getAttribute('aria-current')).toBe('page');

    state.selectedKey = 'applications';
    await nextTick();
    expect(links[0]?.getAttribute('aria-current')).toBe('page');
    expect(links[1]?.getAttribute('aria-current')).toBeNull();

    unmount();
  });

  it('renders accessible labels and aria-current="page" when collapsed', () => {
    const { container, unmount } = mountNav({ selectedKey: 'applications', collapsed: true });

    const links = Array.from(container.querySelectorAll('a'));
    expect(links.length).toBe(1);
    expect(links[0]?.getAttribute('aria-label')).toBe('Application Delivery');
    expect(links[0]?.getAttribute('aria-current')).toBe('page');
    expect(container.querySelector('svg')?.getAttribute('aria-hidden')).toBe('true');

    unmount();
  });
});
