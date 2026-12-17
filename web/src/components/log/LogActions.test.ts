// @vitest-environment happy-dom
import { createApp, h, nextTick, reactive, type SetupContext } from 'vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { LogState } from '@/composables/useLogStream';
import i18n from '@/i18n';
import LogActions from './LogActions.vue';

vi.mock('@/components/ui/AppTooltip.vue', () => ({
  default: (props: { content?: string }, { slots }: SetupContext) =>
    h('span', { 'data-testid': 'tooltip', 'data-content': props.content }, slots.default?.()),
}));

function makeState(overrides: Partial<LogState> = {}): LogState {
  return {
    text: '',
    status: 'streaming',
    taskStatus: '',
    gap: false,
    truncated: false,
    follow: true,
    viewState: null,
    version: 0,
    patch: null,
    removedLines: 0,
    setFollow: vi.fn(),
    saveViewState: vi.fn(),
    ...overrides,
  };
}

describe('LogActions', () => {
  let container: HTMLDivElement;
  let unmount: (() => void) | undefined;

  beforeEach(() => {
    container = document.createElement('div');
    document.body.appendChild(container);
  });

  afterEach(() => {
    unmount?.();
    unmount = undefined;
    container.remove();
  });

  it('sets aria-pressed=false when state is absent, renders focusable AppTooltip on gap/truncated, and emits find/follow', async () => {
    let findCalls = 0;
    let followCalls = 0;
    const stateRef = reactive<{ value?: LogState }>({ value: undefined });

    const app = createApp({
      render: () =>
        h(LogActions, {
          state: stateRef.value,
          onFind: () => {
            findCalls += 1;
          },
          onFollow: () => {
            followCalls += 1;
          },
        }),
    });
    app.use(i18n);
    app.mount(container);
    unmount = () => app.unmount();

    await nextTick();
    const buttons = Array.from(container.querySelectorAll('button'));
    expect(buttons[1]?.getAttribute('aria-pressed')).toBe('false');
    expect(buttons[1]?.disabled).toBe(true);

    stateRef.value = makeState({ follow: true, gap: true });
    await nextTick();
    expect(buttons[1]?.getAttribute('aria-pressed')).toBe('true');
    expect(buttons[1]?.disabled).toBe(false);

    const tooltip = container.querySelector('[data-testid="tooltip"]');
    expect(tooltip?.getAttribute('data-content')).toBe(i18n.global.t('logs.gap'));
    const indicator = tooltip?.querySelector('[role="img"]');
    expect(indicator?.getAttribute('tabindex')).toBe('0');

    buttons[0]?.click();
    buttons[1]?.click();
    expect(findCalls).toBe(1);
    expect(followCalls).toBe(1);
  });
});
