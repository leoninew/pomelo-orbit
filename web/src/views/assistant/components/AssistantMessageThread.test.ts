// @vitest-environment happy-dom
import { createApp, h, nextTick, reactive, ref } from 'vue';
import { afterEach, describe, expect, it, vi } from 'vitest';
import i18n from '@/i18n';
import type { AssistantConversationMessage } from '../assistantTypes';
import AssistantMessageThread from './AssistantMessageThread.vue';

vi.mock('@/components/ui/MarkdownContent.vue', () => ({
  default: (props: { content?: string }) => h('div', { 'data-markdown': 'true' }, props.content),
}));

vi.mock('./AssistantMessageFooter.vue', () => ({
  default: () => h('div', { 'data-footer': 'true' }),
}));

function mountThread(initial: { messages: AssistantConversationMessage[]; canWrite: boolean }) {
  const state = reactive({ ...initial });
  const threadRef = ref<InstanceType<typeof AssistantMessageThread>>();
  const container = document.createElement('div');
  document.body.appendChild(container);
  const app = createApp({
    render: () =>
      h(AssistantMessageThread, {
        ref: threadRef,
        messages: state.messages,
        detailLoading: false,
        pending: false,
        canWrite: state.canWrite,
        toolActivity: [],
      }),
  });
  app.use(i18n);
  app.mount(container);
  return {
    container,
    state,
    threadRef,
    unmount() {
      app.unmount();
      container.remove();
    },
  };
}

describe('AssistantMessageThread', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('uses sticky-bottom auto-scroll and stops hijacking when user scrolls up', async () => {
    const rafCallbacks: FrameRequestCallback[] = [];
    vi.stubGlobal('requestAnimationFrame', (cb: FrameRequestCallback) => {
      rafCallbacks.push(cb);
      return rafCallbacks.length;
    });
    vi.stubGlobal('cancelAnimationFrame', vi.fn());

    const view = mountThread({
      messages: [{ id: 'm1', role: 'user', content: 'hi', tool_calls: [] }],
      canWrite: true,
    });

    const scrollEl = view.container.firstElementChild as HTMLElement;
    let scrollTopValue = 0;
    Object.defineProperty(scrollEl, 'scrollHeight', { value: 1000, configurable: true });
    Object.defineProperty(scrollEl, 'clientHeight', { value: 400, configurable: true });
    Object.defineProperty(scrollEl, 'scrollTop', {
      get: () => scrollTopValue,
      set: (value: number) => {
        scrollTopValue = value;
      },
      configurable: true,
    });

    await view.threadRef.value?.scrollIfSticky();
    rafCallbacks.shift()?.(16);
    expect(scrollTopValue).toBe(1000);

    scrollTopValue = 200;
    scrollEl.dispatchEvent(new Event('scroll'));
    await view.threadRef.value?.scrollIfSticky();
    expect(rafCallbacks).toHaveLength(0);
    expect(scrollTopValue).toBe(200);

    await view.threadRef.value?.scrollToBottom();
    rafCallbacks.shift()?.(16);
    expect(scrollTopValue).toBe(1000);

    view.unmount();
  });

  it('renders interrupted user badge, read-only empty copy, and isolates details open state by stable key', async () => {
    const view = mountThread({ messages: [], canWrite: false });

    expect(view.container.textContent).toContain(i18n.global.t('assistant.emptyReadOnly'));

    view.state.messages = [
      { id: 'c1:0', role: 'user', content: 'failed msg', tool_calls: [], interrupted: true },
      {
        id: 'c1:1',
        role: 'assistant',
        content: 'resp 1',
        tool_calls: [{ name: 'tool_a', arguments_json: '{}', result_json: '{}', is_error: false }],
      },
    ];
    await nextTick();

    expect(view.container.querySelector('[data-interrupted-badge]')?.textContent).toContain(
      i18n.global.t('assistant.messageInterrupted')
    );
    const details1 = view.container.querySelector('details') as HTMLDetailsElement;
    details1.open = true;

    view.state.messages = [
      {
        id: 'c2:0',
        role: 'assistant',
        content: 'resp 2',
        tool_calls: [{ name: 'tool_b', arguments_json: '{}', result_json: '{}', is_error: false }],
      },
    ];
    await nextTick();

    const details2 = view.container.querySelector('details') as HTMLDetailsElement;
    expect(details2.open).toBe(false);

    view.unmount();
  });
});
