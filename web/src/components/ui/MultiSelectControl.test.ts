// @vitest-environment happy-dom
import { createApp, h, nextTick, ref, type App } from 'vue';
import { afterEach, describe, expect, it, vi } from 'vitest';
import i18n from '@/i18n';
import MultiSelectControl from './MultiSelectControl.vue';
import type { SelectOptionValue } from './SelectControl.vue';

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

describe('MultiSelectControl', () => {
  it('renders selected labels in option order, forwards trigger attrs, and clears to empty array', async () => {
    const value = ref<SelectOptionValue[]>(['CNAME', 'A']);
    const disabled = ref(false);
    const onUpdate = vi.fn((next: SelectOptionValue[]) => {
      value.value = next;
    });

    const root = await mount(() =>
      h(MultiSelectControl, {
        id: 'record-types',
        class: 'outer-class',
        'aria-label': 'Type',
        placeholder: 'All',
        disabled: disabled.value,
        modelValue: value.value,
        options: [
          { value: 'A', label: 'A' },
          { value: 'CNAME', label: 'CNAME' },
        ],
        'onUpdate:modelValue': onUpdate,
      })
    );

    const wrapper = root.querySelector('.outer-class');
    expect(wrapper).not.toBeNull();
    const trigger = root.querySelector<HTMLButtonElement>('#record-types');
    expect(trigger?.getAttribute('aria-label')).toBe('Type');
    expect(trigger?.classList.contains('outer-class')).toBe(false);
    expect(trigger?.classList.contains('gap-10')).toBe(true);
    expect(trigger?.textContent?.trim()).toBe('A, CNAME');

    disabled.value = true;
    await nextTick();
    expect(trigger?.classList.contains('gap-10')).toBe(false);
    expect(root.querySelector('.app-clear-button')).toBeNull();

    disabled.value = false;
    await nextTick();
    root.querySelector<HTMLButtonElement>('.app-clear-button')?.click();
    await nextTick();
    expect(onUpdate).toHaveBeenCalledWith([]);
    expect(value.value).toEqual([]);
    expect(trigger?.textContent?.trim()).toBe('All');
    expect(root.querySelector('.app-clear-button')).toBeNull();
  });
});
