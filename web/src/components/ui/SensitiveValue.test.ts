// @vitest-environment happy-dom
import { createApp, h, nextTick, ref, type App } from 'vue';
import { afterEach, describe, expect, it } from 'vitest';
import i18n, { getLocale, setLocale } from '@/i18n';
import SensitiveValue from './SensitiveValue.vue';

const initialLocale = getLocale();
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
  setLocale(initialLocale);
});

describe('SensitiveValue', () => {
  it('masks by default, toggles visibility with localized labels and aria-pressed, and re-masks on value change', async () => {
    setLocale('en-US');
    const secret = ref('top-secret-1');
    const root = await mount(() => h(SensitiveValue, { value: secret.value, label: 'API Token' }));

    const valueSpan = root.querySelector('span');
    expect(valueSpan?.textContent?.trim()).toBe('********');
    expect(valueSpan?.classList.contains('text-foreground')).toBe(false);

    const toggle = root.querySelector<HTMLButtonElement>('button');
    expect(toggle?.getAttribute('aria-pressed')).toBe('false');
    expect(toggle?.getAttribute('aria-label')).toBe('Show API Token');
    expect(toggle?.querySelector('svg')?.getAttribute('aria-hidden')).toBe('true');

    toggle?.click();
    await nextTick();
    expect(valueSpan?.textContent?.trim()).toBe('top-secret-1');
    expect(toggle?.getAttribute('aria-pressed')).toBe('true');
    expect(toggle?.getAttribute('aria-label')).toBe('Hide API Token');

    secret.value = 'top-secret-2';
    await nextTick();
    expect(valueSpan?.textContent?.trim()).toBe('********');
    expect(toggle?.getAttribute('aria-pressed')).toBe('false');
  });
});
