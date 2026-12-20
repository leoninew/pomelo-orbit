// @vitest-environment happy-dom
import { createApp, h, nextTick, ref, type App, type Slots } from 'vue';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { ServiceResp } from '@/gen/proto/orbit/v1/service/service';
import i18n from '@/i18n';

const { stopMock, routerPushMock, toastSuccessMock } = vi.hoisted(() => ({
  stopMock: vi.fn(),
  routerPushMock: vi.fn(),
  toastSuccessMock: vi.fn(),
}));

vi.mock('vue-router', () => ({
  useRouter: () => ({
    push: routerPushMock,
  }),
}));

vi.mock('@/api/application/application', () => ({
  applicationApi: {
    stop: stopMock,
  },
}));

vi.mock('@/composables/useToast', () => ({
  useToast: () => ({
    success: toastSuccessMock,
    error: vi.fn(),
  }),
}));

vi.mock('@/components/ui/AppDialog.vue', () => ({
  default: (props: { open?: boolean; title?: string }, { slots }: { slots: Slots }) =>
    props.open
      ? h('div', { class: 'mock-dialog', 'data-title': props.title }, [
          slots.default?.(),
          slots.footer?.(),
        ])
      : null,
}));

import ServiceStopDialog from './ServiceStopDialog.vue';

type StopDialogExpose = {
  open: (service: ServiceResp) => void;
  close: () => void;
};

let app: App | undefined;
let target: HTMLDivElement | undefined;

function sampleService(overrides: Partial<ServiceResp> = {}): ServiceResp {
  return {
    id: 'svc-1',
    application_id: 'app-1',
    application_name: 'Web App',
    application_code: 'web',
    application_kind: 'standard',
    code: 'web-default',
    version_id: 'ver-1',
    version_label: 'v1',
    status: 'running',
    pending_deploy: false,
    effective_plan_hash: 'hash-1',
    active_deployment: false,
    deployment_directory: '/srv/orbit/deployment/web-default',
    directory_target_revision: 1,
    runtime_directory: '/srv/orbit/deployment/web-default',
    runtime_target_revision: 1,
    env: [],
    components: [],
    effective_error: '',
    created_at: '2026-12-16T00:00:00Z',
    updated_at: '2026-12-16T00:00:00Z',
    ...overrides,
  };
}

async function flushPromises() {
  await Promise.resolve();
  await Promise.resolve();
  await nextTick();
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

async function mountDialog() {
  const dialogRef = ref<StopDialogExpose>();
  const onStopped = vi.fn();
  target = document.createElement('div');
  document.body.append(target);
  app = createApp({
    render: () =>
      h(ServiceStopDialog, {
        ref: dialogRef,
        projectId: 'proj-1',
        onStopped,
      }),
  }).use(i18n);
  app.mount(target);
  await flushPromises();
  if (!dialogRef.value) {
    throw new Error('ServiceStopDialog ref not mounted');
  }
  return { root: target, dialog: dialogRef.value, onStopped };
}

afterEach(() => {
  app?.unmount();
  target?.remove();
  app = undefined;
  target = undefined;
  vi.clearAllMocks();
});

describe('ServiceStopDialog', () => {
  it('stops service with remove_volumes and redirects when deployment_id is returned or emits stopped otherwise', async () => {
    stopMock.mockResolvedValueOnce({ deployment_id: 'dep-stop-9' }).mockResolvedValueOnce({});

    const { root, dialog, onStopped } = await mountDialog();
    dialog.open(sampleService());
    await nextTick();

    const checkbox = root.querySelector<HTMLInputElement>('input[type="checkbox"]');
    if (!checkbox) {
      throw new Error('Remove volumes checkbox not found');
    }
    checkbox.checked = true;
    checkbox.dispatchEvent(new Event('change'));
    await nextTick();

    findButton(root, i18n.global.t('common.stop')).click();
    await flushPromises();

    expect(stopMock).toHaveBeenCalledWith('proj-1', 'app-1', {
      service_id: 'svc-1',
      remove_volumes: true,
    });
    expect(toastSuccessMock).toHaveBeenCalledWith(i18n.global.t('service.toast.stopQueued'));
    expect(routerPushMock).toHaveBeenCalledWith('/p/proj-1/deployment/dep-stop-9');
    expect(onStopped).not.toHaveBeenCalled();

    dialog.open(sampleService());
    await nextTick();
    findButton(root, i18n.global.t('common.stop')).click();
    await flushPromises();

    expect(onStopped).toHaveBeenCalledTimes(1);
  });

  it('keeps dialog open and shows inline error when stop fails', async () => {
    stopMock.mockRejectedValue(new Error('stop denied'));

    const { root, dialog } = await mountDialog();
    dialog.open(sampleService());
    await nextTick();

    findButton(root, i18n.global.t('common.stop')).click();
    await flushPromises();

    expect(root.querySelector('.mock-dialog')).not.toBeNull();
    expect(root.textContent).toContain('stop denied');
  });
});
