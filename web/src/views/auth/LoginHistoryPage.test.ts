// @vitest-environment happy-dom
import { createApp, h, nextTick, type SetupContext } from 'vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { LoginHistoryResp } from '@/gen/proto/orbit/v1/auth/auth';
import i18n from '@/i18n';
import LoginHistoryPage from './LoginHistoryPage.vue';

const { mockListLoginHistory } = vi.hoisted(() => ({
  mockListLoginHistory: vi.fn(),
}));

vi.mock('@/api/auth/auth', () => ({
  authApi: {
    listLoginHistory: mockListLoginHistory,
  },
}));

vi.mock('reka-ui', () => ({
  ToolbarRoot: (_props: Record<string, unknown>, { attrs, slots }: SetupContext) =>
    h('div', { role: 'toolbar', 'aria-label': attrs['aria-label'] }, slots.default?.()),
}));

vi.mock('@/components/ui/SearchControl.vue', () => ({
  default: (props: Record<string, unknown>, { attrs }: SetupContext) => {
    const onUpdate = attrs['onUpdate:modelValue'] as ((val: string) => void) | undefined;
    const onSearch = attrs.onSearch as (() => void) | undefined;
    return h('div', [
      h('input', {
        'data-testid': 'search-input',
        value: props.modelValue,
        onInput: (event: Event) => onUpdate?.((event.target as HTMLInputElement).value),
      }),
      h(
        'button',
        { type: 'button', 'data-testid': 'search-btn', onClick: () => onSearch?.() },
        'search'
      ),
    ]);
  },
}));

vi.mock('@/components/ui/ListPagination.vue', () => ({
  default: (props: Record<string, unknown>, { attrs }: SetupContext) => {
    const onChangePage = attrs.onChangePage as ((page: number) => void) | undefined;
    return h('div', { 'data-testid': 'pagination' }, [
      h(
        'button',
        { type: 'button', 'data-testid': 'page-2', onClick: () => onChangePage?.(2) },
        String(props.current)
      ),
    ]);
  },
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

vi.mock('@/components/ui/AppTruncatedText.vue', () => ({
  default: (props: { text?: string }) => h('span', props.text ?? ''),
}));

vi.mock('@/components/ui/AppBadge.vue', () => ({
  default: (_props: Record<string, unknown>, { slots }: SetupContext) =>
    h('span', slots.default?.()),
}));

function makeRecord(overrides: Partial<LoginHistoryResp> = {}): LoginHistoryResp {
  return {
    id: 'rec-1',
    user_id: 'user-1',
    username: 'alice',
    ip_address: '',
    user_agent: 'Mozilla/5.0',
    success: true,
    login_at: '2026-12-17T00:00:00Z',
    ...overrides,
  };
}

async function flush() {
  await new Promise((resolve) => setTimeout(resolve, 0));
  await nextTick();
}

describe('LoginHistoryPage', () => {
  let container: HTMLDivElement;
  let unmount: (() => void) | undefined;

  beforeEach(() => {
    vi.resetAllMocks();
    container = document.createElement('div');
    document.body.appendChild(container);
  });

  afterEach(() => {
    unmount?.();
    unmount = undefined;
    container.remove();
  });

  function mountPage() {
    const app = createApp({ render: () => h(LoginHistoryPage) });
    app.use(i18n);
    app.mount(container);
    unmount = () => app.unmount();
  }

  it('renders inline retry on error, hides pagination, and falls back empty ip_address to dash', async () => {
    mockListLoginHistory
      .mockRejectedValueOnce(new Error('history failed'))
      .mockResolvedValueOnce({ items: [makeRecord({ ip_address: '' })], total: 1 });

    mountPage();
    await flush();

    expect(container.querySelector('[role="alert"]')?.textContent).toContain('history failed');
    expect(container.querySelector('[data-testid="pagination"]')).toBeNull();

    const retryBtn = Array.from(container.querySelectorAll('button')).find(
      (btn) => btn.textContent?.trim() === i18n.global.t('common.retry')
    );
    retryBtn?.click();
    await flush();

    expect(mockListLoginHistory).toHaveBeenCalledTimes(2);
    expect(container.querySelector('[data-testid="pagination"]')).not.toBeNull();
    const cells = Array.from(container.querySelectorAll('tbody td')).map((td) =>
      td.textContent?.trim()
    );
    expect(cells[2]).toBe('-');
  });

  it('isolates uncommitted search input when paginating and aborts in-flight fetch on unmount', async () => {
    let lastSignal: AbortSignal | undefined;
    mockListLoginHistory.mockImplementation((_params: unknown, signal?: AbortSignal) => {
      lastSignal = signal;
      return Promise.resolve({ items: [makeRecord({ ip_address: '127.0.0.1' })], total: 25 });
    });

    mountPage();
    await flush();

    const input = container.querySelector('[data-testid="search-input"]') as HTMLInputElement;
    input.value = 'uncommitted';
    input.dispatchEvent(new Event('input'));
    await nextTick();

    (container.querySelector('[data-testid="page-2"]') as HTMLButtonElement).click();
    await flush();

    expect(mockListLoginHistory).toHaveBeenLastCalledWith(
      { page: 2, per_page: 10, search: undefined },
      expect.any(AbortSignal)
    );

    mockListLoginHistory.mockImplementationOnce((_params: unknown, signal?: AbortSignal) => {
      lastSignal = signal;
      return new Promise(() => {});
    });
    (container.querySelector('[data-testid="search-btn"]') as HTMLButtonElement).click();
    await nextTick();

    unmount?.();
    unmount = undefined;
    expect(lastSignal?.aborted).toBe(true);
  });
});
