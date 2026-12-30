// @vitest-environment happy-dom
import { createApp, h, nextTick, ref, type App } from 'vue';
import { afterEach, describe, expect, it, vi } from 'vitest';
import i18n from '@/i18n';
import AppInput from './AppInput.vue';
import AppTextarea from './AppTextarea.vue';
import ComboboxSelect, { type ComboboxOption } from './ComboboxSelect.vue';
import SearchControl from './SearchControl.vue';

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

function clearButton(root: ParentNode, key = 'common.clearInput') {
  const button = root.querySelector<HTMLButtonElement>(
    `button[aria-label="${i18n.global.t(key)}"]`
  );
  if (!button) {
    throw new Error(`Clear or reset button is missing: ${key}`);
  }
  return button;
}

function element<T extends Element>(root: ParentNode, selector: string): T {
  const result = root.querySelector<T>(selector);
  if (!result) {
    throw new Error(`Field element is missing: ${selector}`);
  }
  return result;
}

afterEach(() => {
  app?.unmount();
  target?.remove();
  app = undefined;
  target = undefined;
});

describe('shared field interactions', () => {
  it('clears search and runs the unfiltered query', async () => {
    const value = ref('api');
    const onSearch = vi.fn();
    const root = await mount(() =>
      h(SearchControl, {
        modelValue: value.value,
        onSearch,
        'onUpdate:modelValue': (next: string) => {
          value.value = next;
        },
      })
    );
    clearButton(root, 'common.clearSearch').click();
    await nextTick();
    expect(value.value).toBe('');
    expect(onSearch).toHaveBeenCalledTimes(1);
  });

  it('handles Enter as search and prevents the containing form from submitting', async () => {
    const onSearch = vi.fn();
    const root = await mount(() => h(SearchControl, { modelValue: 'api', onSearch }));
    const enter = new KeyboardEvent('keydown', {
      key: 'Enter',
      bubbles: true,
      cancelable: true,
    });
    element<HTMLInputElement>(root, 'input').dispatchEvent(enter);
    expect(onSearch).toHaveBeenCalledTimes(1);
    expect(enter.defaultPrevented).toBe(true);
  });

  it('clears a text field without submitting its form', async () => {
    const value = ref('api');
    const onInput = vi.fn();
    const onSubmit = vi.fn();
    const root = await mount(() =>
      h('form', { onSubmit }, [
        h(AppInput, {
          id: 'name',
          modelValue: value.value,
          'onUpdate:modelValue': (next: string | number) => {
            value.value = String(next);
          },
          onInput,
          required: true,
          maxlength: 30,
          'aria-invalid': 'true',
          'aria-describedby': 'name-error',
        }),
      ])
    );
    const input = element<HTMLInputElement>(root, 'input');
    expect(input.id).toBe('name');
    expect(input.required).toBe(true);
    expect(input.maxLength).toBe(30);
    expect(input.getAttribute('aria-invalid')).toBe('true');
    expect(input.getAttribute('aria-describedby')).toBe('name-error');
    clearButton(root).click();
    await nextTick();
    expect(value.value).toBe('');
    expect(input.value).toBe('');
    expect(onInput).toHaveBeenCalledTimes(1);
    expect(onInput.mock.calls[0]?.[0].target).toBe(input);
    expect(onSubmit).not.toHaveBeenCalled();
    expect(root.querySelector('.app-clear-button')).toBeNull();
  });

  it('preserves number input conversion and clears zero as an empty value', async () => {
    const value = ref<string | number>(0);
    const root = await mount(() =>
      h(AppInput, {
        type: 'number',
        modelValue: value.value,
        modelModifiers: { number: true },
        min: 0,
        max: 10,
        'onUpdate:modelValue': (next: string | number) => {
          value.value = next;
        },
      })
    );
    const input = element<HTMLInputElement>(root, 'input');
    input.value = '3';
    input.dispatchEvent(new Event('input', { bubbles: true }));
    await nextTick();
    expect(value.value).toBe(3);
    expect(input.min).toBe('0');
    expect(input.max).toBe('10');
    value.value = 0;
    await nextTick();
    clearButton(root).click();
    await nextTick();
    expect(value.value).toBe('');
    expect(input.value).toBe('');
  });

  it('allows credential fields to omit clearing while keeping a trailing action', async () => {
    const value = ref('password');
    const visible = ref(false);
    const onSubmit = vi.fn();
    const root = await mount(() =>
      h('form', { onSubmit }, [
        h(
          AppInput,
          {
            modelValue: value.value,
            clearable: false,
            type: visible.value ? 'text' : 'password',
            autocomplete: 'current-password',
            'onUpdate:modelValue': (next: string | number) => {
              value.value = String(next);
            },
          },
          {
            trailing: () =>
              h(
                'button',
                {
                  type: 'button',
                  onClick: () => {
                    visible.value = !visible.value;
                  },
                },
                i18n.global.t(visible.value ? 'login.hidePassword' : 'login.showPassword')
              ),
          }
        ),
      ])
    );
    const input = element<HTMLInputElement>(root, 'input');
    const toggle = element<HTMLButtonElement>(root, 'button');
    expect(root.querySelector('.app-clear-button')).toBeNull();
    expect(input.autocomplete).toBe('current-password');
    expect(input.type).toBe('password');
    toggle.click();
    await nextTick();
    expect(input.type).toBe('text');
    expect(input.value).toBe('password');
    toggle.click();
    await nextTick();
    expect(input.type).toBe('password');
    expect(input.value).toBe('password');
    expect(onSubmit).not.toHaveBeenCalled();
  });

  it('clears multiline text', async () => {
    const value = ref('line 1\nline 2');
    const onInput = vi.fn();
    const root = await mount(() =>
      h(AppTextarea, {
        modelValue: value.value,
        rows: 5,
        onInput,
        'onUpdate:modelValue': (next: string) => {
          value.value = next;
        },
      })
    );
    const textarea = element<HTMLTextAreaElement>(root, 'textarea');
    expect(textarea.getAttribute('rows')).toBe('5');
    clearButton(root).click();
    await nextTick();
    expect(value.value).toBe('');
    expect(onInput).toHaveBeenCalledTimes(1);
  });

  it('syncs combobox displayed label without emitting search until user types', async () => {
    const value = ref('cred-1');
    const options = ref<ComboboxOption[]>([]);
    const onSearch = vi.fn();
    const root = await mount(() =>
      h(ComboboxSelect, {
        modelValue: value.value,
        options: options.value,
        placeholder: '不使用凭据',
        portal: false,
        onSearch,
        'onUpdate:modelValue': (next: string | number) => {
          value.value = String(next);
        },
      })
    );
    const input = element<HTMLInputElement>(root, 'input');
    expect(input.value).toBe('');
    expect(onSearch).not.toHaveBeenCalled();

    options.value = [{ value: 'cred-1', label: 'Gitea Token' }];
    await nextTick();
    expect(input.value).toBe('Gitea Token');
    expect(onSearch).not.toHaveBeenCalled();

    input.value = 'github';
    input.dispatchEvent(new Event('input', { bubbles: true }));
    await nextTick();
    expect(onSearch).toHaveBeenCalledTimes(1);
    expect(onSearch).toHaveBeenCalledWith('github');

    clearButton(root, 'common.clearSelection').click();
    await nextTick();
    expect(value.value).toBe('');
    expect(input.value).toBe('');
    expect(onSearch).toHaveBeenLastCalledWith('');
  });

  it('ignores Enter during IME composition in SearchControl', async () => {
    const onSearch = vi.fn();
    const root = await mount(() => h(SearchControl, { modelValue: 'api', onSearch }));
    const input = element<HTMLInputElement>(root, 'input');

    const composingEnter = new KeyboardEvent('keydown', {
      key: 'Enter',
      isComposing: true,
      bubbles: true,
      cancelable: true,
    });
    input.dispatchEvent(composingEnter);
    expect(onSearch).not.toHaveBeenCalled();
    expect(composingEnter.defaultPrevented).toBe(false);
  });

  it('forwards combobox a11y attributes to the input and restores searchTerm when closed without selection', async () => {
    const value = ref('cred-1');
    const options = ref<ComboboxOption[]>([{ value: 'cred-1', label: 'Gitea Token' }]);
    const root = await mount(() =>
      h(ComboboxSelect, {
        id: 'cred-field',
        class: 'custom-anchor',
        'aria-label': 'Credential',
        'aria-describedby': 'cred-error',
        invalid: true,
        modelValue: value.value,
        options: options.value,
        portal: false,
      })
    );

    const anchor = element<HTMLElement>(root, '.app-combobox-anchor');
    const input = element<HTMLInputElement>(root, 'input');
    expect(anchor.classList.contains('custom-anchor')).toBe(true);
    expect(input.id).toBe('cred-field');
    expect(input.getAttribute('aria-label')).toBe('Credential');
    expect(input.getAttribute('aria-describedby')).toBe('cred-error');
    expect(input.getAttribute('aria-invalid')).toBe('true');

    // Open via trigger, type an unselected query, then close via trigger
    const toggle = element<HTMLButtonElement>(
      root,
      `button[aria-label="${i18n.global.t('common.toggleOptions')}"]`
    );
    toggle.click();
    await nextTick();
    input.value = 'unselected';
    input.dispatchEvent(new Event('input', { bubbles: true }));
    await nextTick();
    expect(input.value).toBe('unselected');

    toggle.click();
    await nextTick();
    expect(input.value).toBe('Gitea Token');
  });

  it('hides clear button at combobox resetValue and resets non-default selection back to it', async () => {
    const value = ref('__unconfigured__');
    const onSearch = vi.fn();
    const options: ComboboxOption[] = [
      { value: '__unconfigured__', label: '未配置' },
      { value: 'reg-1', label: 'Primary Registry' },
    ];
    const root = await mount(() =>
      h(ComboboxSelect, {
        modelValue: value.value,
        resetValue: '__unconfigured__',
        options,
        portal: false,
        onSearch,
        'onUpdate:modelValue': (next: string | number) => {
          value.value = String(next);
        },
      })
    );

    const input = element<HTMLInputElement>(root, 'input');
    expect(input.value).toBe('未配置');
    expect(root.querySelector('.app-clear-button')).toBeNull();

    value.value = 'reg-1';
    await nextTick();
    expect(input.value).toBe('Primary Registry');
    clearButton(root, 'common.clearSelection').click();
    await nextTick();
    expect(value.value).toBe('__unconfigured__');
    expect(input.value).toBe('未配置');
    expect(onSearch).toHaveBeenCalledWith('');
    expect(root.querySelector('.app-clear-button')).toBeNull();
  });
});
