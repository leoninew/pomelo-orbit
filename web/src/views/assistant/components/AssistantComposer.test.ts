// @vitest-environment happy-dom
import { createApp, h, nextTick } from 'vue';
import { describe, expect, it, vi } from 'vitest';
import i18n from '@/i18n';
import AssistantComposer from './AssistantComposer.vue';

function mountComposer(props: {
  modelValue: string;
  pending?: boolean;
  disabled?: boolean;
  onSend?: () => void;
}) {
  const container = document.createElement('div');
  document.body.appendChild(container);
  const app = createApp({
    render: () =>
      h(AssistantComposer, {
        modelValue: props.modelValue,
        pending: props.pending ?? false,
        disabled: props.disabled ?? false,
        onSend: props.onSend,
      }),
  });
  app.use(i18n);
  app.mount(container);
  return {
    container,
    unmount() {
      app.unmount();
      container.remove();
    },
  };
}

describe('AssistantComposer', () => {
  it('ignores Enter during IME composition (isComposing or keyCode 229) and sends on plain Enter', async () => {
    const onSend = vi.fn();
    const view = mountComposer({ modelValue: 'hello', onSend });
    const textarea = view.container.querySelector('textarea') as HTMLTextAreaElement;

    const composingEvent = new KeyboardEvent('keydown', {
      key: 'Enter',
      isComposing: true,
      cancelable: true,
    });
    textarea.dispatchEvent(composingEvent);
    expect(onSend).not.toHaveBeenCalled();
    expect(composingEvent.defaultPrevented).toBe(false);

    const keyCode229Event = new KeyboardEvent('keydown', { key: 'Enter', cancelable: true });
    Object.defineProperty(keyCode229Event, 'keyCode', { value: 229 });
    textarea.dispatchEvent(keyCode229Event);
    expect(onSend).not.toHaveBeenCalled();
    expect(keyCode229Event.defaultPrevented).toBe(false);

    const shiftEnter = new KeyboardEvent('keydown', {
      key: 'Enter',
      shiftKey: true,
      cancelable: true,
    });
    textarea.dispatchEvent(shiftEnter);
    expect(onSend).not.toHaveBeenCalled();

    const plainEnter = new KeyboardEvent('keydown', { key: 'Enter', cancelable: true });
    textarea.dispatchEvent(plainEnter);
    await nextTick();
    expect(onSend).toHaveBeenCalledTimes(1);
    expect(plainEnter.defaultPrevented).toBe(true);
    view.unmount();
  });
});
