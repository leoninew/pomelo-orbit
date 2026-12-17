// @vitest-environment happy-dom
import { createApp, h, nextTick, ref, type App } from 'vue';
import { afterEach, describe, expect, it, vi } from 'vitest';
import i18n from '@/i18n';
import SelectControl from './SelectControl.vue';

let app: App | undefined;
let target: HTMLDivElement | undefined;

async function mount(view: () => ReturnType<typeof h>) {
  target = document.createElement('div');
  document.body.append(target);
  app = createApp({ render: view }).use(i18n);
  app.mount(target);
  await nextTick();
  return target;
}

afterEach(() => {
  app?.unmount();
  target?.remove();
  app = undefined;
  target = undefined;
});

describe('SelectControl', () => {
  it('hides reset button and gap-10 when disabled or equal to resetValue, and resets otherwise', async () => {
    const value = ref('all');
    const disabled = ref(false);
    const onUpdate = vi.fn((next: string | number) => {
      value.value = String(next);
    });

    const root = await mount(() =>
      h(SelectControl, {
        id: 'status-select',
        class: 'outer-class',
        'aria-label': 'Status',
        'aria-describedby': 'status-err',
        invalid: true,
        disabled: disabled.value,
        modelValue: value.value,
        resetValue: 'all',
        options: [
          { value: 'all', label: 'All' },
          { value: 'active', label: 'Active' },
        ],
        'onUpdate:modelValue': onUpdate,
      })
    );

    const wrapper = root.querySelector('.outer-class');
    expect(wrapper).not.toBeNull();
    const trigger = root.querySelector<HTMLButtonElement>('#status-select');
    expect(trigger?.getAttribute('aria-label')).toBe('Status');
    expect(trigger?.getAttribute('aria-describedby')).toBe('status-err');
    expect(trigger?.getAttribute('aria-invalid')).toBe('true');
    expect(trigger?.classList.contains('outer-class')).toBe(false);
    expect(trigger?.classList.contains('gap-10')).toBe(false);
    expect(root.querySelector('.app-clear-button')).toBeNull();

    value.value = 'active';
    await nextTick();
    expect(trigger?.classList.contains('gap-10')).toBe(true);
    const resetBtn = root.querySelector<HTMLButtonElement>('.app-clear-button');
    expect(resetBtn).not.toBeNull();

    disabled.value = true;
    await nextTick();
    expect(trigger?.classList.contains('gap-10')).toBe(false);
    expect(root.querySelector('.app-clear-button')).toBeNull();

    disabled.value = false;
    await nextTick();
    root.querySelector<HTMLButtonElement>('.app-clear-button')?.click();
    await nextTick();
    expect(onUpdate).toHaveBeenCalledWith('all');
    expect(value.value).toBe('all');
  });
});
