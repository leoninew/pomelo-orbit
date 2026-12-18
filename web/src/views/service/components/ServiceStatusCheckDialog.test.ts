// @vitest-environment happy-dom
import { createApp, h, nextTick, type App, type Slots } from 'vue';
import { afterEach, describe, expect, it, vi } from 'vitest';
import i18n from '@/i18n';

const { previewStatusCheckMock, confirmStatusCheckMock, toastSuccessMock } = vi.hoisted(() => ({
  previewStatusCheckMock: vi.fn(),
  confirmStatusCheckMock: vi.fn(),
  toastSuccessMock: vi.fn(),
}));

vi.mock('@/api/service/service', () => ({
  serviceApi: {
    previewStatusCheck: previewStatusCheckMock,
    confirmStatusCheck: confirmStatusCheckMock,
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

import ServiceStatusCheckDialog from './ServiceStatusCheckDialog.vue';

let app: App | undefined;
let target: HTMLDivElement | undefined;

async function flushPromises() {
  await Promise.resolve();
  await Promise.resolve();
  await nextTick();
}

async function mountDialog(props: { open: boolean; projectId: string }) {
  const onUpdateOpen = vi.fn();
  const onFinished = vi.fn();
  target = document.createElement('div');
  document.body.append(target);
  app = createApp({
    render: () =>
      h(ServiceStatusCheckDialog, {
        ...props,
        'onUpdate:open': onUpdateOpen,
        onFinished,
      }),
  }).use(i18n);
  app.mount(target);
  await flushPromises();
  return { root: target, onUpdateOpen, onFinished };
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

describe('ServiceStatusCheckDialog', () => {
  it('auto-closes with toast when all services already match', async () => {
    previewStatusCheckMock.mockResolvedValue({
      token: 'tok-1',
      items: [
        {
          service_id: 'svc-1',
          service_code: 'api-default',
          recorded_status: 'running',
          observed_status: 'running',
        },
      ],
    });

    const { onUpdateOpen, onFinished } = await mountDialog({ open: true, projectId: 'proj-1' });

    expect(toastSuccessMock).toHaveBeenCalledWith(i18n.global.t('service.statusCheck.allMatched'));
    expect(onUpdateOpen).toHaveBeenCalledWith(false);
    expect(onFinished).not.toHaveBeenCalled();
  });

  it('keeps dialog open on differences and auto-closes after applying all updates succeeds', async () => {
    previewStatusCheckMock.mockResolvedValue({
      token: 'tok-2',
      items: [
        {
          service_id: 'svc-1',
          service_code: 'api-default',
          recorded_status: 'running',
          observed_status: 'stopped',
        },
      ],
    });
    confirmStatusCheckMock.mockResolvedValue({});

    const { root, onUpdateOpen, onFinished } = await mountDialog({
      open: true,
      projectId: 'proj-1',
    });

    expect(onUpdateOpen).not.toHaveBeenCalledWith(false);
    expect(root.textContent).toContain('api-default');

    findButton(root, i18n.global.t('service.statusCheck.apply')).click();
    await flushPromises();

    expect(confirmStatusCheckMock).toHaveBeenCalledWith('proj-1', {
      token: 'tok-2',
      service_id: 'svc-1',
    });
    expect(onFinished).toHaveBeenCalledWith('proj-1');
    expect(toastSuccessMock).toHaveBeenCalledWith(i18n.global.t('service.statusCheck.updated'));
    expect(onUpdateOpen).toHaveBeenCalledWith(false);
  });

  it('keeps dialog open when any status update fails', async () => {
    previewStatusCheckMock.mockResolvedValue({
      token: 'tok-3',
      items: [
        {
          service_id: 'svc-1',
          service_code: 'api-default',
          recorded_status: 'running',
          observed_status: 'stopped',
        },
      ],
    });
    confirmStatusCheckMock.mockRejectedValue(new Error('update failed'));

    const { root, onUpdateOpen, onFinished } = await mountDialog({
      open: true,
      projectId: 'proj-1',
    });

    findButton(root, i18n.global.t('service.statusCheck.apply')).click();
    await flushPromises();

    expect(onFinished).toHaveBeenCalledWith('proj-1');
    expect(toastSuccessMock).not.toHaveBeenCalled();
    expect(onUpdateOpen).not.toHaveBeenCalledWith(false);
    expect(root.textContent).toContain(i18n.global.t('service.statusCheck.results.failed'));
  });
});
