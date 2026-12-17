// @vitest-environment happy-dom
import { createApp, h, nextTick, ref, type App } from 'vue';
import { afterEach, describe, expect, it, vi } from 'vitest';
import i18n from '@/i18n';

vi.mock('@/components/ui/SelectControl.vue', () => ({
  default: (
    props: {
      id?: string;
      modelValue?: string;
      'model-value'?: string;
      options?: Array<{ value: string; label: string }>;
      resetValue?: string;
      'reset-value'?: string;
    },
    { emit }: { emit: (event: string, value: string) => void }
  ) =>
    h(
      'select',
      {
        id: props.id,
        'data-reset-value': props.resetValue ?? props['reset-value'],
        value: props.modelValue ?? props['model-value'],
        onChange: (event: Event) =>
          emit('update:modelValue', (event.target as HTMLSelectElement).value),
      },
      (props.options || []).map((option) => h('option', { value: option.value }, option.label))
    ),
}));

import DeploymentPullPolicyField from './DeploymentPullPolicyField.vue';

let app: App | undefined;
let target: HTMLDivElement | undefined;

afterEach(() => {
  app?.unmount();
  target?.remove();
  app = undefined;
  target = undefined;
  vi.clearAllMocks();
});

describe('DeploymentPullPolicyField', () => {
  it('renders pull policy label, options, reset value, and emits model updates', async () => {
    const policy = ref('missing');
    target = document.createElement('div');
    document.body.append(target);
    app = createApp({
      render: () =>
        h(DeploymentPullPolicyField, {
          modelValue: policy.value,
          'onUpdate:modelValue': (value: string) => {
            policy.value = value;
          },
        }),
    }).use(i18n);
    app.mount(target);
    await nextTick();

    const label = target.querySelector('label');
    const select = target.querySelector<HTMLSelectElement>('select');
    if (!label || !select) {
      throw new Error('Label or select control not found');
    }
    expect(label.getAttribute('for')).toBe(select.id);
    expect(select.getAttribute('data-reset-value')).toBe('missing');
    expect(Array.from(select.options).map((option) => option.value)).toEqual([
      'missing',
      'always',
      'never',
    ]);

    select.value = 'always';
    select.dispatchEvent(new Event('change'));
    await nextTick();
    expect(policy.value).toBe('always');
  });
});
