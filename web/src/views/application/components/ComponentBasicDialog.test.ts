// @vitest-environment happy-dom
import { createApp, h, nextTick, type App, type Slots } from 'vue';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { VersionComponentResp } from '@/gen/proto/orbit/v1/application/version';
import i18n from '@/i18n';

const { createComponentMock, updateComponentBasicMock, toastSuccessMock } = vi.hoisted(() => ({
  createComponentMock: vi.fn(),
  updateComponentBasicMock: vi.fn(),
  toastSuccessMock: vi.fn(),
}));

vi.mock('@/api/application/application', () => ({
  applicationApi: {
    createVersionComponent: createComponentMock,
    updateVersionComponentBasic: updateComponentBasicMock,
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

vi.mock('@/components/ui/SelectControl.vue', () => ({
  default: (
    props: {
      id?: string;
      modelValue?: string;
      options: string[];
      invalid?: boolean;
    },
    { emit }: { emit: (event: string, value: string) => void }
  ) =>
    h(
      'select',
      {
        id: props.id,
        value: props.modelValue ?? '',
        'aria-invalid': props.invalid ? 'true' : undefined,
        onChange: (event: Event) =>
          emit('update:modelValue', (event.target as HTMLSelectElement).value),
      },
      [
        h('option', { value: '' }, '--'),
        ...props.options.map((option) => h('option', { value: option, key: option }, option)),
      ]
    ),
}));

import ComponentBasicDialog from './ComponentBasicDialog.vue';

let app: App | undefined;
let target: HTMLDivElement | undefined;

async function flushPromises() {
  await Promise.resolve();
  await Promise.resolve();
  await nextTick();
}

function setField(root: ParentNode, selector: string, value: string) {
  const el = root.querySelector<HTMLInputElement | HTMLTextAreaElement>(selector);
  if (!el) {
    throw new Error(`Field not found: ${selector}`);
  }
  el.value = value;
  el.dispatchEvent(new Event('input', { bubbles: true }));
}

afterEach(() => {
  app?.unmount();
  target?.remove();
  app = undefined;
  target = undefined;
  vi.clearAllMocks();
});

describe('ComponentBasicDialog', () => {
  it('validates pull_policy inline and submits entrypoint on component creation', async () => {
    const created: VersionComponentResp = {
      id: 'comp-1',
      version_id: 'ver-1',
      name: 'api',
      image: 'nginx:1.27',
      entrypoint: '/docker-entrypoint.sh',
      command: 'nginx -g "daemon off;"',
      pull_policy: 'always',
      restart_policy: 'unless-stopped',
      env: [],
      endpoints: [],
      mounts: [],
      dependencies: [],
      healthcheck: undefined,
      resources: undefined,
      tmpfs: [],
      ulimits: [],
      devices: [],
      group_add: [],
      created_at: '2026-12-16T00:00:00Z',
      updated_at: '2026-12-16T00:00:00Z',
    };
    createComponentMock.mockResolvedValue(created);
    const onSaved = vi.fn();

    target = document.createElement('div');
    document.body.append(target);
    app = createApp({
      render: () =>
        h(ComponentBasicDialog, {
          open: true,
          projectId: 'proj-1',
          versionId: 'ver-1',
          onSaved,
        }),
    }).use(i18n);
    app.mount(target);
    await flushPromises();

    const pullPolicySelect = target.querySelector<HTMLSelectElement>(
      '#component-basic-pull-policy'
    );
    if (!pullPolicySelect) {
      throw new Error('Pull policy select not found');
    }
    pullPolicySelect.value = '';
    pullPolicySelect.dispatchEvent(new Event('change'));
    await nextTick();

    const submitButton = Array.from(target.querySelectorAll('button')).find(
      (btn) => btn.textContent?.trim() === i18n.global.t('common.create')
    );
    submitButton?.click();
    await flushPromises();

    expect(createComponentMock).not.toHaveBeenCalled();
    expect(pullPolicySelect.getAttribute('aria-invalid')).toBe('true');
    expect(target.querySelector('#component-basic-pull-policy-error')).not.toBeNull();

    setField(target, '#component-basic-name', 'api');
    setField(target, '#component-basic-image', 'nginx:1.27');
    setField(target, '#component-basic-entrypoint', '/docker-entrypoint.sh');
    setField(target, '#component-basic-command', 'nginx -g "daemon off;"');
    pullPolicySelect.value = 'always';
    pullPolicySelect.dispatchEvent(new Event('change'));
    await nextTick();

    expect(target.querySelector('#component-basic-pull-policy-error')).toBeNull();
    submitButton?.click();
    await flushPromises();

    expect(createComponentMock).toHaveBeenCalledWith('proj-1', 'ver-1', {
      name: 'api',
      image: 'nginx:1.27',
      entrypoint: '/docker-entrypoint.sh',
      command: 'nginx -g "daemon off;"',
      pull_policy: 'always',
      restart_policy: 'unless-stopped',
      user: undefined,
      group_add: [],
    });
    expect(onSaved).toHaveBeenCalledWith(created);
    expect(toastSuccessMock).toHaveBeenCalledWith(i18n.global.t('application.toast.updateSuccess'));
  });
});
