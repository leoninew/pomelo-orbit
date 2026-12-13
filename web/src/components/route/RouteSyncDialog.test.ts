// @vitest-environment happy-dom
import { createApp, h, nextTick, type App, type Slots } from 'vue';
import { afterEach, describe, expect, it, vi } from 'vitest';
import i18n from '@/i18n';

const { previewSyncMock, confirmSyncMock, toastSuccessMock, toastErrorMock } = vi.hoisted(() => ({
  previewSyncMock: vi.fn(),
  confirmSyncMock: vi.fn(),
  toastSuccessMock: vi.fn(),
  toastErrorMock: vi.fn(),
}));

vi.mock('@/api/route/route', () => ({
  routeApi: {
    previewSync: previewSyncMock,
    confirmSync: confirmSyncMock,
  },
}));

vi.mock('@/stores/project', () => ({
  useProjectStore: () => ({ activeProjectId: 'project-1' }),
}));

vi.mock('@/composables/useToast', () => ({
  useToast: () => ({
    success: toastSuccessMock,
    error: toastErrorMock,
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

import RouteSyncDialog from './RouteSyncDialog.vue';

let app: App | undefined;
let target: HTMLDivElement | undefined;

async function flushPromises() {
  await Promise.resolve();
  await Promise.resolve();
  await nextTick();
}

async function mountDialog(props: { open: boolean; routeId?: string; orphanRouteName?: string }) {
  const onUpdateOpen = vi.fn();
  const onSynced = vi.fn();
  const onFinished = vi.fn();
  target = document.createElement('div');
  document.body.append(target);
  app = createApp({
    render: () =>
      h(RouteSyncDialog, {
        ...props,
        'onUpdate:open': onUpdateOpen,
        onSynced,
        onFinished,
      }),
  }).use(i18n);
  app.mount(target);
  await flushPromises();
  return { root: target, onUpdateOpen, onSynced, onFinished };
}

function previewResponse(externalChanged = false) {
  return {
    item: {
      route_id: 'route-1',
      route_name: 'api',
      action: 'publish',
      rule: {
        protocol: 'http',
        match: 'Host(`api.example.com`)',
        target: 'http://127.0.0.1:8080',
      },
      cert_type: '',
      acme_challenge: 'http',
      business_hash: 'biz-1',
      publication_hash: 'pub-1',
      external_file_changed: externalChanged,
    },
  };
}

function findButton(root: ParentNode, label: string): HTMLButtonElement {
  const button = Array.from(root.querySelectorAll('button')).find(
    (item) => item.textContent?.trim() === label
  );
  if (!button) {
    throw new Error(`Button not found: ${label}`);
  }
  return button;
}

afterEach(() => {
  app?.unmount();
  target?.remove();
  app = undefined;
  target = undefined;
  vi.clearAllMocks();
});

describe('RouteSyncDialog single-route flow', () => {
  it('auto-closes and shows toast after single-route sync succeeds', async () => {
    previewSyncMock.mockResolvedValue(previewResponse(false));
    confirmSyncMock.mockResolvedValue({
      message: 'ok',
      code: 'route_sync_completed',
      request_id: 'req-1',
      result: {
        route_id: 'route-1',
        route_name: 'api',
        operation_id: 'op-1',
        code: 'route_sync_completed',
        error: '',
        file_commit: 'committed',
        configuration_match: 'matched',
        certificate_verification: 'not_applicable',
        recovery: 'not_needed',
        cleanup: 'not_needed',
      },
    });

    const { root, onUpdateOpen, onSynced, onFinished } = await mountDialog({
      open: true,
      routeId: 'route-1',
    });

    expect(previewSyncMock).toHaveBeenCalledWith('project-1', {
      route_id: 'route-1',
      orphan_route_name: '',
    });
    expect(root.querySelector('input[type="checkbox"]')).toBeNull();

    findButton(root, i18n.global.t('route.actions.sync')).click();
    await flushPromises();

    expect(confirmSyncMock).toHaveBeenCalledWith('project-1', {
      route_id: 'route-1',
      business_hash: 'biz-1',
      publication_hash: 'pub-1',
      force_overwrite: false,
    });
    expect(toastSuccessMock).toHaveBeenCalledWith(i18n.global.t('route.syncConfigurationComplete'));
    expect(onSynced).toHaveBeenCalledTimes(1);
    expect(onFinished).toHaveBeenCalledTimes(1);
    expect(onUpdateOpen).toHaveBeenCalledWith(false);
  });

  it('keeps dialog open on failure and supports force overwrite for orphan preview', async () => {
    previewSyncMock.mockResolvedValue(previewResponse(true));
    confirmSyncMock.mockResolvedValue({
      message: 'failed',
      code: 'route_sync_incomplete',
      request_id: 'req-2',
      result: {
        route_id: 'route-1',
        route_name: 'api',
        operation_id: 'op-2',
        code: 'route_sync_file_changed',
        error: 'file changed',
        file_commit: 'failed',
        configuration_match: 'unverified',
        certificate_verification: 'not_applicable',
        recovery: 'not_needed',
        cleanup: 'not_attempted',
      },
    });

    const { root, onUpdateOpen, onSynced, onFinished } = await mountDialog({
      open: true,
      orphanRouteName: 'stale-route',
    });

    expect(previewSyncMock).toHaveBeenCalledWith('project-1', {
      route_id: '',
      orphan_route_name: 'stale-route',
    });

    const checkbox = root.querySelector<HTMLInputElement>('input[type="checkbox"]');
    if (!checkbox) {
      throw new Error('Force overwrite checkbox not found');
    }
    checkbox.checked = true;
    checkbox.dispatchEvent(new Event('change'));
    await nextTick();

    findButton(root, i18n.global.t('route.actions.sync')).click();
    await flushPromises();

    expect(confirmSyncMock).toHaveBeenCalledWith('project-1', {
      route_id: 'route-1',
      business_hash: 'biz-1',
      publication_hash: 'pub-1',
      force_overwrite: true,
    });
    expect(toastErrorMock).toHaveBeenCalledTimes(1);
    expect(onSynced).not.toHaveBeenCalled();
    expect(onFinished).toHaveBeenCalledTimes(1);
    expect(onUpdateOpen).not.toHaveBeenCalledWith(false);
    expect(findButton(root, i18n.global.t('route.retryPreview'))).toBeTruthy();
  });
});
