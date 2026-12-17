// @vitest-environment happy-dom
import { createApp, h, nextTick, type SetupContext } from 'vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { MCPAccessTokenResp } from '@/gen/proto/orbit/v1/auth/auth';
import i18n from '@/i18n';
import MCPAccessTokensPage from './MCPAccessTokensPage.vue';

const {
  mockListTokens,
  mockCreateToken,
  mockRevokeToken,
  mockToastSuccess,
  mockToastError,
  dialogProps,
} = vi.hoisted(() => ({
  mockListTokens: vi.fn(),
  mockCreateToken: vi.fn(),
  mockRevokeToken: vi.fn(),
  mockToastSuccess: vi.fn(),
  mockToastError: vi.fn(),
  dialogProps: {} as Record<string, Record<string, unknown>>,
}));

vi.mock('@/api/auth/auth', () => ({
  authApi: {
    listMcpAccessTokens: mockListTokens,
    createMcpAccessToken: mockCreateToken,
    revokeMcpAccessToken: mockRevokeToken,
  },
}));

vi.mock('@/composables/useToast', () => ({
  useToast: () => ({
    success: mockToastSuccess,
    error: mockToastError,
  }),
}));

vi.mock('reka-ui', () => ({
  ToolbarRoot: (_props: Record<string, unknown>, { attrs, slots }: SetupContext) =>
    h('div', { role: 'toolbar', 'aria-label': attrs['aria-label'] }, slots.default?.()),
}));

vi.mock('@/components/ui/SearchControl.vue', () => ({
  default: () => h('div', { 'data-testid': 'search' }),
}));

vi.mock('@/components/ui/AppLoadingState.vue', () => ({
  default: () => h('div', { 'data-testid': 'loading' }, 'loading'),
}));

vi.mock('@/components/ui/AppEmptyState.vue', () => ({
  default: () => h('div', { 'data-testid': 'empty' }, 'empty'),
}));

vi.mock('@/components/ui/AppTableTime.vue', () => ({
  default: (props: { time?: string }) => h('span', props.time ?? ''),
}));

vi.mock('./components/MCPAccessTokenValue.vue', () => ({
  default: (props: { value?: string }) => h('span', props.value ?? '-'),
}));

vi.mock('@/components/ui/AppInput.vue', () => ({
  default: (props: Record<string, unknown>, { attrs }: SetupContext) => {
    const onUpdate = attrs['onUpdate:modelValue'] as ((val: string) => void) | undefined;
    const onInput = attrs.onInput as ((event: Event) => void) | undefined;
    return h('input', {
      id: attrs.id,
      value: props.modelValue,
      disabled: Boolean(props.disabled),
      'aria-describedby': attrs['aria-describedby'],
      'aria-invalid': attrs['aria-invalid'],
      onInput: (event: Event) => {
        onUpdate?.((event.target as HTMLInputElement).value);
        onInput?.(event);
      },
    });
  },
}));

vi.mock('@/components/ui/SelectControl.vue', () => ({
  default: () => h('div', { 'data-testid': 'expiry-select' }),
}));

vi.mock('@/components/ui/AppDialog.vue', () => ({
  default: (props: Record<string, unknown>, { attrs, slots }: SetupContext) => {
    const title = String(props.title ?? '');
    dialogProps[title] = { ...props, ...attrs };
    return props.open
      ? h('div', { 'data-dialog': title }, [slots.default?.(), slots.footer?.()])
      : null;
  },
}));

vi.mock('@/components/ui/AppDialogActions.vue', () => ({
  default: (props: Record<string, unknown>, { attrs }: SetupContext) => {
    const onCancel = attrs.onCancel as (() => void) | undefined;
    const onConfirm = attrs.onConfirm as (() => void) | undefined;
    return h('div', [
      h(
        'button',
        { type: 'button', 'data-testid': 'dialog-cancel', onClick: () => onCancel?.() },
        'cancel'
      ),
      h(
        'button',
        {
          type: 'button',
          'data-testid': 'dialog-confirm',
          disabled: Boolean(props.busy),
          onClick: () => onConfirm?.(),
        },
        String(props['confirm-label'] ?? 'confirm')
      ),
    ]);
  },
}));

