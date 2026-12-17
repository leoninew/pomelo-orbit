// @vitest-environment happy-dom
import { createApp, h, nextTick } from 'vue';
import { afterEach, describe, expect, it, vi } from 'vitest';

const originalMatchMedia = window.matchMedia;

afterEach(() => {
  vi.restoreAllMocks();
  vi.resetModules();
  Object.defineProperty(window, 'matchMedia', {
    configurable: true,
    writable: true,
    value: originalMatchMedia,
  });
  localStorage.clear();
  document.documentElement.classList.remove('dark');
  delete document.documentElement.dataset.theme;
});

describe('useTheme', () => {
  it('keeps theme watcher alive in a detached scope after the first consumer unmounts', async () => {
    vi.resetModules();
    const { useTheme } = await import('./useTheme');

    const container = document.createElement('div');
    document.body.append(container);
    const app = createApp({
      setup() {
        useTheme();
        return () => h('div');
      },
    });
    app.mount(container);
    app.unmount();
    container.remove();

    const { setTheme, effectiveTheme } = useTheme();
    setTheme('dark');
    await nextTick();

    expect(effectiveTheme.value).toBe('dark');
    expect(document.documentElement.dataset.theme).toBe('dark');
    expect(document.documentElement.classList.contains('dark')).toBe(true);
    expect(localStorage.getItem('pomelo-orbit-theme')).toBe('dark');
  });

  it('handles missing matchMedia and storage exceptions safely', async () => {
    vi.resetModules();
    Object.defineProperty(window, 'matchMedia', {
      configurable: true,
      writable: true,
      value: undefined,
    });
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new Error('storage blocked');
    });
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new Error('storage blocked');
    });

    const { useTheme } = await import('./useTheme');
    const { theme, effectiveTheme, cycleTheme } = useTheme();

    expect(theme.value).toBe('system');
    expect(effectiveTheme.value).toBe('light');

    cycleTheme();
    await nextTick();
    expect(theme.value).toBe('light');
    expect(document.documentElement.dataset.theme).toBe('light');
  });
});
