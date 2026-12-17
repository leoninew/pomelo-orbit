// @vitest-environment happy-dom
import { createApp, h, nextTick, ref, type App } from 'vue';
import { afterEach, describe, expect, it, vi } from 'vitest';
import i18n from '@/i18n';
import ListPagination from './ListPagination.vue';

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

describe('ListPagination', () => {
  it('renders nav landmark, non-interactive ellipsis spans, type=button controls, and emits bounded page changes', async () => {
    const current = ref(5);
    const onChangePage = vi.fn();
    const onChangePageSize = vi.fn();

    const root = await mount(() =>
      h(ListPagination, {
        current: current.value,
        pageSize: 20,
        total: 200,
        totalPages: 10,
        'onChange-page': onChangePage,
        'onChange-page-size': onChangePageSize,
      })
    );

    const nav = root.querySelector('nav');
    expect(nav?.getAttribute('aria-label')).toBe(i18n.global.t('common.pagination'));

    const ellipses = Array.from(root.querySelectorAll('span[aria-hidden="true"]')).filter(
      (el) => el.textContent?.trim() === '...'
    );
    expect(ellipses.length).toBe(2);

    const buttons = Array.from(root.querySelectorAll('button'));
    expect(buttons.every((btn) => btn.type === 'button')).toBe(true);

    const activeBtn = root.querySelector('button[aria-current="page"]');
    expect(activeBtn?.textContent?.trim()).toBe('5');

    // Clicking active page does not emit
    (activeBtn as HTMLButtonElement).click();
    expect(onChangePage).not.toHaveBeenCalled();

    // Clicking next page emits 6
    const nextBtn = root.querySelector<HTMLButtonElement>(
      `button[aria-label="${i18n.global.t('common.nextPage')}"]`
    );
    nextBtn?.click();
    expect(onChangePage).toHaveBeenCalledWith(6);

    // Reset page size button (since 20 != 10) emits 10
    const resetBtn = root.querySelector<HTMLButtonElement>('.app-clear-button');
    resetBtn?.click();
    expect(onChangePageSize).toHaveBeenCalledWith(10);
  });
});