function makeToken(id = 'tok-1', name = 'Local Codex'): MCPAccessTokenResp {
  return {
    id,
    name,
    token: 'orbit_mcp_pat_example_token_1234',
    created_at: '2026-12-17T00:00:00Z',
    expires_at: '',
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

describe('MCPAccessTokensPage', () => {
  let container: HTMLDivElement;
  let unmount: (() => void) | undefined;

  beforeEach(() => {
    vi.resetAllMocks();
    for (const key of Object.keys(dialogProps)) {
      delete dialogProps[key];
    }
    container = document.createElement('div');
    document.body.appendChild(container);
  });

  afterEach(() => {
    unmount?.();
    unmount = undefined;
    container.remove();
  });

  function mountPage() {
    const app = createApp({ render: () => h(MCPAccessTokensPage) });
    app.use(i18n);
    app.mount(container);
    unmount = () => app.unmount();
  }

  it('shows inline retry when initial load fails', async () => {
    mockListTokens
      .mockRejectedValueOnce(new Error('load boom'))
      .mockResolvedValueOnce({ items: [makeToken()] });

    mountPage();
    await flush();

    expect(container.querySelector('[role="alert"]')?.textContent).toContain('load boom');
    const retryBtn = Array.from(container.querySelectorAll('button')).find(
      (btn) => btn.textContent?.trim() === i18n.global.t('common.retry')
    );
    retryBtn?.click();
    await flush();

    expect(mockListTokens).toHaveBeenCalledTimes(2);
    expect(container.textContent).toContain('Local Codex');
  });

  it('validates create form with aria-describedby, blocks close while busy, and isolates background refresh error', async () => {
    mockListTokens
      .mockResolvedValueOnce({ items: [] })
      .mockRejectedValueOnce(new Error('refresh failed'));
    const createDeferred = deferred<MCPAccessTokenResp>();
    mockCreateToken.mockReturnValueOnce(createDeferred.promise);

    mountPage();
    await flush();

    const createBtn = Array.from(container.querySelectorAll('button')).find((btn) =>
      btn.textContent?.includes(i18n.global.t('mcpAccessTokens.create'))
    );
    createBtn?.click();
    await nextTick();

    const form = container.querySelector('form') as HTMLFormElement;
    form.dispatchEvent(new Event('submit', { cancelable: true }));
    await nextTick();

    const nameInput = container.querySelector('#mcp-token-name') as HTMLInputElement;
    expect(nameInput.getAttribute('aria-describedby')).toBe('mcp-token-name-error');
    expect(container.querySelector('#mcp-token-name-error')?.getAttribute('role')).toBe('alert');

    nameInput.value = 'CI Runner';
    nameInput.dispatchEvent(new Event('input'));
    await nextTick();
    form.dispatchEvent(new Event('submit', { cancelable: true }));
    await nextTick();

    const createTitle = i18n.global.t('mcpAccessTokens.createDialogTitle');
    const onUpdateOpen = dialogProps[createTitle]['onUpdate:open'] as (open: boolean) => void;
    onUpdateOpen(false);
    await nextTick();
    expect(dialogProps[createTitle].open).toBe(true);
    expect(createBtn?.disabled).toBe(true);

    createDeferred.resolve(makeToken('tok-2', 'CI Runner'));
    await flush();

    expect(dialogProps[createTitle].open).toBe(false);
    expect(mockToastSuccess).toHaveBeenCalledWith(i18n.global.t('mcpAccessTokens.createSuccess'));
    expect(container.querySelector('[data-testid="loading"]')).toBeNull();
    expect(container.textContent).toContain('CI Runner');
  });

  it('clears pending revoke error when closing revoke dialog and revokes token cleanly', async () => {
    mockListTokens.mockResolvedValue({ items: [makeToken('tok-1', 'Local Codex')] });
    mockRevokeToken
      .mockRejectedValueOnce(new Error('revoke failed'))
      .mockResolvedValueOnce(undefined);

    mountPage();
    await flush();

    const revokeTitle = i18n.global.t('mcpAccessTokens.revokeDialogTitle');
    const rowRevokeBtn = container.querySelector(
      `button[aria-label="${i18n.global.t('mcpAccessTokens.revoke')}"]`
    ) as HTMLButtonElement;
    rowRevokeBtn.click();
    await nextTick();

    (container.querySelector('[data-testid="dialog-confirm"]') as HTMLButtonElement).click();
    await flush();
    expect(container.querySelector('[role="alert"]')?.textContent).toContain('revoke failed');

    const onUpdateOpen = dialogProps[revokeTitle]['onUpdate:open'] as (open: boolean) => void;
    onUpdateOpen(false);
    await nextTick();
    expect(dialogProps[revokeTitle].open).toBe(false);

    rowRevokeBtn.click();
    await nextTick();
    expect(container.querySelector('[role="alert"]')).toBeNull();

    (container.querySelector('[data-testid="dialog-confirm"]') as HTMLButtonElement).click();
    await flush();

    expect(mockRevokeToken).toHaveBeenLastCalledWith('tok-1', expect.any(AbortSignal));
    expect(mockToastSuccess).toHaveBeenCalledWith(i18n.global.t('mcpAccessTokens.revokeSuccess'));
  });
});
