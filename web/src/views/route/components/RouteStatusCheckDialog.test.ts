// @vitest-environment happy-dom
import { createApp, h, nextTick, type App, type Slots } from 'vue';
import { afterEach, describe, expect, it, vi } from 'vitest';
import i18n from '@/i18n';

const { checkStatusMock, toastSuccessMock } = vi.hoisted(() => ({
  checkStatusMock: vi.fn(),
  toastSuccessMock: vi.fn(),
}));

vi.mock('@/api/route/route', () => ({
  routeApi: {
    checkStatus: checkStatusMock,
  },
}));

vi.mock('@/composables/useToast', () => ({
  useToast: () => ({
    success: toastSuccessMock,
    error: vi.fn(),
  }),
}));

vi.mock('@/components/ui/AppDialog.vue', () => ({
  default: (props: { open?: boolean }, { slots }: { slots: Slots }) =>
    props.open ? h('div', { class: 'mock-dialog' }, [slots.default?.(), slots.footer?.()]) : null,
}));

vi.mock('@/components/ui/AppTooltip.vue', () => ({
  default: (_props: Record<string, unknown>, { slots }: { slots: Slots }) =>
    h('span', slots.default?.()),
}));

import RouteStatusCheckDialog from './RouteStatusCheckDialog.vue';

let app: App | undefined;
let target: HTMLDivElement | undefined;

async function flushPromises() {
  await Promise.resolve();
  await Promise.resolve();
  await nextTick();
}

async function mountDialog(props: { open: boolean; projectId: string }) {
  const onUpdateOpen = vi.fn();
  const onSync = vi.fn();
  target = document.createElement('div');
  document.body.append(target);
  app = createApp({
    render: () =>
      h(RouteStatusCheckDialog, {
        ...props,
        'onUpdate:open': onUpdateOpen,
        onSync,
      }),
  }).use(i18n);
  app.mount(target);
  await flushPromises();
  return { root: target, onUpdateOpen, onSync };
}

afterEach(() => {
  app?.unmount();
  target?.remove();
  app = undefined;
  target = undefined;
  vi.clearAllMocks();
});

describe('RouteStatusCheckDialog', () => {
  it('auto-closes with toast when all routes are consistent', async () => {
    checkStatusMock.mockResolvedValue({
      checked_at: '2026-12-18T10:00:00Z',
      items: [
        {
          route_id: 'route-1',
          route_name: 'easytier',
          protocol: 'https',
          recorded_enabled: true,
          sync_status: 'synced',
          runtime_status: 'consistent',
          expected_rule: '[https] Host(`easytier.preflite.cn`) -> http://web:11211',
          observed_rule: '[https] Host(`easytier.preflite.cn`) -> http://web:11211',
          differences: [],
        },
      ],
    });

    const { onUpdateOpen } = await mountDialog({ open: true, projectId: 'proj-1' });

    expect(toastSuccessMock).toHaveBeenCalledWith(i18n.global.t('route.statusCheck.allConsistent'));
    expect(onUpdateOpen).toHaveBeenCalledWith(false);
  });

  it('keeps dialog open when any route is inconsistent or the list is empty', async () => {
    checkStatusMock.mockResolvedValue({
      checked_at: '2026-12-18T10:00:00Z',
      items: [
        {
          route_id: 'route-1',
          route_name: 'easytier-ws',
          protocol: 'https',
          recorded_enabled: true,
          sync_status: 'pending',
          runtime_status: 'drifted',
          expected_rule: '[https] Host(`easytier.preflite.cn`) && PathPrefix(`/ws`) [stripPrefix]',
          observed_rule: '[https] Host(`easytier-ws.preflite.cn`)',
          differences: ['Rule mismatch'],
        },
      ],
    });

    const { root, onUpdateOpen } = await mountDialog({ open: true, projectId: 'proj-1' });

    expect(toastSuccessMock).not.toHaveBeenCalled();
    expect(onUpdateOpen).not.toHaveBeenCalledWith(false);
    expect(root.textContent).toContain('easytier-ws');

    app?.unmount();
    target?.remove();
    vi.clearAllMocks();

    checkStatusMock.mockResolvedValue({
      checked_at: '2026-12-18T10:00:00Z',
      items: [],
    });

    const emptyMount = await mountDialog({ open: true, projectId: 'proj-1' });
    expect(toastSuccessMock).not.toHaveBeenCalled();
    expect(emptyMount.onUpdateOpen).not.toHaveBeenCalledWith(false);
    expect(emptyMount.root.textContent).toContain(i18n.global.t('route.statusCheck.empty'));
  });
});
