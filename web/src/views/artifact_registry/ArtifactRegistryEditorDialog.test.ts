// @vitest-environment happy-dom
import { createApp, h, nextTick, reactive, type FunctionalComponent, type SetupContext } from 'vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { SelectOption } from '@/components/ui/SelectControl.vue';
import type { ArtifactRegistryResp } from '@/gen/proto/orbit/v1/artifact_registry/artifact_registry';
import i18n from '@/i18n';
import ArtifactRegistryEditorDialog from './ArtifactRegistryEditorDialog.vue';

const { mockCredList, mockCreate, mockUpdate, mockToastSuccess, selectProps, actionProps } =
  vi.hoisted(() => ({
    mockCredList: vi.fn(),
    mockCreate: vi.fn(),
    mockUpdate: vi.fn(),
    mockToastSuccess: vi.fn(),
    selectProps: { current: {} as Record<string, unknown> },
    actionProps: { current: {} as Record<string, unknown> },
  }));

vi.mock('@/api/credential/credential', () => ({
  credentialApi: {
    list: mockCredList,
  },
}));

vi.mock('@/api/artifact_registry/artifactRegistry', () => ({
  artifactRegistryApi: {
    create: mockCreate,
    update: mockUpdate,
  },
}));

vi.mock('@/composables/useToast', () => ({
  useToast: () => ({
    success: mockToastSuccess,
    error: vi.fn(),
  }),
}));

vi.mock('@/components/ui/AppDialog.vue', () => ({
  default: (props: { open?: boolean; title?: string }, { slots }: SetupContext) =>
    props.open
      ? h('div', { 'data-testid': 'dialog' }, [slots.default?.(), slots.footer?.()])
      : null,
}));

vi.mock('@/components/ui/AppDialogActions.vue', () => ({
  default: (props: Record<string, unknown>, { attrs }: SetupContext) => {
    actionProps.current = { ...props, ...attrs };
    const onConfirm = attrs.onConfirm as (() => void) | undefined;
    return h(
      'button',
      {
        type: 'button',
        'data-testid': 'confirm-btn',
        disabled: Boolean(props.busy) || Boolean(props['confirm-disabled']),
        onClick: () => onConfirm?.(),
      },
      String(props['confirm-label'] ?? 'confirm')
    );
  },
}));

vi.mock('@/components/ui/AppInput.vue', () => ({
  default: (props: Record<string, unknown>, { attrs }: SetupContext) => {
    const onUpdate = attrs['onUpdate:modelValue'] as ((val: string) => void) | undefined;
    return h('input', {
      ...attrs,
      value: props.modelValue,
      disabled: Boolean(props.disabled),
      onInput: (event: Event) => onUpdate?.((event.target as HTMLInputElement).value),
    });
  },
}));

vi.mock('@/components/ui/SelectControl.vue', () => ({
  default: (props: Record<string, unknown>, { attrs }: SetupContext) => {
    selectProps.current = { ...props, ...attrs };
    const onUpdate = attrs['onUpdate:modelValue'] as ((val: string) => void) | undefined;
    return h(
      'select',
      {
        'data-testid': 'credential-select',
        value: props.modelValue,
        disabled: Boolean(props.disabled),
        'aria-describedby': attrs['aria-describedby'],
        onChange: (event: Event) => onUpdate?.((event.target as HTMLSelectElement).value),
      },
      ((props.options as SelectOption[]) ?? []).map((opt) =>
        h('option', { value: opt.value }, opt.label)
      )
    );
  },
}));

function makeRegistry(overrides: Partial<ArtifactRegistryResp> = {}): ArtifactRegistryResp {
  return {
    id: 'reg-1',
    name: 'Build Registry',
    host: 'registry.example.com',
    namespace: 'team',
    credential_id: 'cred-deleted',
    credential_name: '',
    ...overrides,
  };
}

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason?: unknown) => void;
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

async function flush() {
  await new Promise((resolve) => setTimeout(resolve, 0));
  await nextTick();
}

