// @vitest-environment happy-dom
import type { editor } from 'monaco-editor';
import { createApp, h, nextTick, reactive, shallowReactive, type SetupContext } from 'vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { LogState } from '@/composables/useLogStream';
import i18n from '@/i18n';
import LogView from './LogView.vue';

const { mountTrigger } = vi.hoisted(() => ({
  mountTrigger: {
    emitMount: undefined as ((ed: editor.IStandaloneCodeEditor) => void) | undefined,
  },
}));

vi.mock('@/components/ui/MonacoEditor.vue', () => ({
  default: (props: Record<string, unknown>, { attrs }: SetupContext) => {
    mountTrigger.emitMount = attrs.onMount as
      ((ed: editor.IStandaloneCodeEditor) => void) | undefined;
    return h('div', { 'data-testid': 'monaco', 'data-initial': props['model-value'] });
  },
}));

function createFakeEditor() {
  let scrollTop = 0;
  let scrollHeight = 400;
  let text = '';
  let scrollHandler:
    ((event: { scrollTopChanged: boolean; scrollHeightChanged: boolean }) => void) | undefined;
  const dispose = vi.fn();

  const model = {
    setValue: vi.fn((val: string) => {
      text = val;
    }),
    setEOL: vi.fn(),
    getValueLength: vi.fn(() => text.length),
    getPositionAt: vi.fn(() => ({ lineNumber: 1, column: 1 })),
    applyEdits: vi.fn(),
  };

  const ed = {
    updateOptions: vi.fn(),
    getModel: vi.fn(() => model),
    getScrollTop: vi.fn(() => scrollTop),
    getScrollHeight: vi.fn(() => scrollHeight),
    getLayoutInfo: vi.fn(() => ({ height: 200 })),
    setScrollTop: vi.fn((val: number) => {
      scrollTop = val;
      scrollHandler?.({ scrollTopChanged: true, scrollHeightChanged: false });
    }),
    getVisibleRanges: vi.fn(() => [{ startLineNumber: 20 }]),
    getTopForLineNumber: vi.fn((line: number) => (line - 1) * 20),
    saveViewState: vi.fn(() => ({ saved: true })),
    restoreViewState: vi.fn(),
    getAction: vi.fn(() => ({ run: vi.fn() })),
    onDidScrollChange: vi.fn(
      (cb: (event: { scrollTopChanged: boolean; scrollHeightChanged: boolean }) => void) => {
        scrollHandler = cb;
        return { dispose };
      }
    ),
  };

  return {
    ed: ed as unknown as editor.IStandaloneCodeEditor,
    model,
    dispose,
    setScrollTopRaw(val: number) {
      scrollTop = val;
    },
    setScrollHeight(val: number) {
      scrollHeight = val;
    },
    triggerScroll(event: { scrollTopChanged: boolean; scrollHeightChanged: boolean }) {
      scrollHandler?.(event);
    },
  };
}

function makeState(overrides: Partial<LogState> = {}): LogState {
  const state = shallowReactive<LogState>({
    text: '',
    status: 'waiting',
    taskStatus: '',
    gap: false,
    truncated: false,
    follow: true,
    viewState: null,
    version: 0,
    patch: null,
    removedLines: 0,
    setFollow(value: boolean) {
      state.follow = value;
    },
    saveViewState(value: editor.ICodeEditorViewState | null) {
      state.viewState = value;
    },
    ...overrides,
  });
  return state;
}

describe('LogView', () => {
  let container: HTMLDivElement;
  let unmount: (() => void) | undefined;

  beforeEach(() => {
    mountTrigger.emitMount = undefined;
    container = document.createElement('div');
    document.body.appendChild(container);
  });

  afterEach(() => {
    unmount?.();
    unmount = undefined;
    container.remove();
  });

  function mountLogView(state: LogState) {
    const host = reactive<{ state?: LogState }>({ state });
    const app = createApp({ render: () => h(LogView, { state: host.state }) });
    app.use(i18n);
    app.mount(container);
    unmount = () => app.unmount();
    return host;
  }

  it('sets LF EOL on mount and setValue, preserves follow on non-vertical scroll, and adjusts merged removedLines', async () => {
    const state = makeState({ text: 'line1\n', status: 'streaming', follow: true, version: 1 });
    mountLogView(state);

    const fake = createFakeEditor();
    mountTrigger.emitMount?.(fake.ed);
    await nextTick();

    expect(fake.model.setEOL).toHaveBeenCalledWith(0);

    // Non-vertical scrollHeight change should keep follow=true and scroll to bottom.
    fake.setScrollHeight(600);
    fake.setScrollTopRaw(0);
    fake.triggerScroll({ scrollTopChanged: false, scrollHeightChanged: true });
    await nextTick();
    expect(state.follow).toBe(true);
    expect(fake.ed.setScrollTop).toHaveBeenLastCalledWith(600);

    // Real vertical user scroll away from bottom turns follow off.
    fake.setScrollTopRaw(100);
    fake.triggerScroll({ scrollTopChanged: true, scrollHeightChanged: false });
    expect(state.follow).toBe(false);

    // Merged version jump (version 1 -> 4) with cumulative removedLines=5 adjusts scroll offset accurately.
    state.text = 'line6\nline7\n';
    state.removedLines = 5;
    state.patch = { append: 'line7\n', removedChars: 6, removedLines: 1 };
    state.version = 4;
    await nextTick();
    await nextTick();

    expect(fake.model.setValue).toHaveBeenLastCalledWith('line6\nline7\n');
    expect(fake.model.setEOL).toHaveBeenLastCalledWith(0);
    // visibleLine=20, removedDelta=5 => targetLine=15 => top=14*20=280; lineOffset=(19*20)-100=280 => scrollTop=0
    expect(fake.ed.setScrollTop).toHaveBeenLastCalledWith(0);
  });

  it('renders accessible live status overlay when text is empty', async () => {
    const state = makeState({ text: '', status: 'waiting' });
    mountLogView(state);

    await nextTick();
    const status = container.querySelector('[role="status"]');
    expect(status?.getAttribute('aria-live')).toBe('polite');
    expect(status?.textContent?.trim()).toBe(i18n.global.t('logs.waiting'));
  });
});
