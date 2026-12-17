// @vitest-environment happy-dom
import { createApp, h, nextTick, type SetupContext } from 'vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { LogState } from '@/composables/useLogStream';
import i18n from '@/i18n';
import LogDrawer from './LogDrawer.vue';

const { mockFind, mockFollow, drawerProps } = vi.hoisted(() => ({
  mockFind: vi.fn(),
  mockFollow: vi.fn(),
  drawerProps: { current: {} as Record<string, unknown> },
}));

vi.mock('@/components/ui/AppDrawer.vue', () => ({
  default: (props: Record<string, unknown>, { attrs, slots }: SetupContext) => {
    drawerProps.current = { ...props, ...attrs };
    return h('div', { 'data-testid': 'drawer' }, [slots.actions?.(), slots.default?.()]);
  },
}));

vi.mock('@/components/log/LogActions.vue', () => ({
  default: (_props: Record<string, unknown>, { attrs }: SetupContext) => {
    const onFind = attrs.onFind as (() => void) | undefined;
    const onFollow = attrs.onFollow as (() => void) | undefined;
    return h('div', [
      h(
        'button',
        { type: 'button', 'data-testid': 'action-find', onClick: () => onFind?.() },
        'find'
      ),
      h(
        'button',
        { type: 'button', 'data-testid': 'action-follow', onClick: () => onFollow?.() },
        'follow'
      ),
    ]);
  },
}));

vi.mock('@/components/log/LogView.vue', () => ({
  default: {
    setup(_props: unknown, { expose }: SetupContext) {
      expose({ find: mockFind, follow: mockFollow });
      return () => h('div', { 'data-testid': 'log-view' });
    },
  },
}));

describe('LogDrawer', () => {
  let container: HTMLDivElement;
  let unmount: (() => void) | undefined;

  beforeEach(() => {
    vi.resetAllMocks();
    drawerProps.current = {};
    container = document.createElement('div');
    document.body.appendChild(container);
  });

  afterEach(() => {
    unmount?.();
    unmount = undefined;
    container.remove();
  });

  it('wires actions to LogView exposed methods and forwards update:open', async () => {
    const openUpdates: boolean[] = [];
    const state = { text: 'ok', follow: true } as LogState;
    const app = createApp({
      render: () =>
        h(LogDrawer, {
          open: true,
          title: 'Build Log',
          state,
          'onUpdate:open': (val: boolean) => openUpdates.push(val),
        }),
    });
    app.use(i18n);
    app.mount(container);
    unmount = () => app.unmount();

    await nextTick();
    expect(drawerProps.current.title).toBe('Build Log');

    (container.querySelector('[data-testid="action-find"]') as HTMLButtonElement).click();
    (container.querySelector('[data-testid="action-follow"]') as HTMLButtonElement).click();
    expect(mockFind).toHaveBeenCalledTimes(1);
    expect(mockFollow).toHaveBeenCalledTimes(1);

    const onUpdateOpen = drawerProps.current['onUpdate:open'] as (val: boolean) => void;
    onUpdateOpen(false);
    expect(openUpdates).toEqual([false]);
  });
});