describe('ArtifactRegistryEditorDialog', () => {
  let container: HTMLDivElement;
  let unmount: (() => void) | undefined;

  beforeEach(() => {
    vi.resetAllMocks();
    selectProps.current = {};
    actionProps.current = {};
    container = document.createElement('div');
    document.body.appendChild(container);
  });

  afterEach(() => {
    unmount?.();
    unmount = undefined;
    container.remove();
  });

  function mountDialog(initial: {
    open: boolean;
    projectId: string | null;
    registry?: ArtifactRegistryResp;
  }) {
    const savedEvents: Array<[ArtifactRegistryResp, boolean]> = [];
    const state = reactive({ ...initial });
    const app = createApp({
      render: () =>
        h(ArtifactRegistryEditorDialog, {
          open: state.open,
          projectId: state.projectId,
          registry: state.registry,
          'onUpdate:open': (value: boolean) => {
            state.open = value;
          },
          onSaved: (registry: ArtifactRegistryResp, isEdit: boolean) => {
            savedEvents.push([registry, isEdit]);
          },
        }),
    });
    app.use(i18n);
    const routerLinkStub: FunctionalComponent<{ to: unknown }> = (props, { slots }) =>
      h('a', { href: typeof props.to === 'string' ? props.to : '#' }, slots.default?.());
    app.component('RouterLink', routerLinkStub);
    app.mount(container);
    unmount = () => app.unmount();
    return { state, savedEvents };
  }

  it('resets credentialsLoading cleanly when closed mid-load so reopen is never stuck', async () => {
    const pendingFirst = deferred<{ items: Array<{ id: string; name: string }>; pages: number }>();
    mockCredList
      .mockReturnValueOnce(pendingFirst.promise)
      .mockResolvedValueOnce({ items: [{ id: 'cred-1', name: 'Registry Cred' }], pages: 1 });

    const { state } = mountDialog({ open: true, projectId: 'proj-1' });
    await nextTick();
    expect(actionProps.current['confirm-disabled']).toBe(true);

    state.open = false;
    await nextTick();

    pendingFirst.resolve({ items: [{ id: 'cred-stale', name: 'Stale' }], pages: 1 });
    await flush();

    state.open = true;
    await flush();

    expect(actionProps.current['confirm-disabled']).toBe(false);
    expect(selectProps.current.options).toEqual([{ value: 'cred-1', label: 'Registry Cred' }]);
  });

  it('shows inline retry and links aria-describedby when loading credentials fails', async () => {
    mockCredList
      .mockRejectedValueOnce(new Error('cred boom'))
      .mockResolvedValueOnce({ items: [{ id: 'cred-1', name: 'Recovered' }], pages: 1 });

    mountDialog({ open: true, projectId: 'proj-1' });
    await flush();

    const alert = container.querySelector('[role="alert"]');
    expect(alert?.textContent).toContain('cred boom');
    const select = container.querySelector('[data-testid="credential-select"]');
    expect(select?.getAttribute('aria-describedby')).toBe(alert?.id);

    const retryButton = Array.from(container.querySelectorAll('button')).find(
      (btn) => btn.textContent?.trim() === i18n.global.t('common.retry')
    );
    retryButton?.click();
    await flush();

    expect(mockCredList).toHaveBeenCalledTimes(2);
    expect(selectProps.current.options).toEqual([{ value: 'cred-1', label: 'Recovered' }]);
  });

  it('provides fallback label for deleted credential in edit mode and supports form submit', async () => {
    mockCredList.mockResolvedValueOnce({
      items: [{ id: 'cred-2', name: 'Active Cred' }],
      pages: 1,
    });
    const updated = makeRegistry({ name: 'Updated Registry', credential_id: 'cred-deleted' });
    mockUpdate.mockResolvedValueOnce(updated);

    const { savedEvents } = mountDialog({
      open: true,
      projectId: 'proj-1',
      registry: makeRegistry(),
    });
    await flush();

    expect(selectProps.current.options).toEqual([
      {
        value: 'cred-deleted',
        label: i18n.global.t('artifactRegistry.deletedCredentialFallback'),
      },
      { value: 'cred-2', label: 'Active Cred' },
    ]);

    const form = container.querySelector('form') as HTMLFormElement;
    form.dispatchEvent(new Event('submit', { cancelable: true }));
    await flush();

    expect(mockUpdate).toHaveBeenCalledWith(
      'proj-1',
      'reg-1',
      {
        name: 'Build Registry',
        host: 'registry.example.com',
        namespace: 'team',
        credential_id: 'cred-deleted',
      },
      expect.any(AbortSignal)
    );
    expect(savedEvents).toEqual([[updated, true]]);
  });
});
