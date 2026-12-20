// @vitest-environment happy-dom
import { createApp, h, nextTick, reactive, type FunctionalComponent, type SetupContext } from 'vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { RecordResp } from '@/gen/proto/orbit/v1/dns/dns';
import i18n from '@/i18n';
import { ApiError } from '@/utils/request';
import DNSPage from './DNSPage.vue';

const {
  mockZones,
  mockRecords,
  mockCreate,
  mockUpdate,
  mockDelete,
  mockToastSuccess,
  projectStoreState,
  storageMap,
  comboboxProps,
  typeSelectProps,
  formDialogProps,
  deleteDialogProps,
} = vi.hoisted(() => ({
  mockZones: vi.fn(),
  mockRecords: vi.fn(),
  mockCreate: vi.fn(),
  mockUpdate: vi.fn(),
  mockDelete: vi.fn(),
  mockToastSuccess: vi.fn(),
  projectStoreState: { activeProjectId: 'proj-1' as string | null },
  storageMap: new Map<string, unknown>(),
  comboboxProps: { current: {} as Record<string, unknown> },
  typeSelectProps: { current: {} as Record<string, unknown> },
  formDialogProps: { current: {} as Record<string, unknown> },
  deleteDialogProps: { current: {} as Record<string, unknown> },
}));

vi.mock('@/api/dns/dns', () => ({
  dnsApi: {
    zones: mockZones,
    records: mockRecords,
    create: mockCreate,
    update: mockUpdate,
    delete: mockDelete,
  },
}));

vi.mock('@/stores/project', () => ({
  useProjectStore: () => projectStoreState,
}));

vi.mock('@/stores/storage', () => ({
  useStorageStore: () => ({
    getItem: (key: string) => (storageMap.has(key) ? storageMap.get(key) : null),
    setItem: (key: string, value: unknown) => {
      storageMap.set(key, value);
    },
  }),
}));

vi.mock('@/composables/useToast', () => ({
  useToast: () => ({
    success: mockToastSuccess,
    error: vi.fn(),
  }),
}));

vi.mock('@/utils/request', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/utils/request')>();
  return {
    ...actual,
    ApiError: class ApiError extends Error {
      constructor(
        message: string,
        public status?: number,
        public code?: string
      ) {
        super(message);
        this.name = 'ApiError';
      }
    },
  };
});

vi.mock('@/components/ui/ComboboxSelect.vue', () => ({
  default: (props: Record<string, unknown>, { attrs }: SetupContext) => {
    comboboxProps.current = { ...props, ...attrs };
    return h('div', { 'data-testid': 'zone-select' });
  },
}));

vi.mock('@/components/ui/MultiSelectControl.vue', () => ({
  default: (props: Record<string, unknown>, { attrs }: SetupContext) => {
    typeSelectProps.current = { ...props, ...attrs };
    return h('div', { 'data-testid': 'type-select' });
  },
}));

vi.mock('@/components/ui/SearchControl.vue', () => ({
  default: (props: Record<string, unknown>, { attrs }: SetupContext) => {
    const onUpdate = attrs['onUpdate:modelValue'] as ((val: string) => void) | undefined;
    const onSearch = attrs.onSearch as (() => void) | undefined;
    return h('div', [
      h('input', {
        'data-testid': 'search-input',
        value: props.modelValue,
        onInput: (event: Event) => onUpdate?.((event.target as HTMLInputElement).value),
      }),
      h(
        'button',
        { type: 'button', 'data-testid': 'search-btn', onClick: () => onSearch?.() },
        'search'
      ),
    ]);
  },
}));

vi.mock('@/components/ui/ListPagination.vue', () => ({
  default: (props: Record<string, unknown>, { attrs }: SetupContext) => {
    const onChangePage = attrs.onChangePage as ((page: number) => void) | undefined;
    return h('div', { 'data-testid': 'pagination' }, [
      h(
        'button',
        { type: 'button', 'data-testid': 'page-2', onClick: () => onChangePage?.(2) },
        String(props.current)
      ),
    ]);
  },
}));

vi.mock('@/components/ui/AppEmptyState.vue', () => ({
  default: (_props: Record<string, unknown>, { slots }: SetupContext) =>
    h('div', { 'data-testid': 'empty' }, slots.default?.()),
}));

vi.mock('@/components/ui/AppLoadingState.vue', () => ({
  default: () => h('div', { 'data-testid': 'loading' }, 'loading'),
}));

vi.mock('@/components/ui/AppBadge.vue', () => ({
  default: (_props: Record<string, unknown>, { slots }: SetupContext) =>
    h('span', slots.default?.()),
}));

vi.mock('@/components/ui/AppTruncatedText.vue', () => ({
  default: (props: { text?: string }) => h('span', props.text ?? ''),
}));

vi.mock('./components/DNSRecordFormDialog.vue', () => ({
  default: (props: Record<string, unknown>, { attrs }: SetupContext) => {
    formDialogProps.current = { ...props, ...attrs };
    return h('div', { 'data-testid': 'form-dialog' });
  },
}));

vi.mock('./components/DNSRecordDeleteDialog.vue', () => ({
  default: (props: Record<string, unknown>, { attrs }: SetupContext) => {
    deleteDialogProps.current = { ...props, ...attrs };
    return h('div', { 'data-testid': 'delete-dialog' });
  },
}));

function makeRecord(id = 'rec-1', name = 'api.example.com', type = 'A'): RecordResp {
  return {
    id,
    name,
    type,
    content: type === 'TXT' ? 'v=spf1 ~all' : '192.0.2.1',
    ttl: 1,
    proxied: type === 'A' || type === 'CNAME',
    proxiable: type === 'A' || type === 'CNAME',
  };
}

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason?: unknown) => void;
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

async function flush() {
  await new Promise((resolve) => setTimeout(resolve, 0));
  await nextTick();
}

describe('DNSPage', () => {
  let container: HTMLDivElement;
  let unmount: (() => void) | undefined;

  beforeEach(() => {
    vi.resetAllMocks();
    projectStoreState.activeProjectId = 'proj-1';
    storageMap.clear();
    comboboxProps.current = {};
    typeSelectProps.current = {};
    formDialogProps.current = {};
    deleteDialogProps.current = {};
    container = document.createElement('div');
    document.body.appendChild(container);
  });

  afterEach(() => {
    unmount?.();
    unmount = undefined;
    container.remove();
  });

  function mountPage() {
    const reactiveStore = reactive(projectStoreState);
    Object.assign(projectStoreState, reactiveStore);
    const app = createApp({ render: () => h(DNSPage) });
    app.use(i18n);
    const routerLinkStub: FunctionalComponent<{ to: unknown }> = (props, { slots }) =>
      h('a', { href: typeof props.to === 'string' ? props.to : '#' }, slots.default?.());
    app.component('RouterLink', routerLinkStub);
    app.mount(container);
    unmount = () => app.unmount();
  }

  it('renders /p/:projectId/gateway configure link when dns_not_configured error occurs', async () => {
    mockZones.mockRejectedValueOnce(new ApiError('missing token', 400, 'dns_not_configured'));

    mountPage();
    await flush();

    expect(container.querySelector('[role="alert"]')?.textContent).toContain(
      i18n.global.t('dns.tokenMissing')
    );
    const link = container.querySelector('a[href="/p/proj-1/gateway"]');
    expect(link?.textContent?.trim()).toBe(i18n.global.t('dns.configureToken'));
  });

  it('retries only loadRecords on record error while preserving selected zone and ignores null zone values', async () => {
    mockZones.mockResolvedValueOnce({
      items: [
        { id: 'zone-1', name: 'example.com' },
        { id: 'zone-2', name: 'second.com' },
      ],
    });
    mockRecords
      .mockResolvedValueOnce({ items: [makeRecord()], total: 1, pages: 1 })
      .mockRejectedValueOnce(new Error('records failed'))
      .mockResolvedValueOnce({
        items: [makeRecord('rec-2', 'www.second.com')],
        total: 1,
        pages: 1,
      });

    mountPage();
    await flush();

    const onSelectZone = comboboxProps.current['onUpdate:modelValue'] as (
      value: string | number | null | undefined
    ) => void;
    onSelectZone(null);
    onSelectZone(undefined);
    await flush();
    expect(storageMap.get('pomelo_orbit_dns_zone_id:proj-1')).toBe('zone-1');
    expect(mockRecords).toHaveBeenCalledTimes(1);

    onSelectZone('zone-2');
    await flush();
    expect(container.querySelector('[role="alert"]')?.textContent).toContain('records failed');
    expect(container.querySelector('[data-testid="pagination"]')).toBeNull();

    const retryBtn = Array.from(container.querySelectorAll('button')).find(
      (btn) => btn.textContent?.trim() === i18n.global.t('common.retry')
    );
    retryBtn?.click();
    await flush();

    expect(mockZones).toHaveBeenCalledTimes(1);
    expect(mockRecords).toHaveBeenCalledTimes(3);
    expect(mockRecords).toHaveBeenLastCalledWith(
      'proj-1',
      'zone-2',
      ['A', 'CNAME'],
      1,
      20,
      '',
      expect.any(AbortSignal)
    );
  });

  it('defaults type filter to A and CNAME, exposes other types read-only, and supports clearing to all', async () => {
    mockZones.mockResolvedValueOnce({ items: [{ id: 'zone-1', name: 'example.com' }] });
    mockRecords
      .mockResolvedValueOnce({ items: [makeRecord()], total: 1, pages: 1 })
      .mockResolvedValueOnce({
        items: [makeRecord('rec-txt', 'spf.example.com', 'TXT')],
        total: 1,
        pages: 1,
      })
      .mockResolvedValueOnce({ items: [], total: 0, pages: 0 })
      .mockResolvedValueOnce({ items: [], total: 0, pages: 0 });

    mountPage();
    await flush();

    const optionValues = (
      typeSelectProps.current.options as Array<{ value: string; label: string }>
    ).map((option) => option.value);
    expect(optionValues.slice(0, 6)).toEqual(['A', 'CNAME', 'AAAA', 'TXT', 'MX', 'NS']);
    expect(typeSelectProps.current['model-value']).toEqual(['A', 'CNAME']);
    expect(formDialogProps.current['initial-type']).toBe('A');
    expect(mockRecords).toHaveBeenCalledWith(
      'proj-1',
      'zone-1',
      ['A', 'CNAME'],
      1,
      20,
      '',
      expect.any(AbortSignal)
    );

    const onSelectTypes = typeSelectProps.current['onUpdate:modelValue'] as (
      values: (string | number)[]
    ) => void;
    onSelectTypes(['A', 'CNAME', 'TXT']);
    await flush();

    expect(typeSelectProps.current['model-value']).toEqual(['A', 'CNAME', 'TXT']);
    expect(mockRecords).toHaveBeenLastCalledWith(
      'proj-1',
      'zone-1',
      ['A', 'CNAME', 'TXT'],
      1,
      20,
      '',
      expect.any(AbortSignal)
    );
    expect(container.textContent).toContain('spf.example.com');
    const rowButtons = Array.from(container.querySelectorAll('tbody button'));
    expect(rowButtons).toHaveLength(0);

    onSelectTypes(['CNAME']);
    await flush();

    expect(typeSelectProps.current['model-value']).toEqual(['CNAME']);
    expect(formDialogProps.current['initial-type']).toBe('CNAME');
    expect(mockRecords).toHaveBeenLastCalledWith(
      'proj-1',
      'zone-1',
      ['CNAME'],
      1,
      20,
      '',
      expect.any(AbortSignal)
    );
    expect(container.querySelector('[data-testid="empty"]')?.textContent?.trim()).toBe(
      i18n.global.t('dns.noRecords')
    );

    onSelectTypes([]);
    await flush();

    expect(typeSelectProps.current['model-value']).toEqual([]);
    expect(mockRecords).toHaveBeenLastCalledWith(
      'proj-1',
      'zone-1',
      [],
      1,
      20,
      '',
      expect.any(AbortSignal)
    );
    expect(container.querySelector('[data-testid="empty"]')?.textContent?.trim()).toBe(
      i18n.global.t('dns.noZoneRecords')
    );
  });

  it('disables row actions while busy and steps back to page 1 when deleting the last record on page 2', async () => {
    mockZones.mockResolvedValueOnce({ items: [{ id: 'zone-1', name: 'example.com' }] });
    mockRecords
      .mockResolvedValueOnce({
        items: [makeRecord('rec-1', 'one.example.com')],
        total: 21,
        pages: 2,
      })
      .mockResolvedValueOnce({
        items: [makeRecord('rec-2', 'two.example.com')],
        total: 21,
        pages: 2,
      })
      .mockResolvedValueOnce({
        items: [makeRecord('rec-1', 'one.example.com')],
        total: 20,
        pages: 1,
      });
    const delDeferred = deferred<void>();
    mockDelete.mockReturnValueOnce(delDeferred.promise);

    mountPage();
    await flush();

    (container.querySelector('[data-testid="page-2"]') as HTMLButtonElement).click();
    await flush();

    const deleteBtn = Array.from(container.querySelectorAll('button')).find(
      (btn) => btn.textContent?.trim() === i18n.global.t('common.delete')
    ) as HTMLButtonElement;
    deleteBtn.click();
    await nextTick();

    const onConfirm = deleteDialogProps.current.onConfirm as () => void;
    onConfirm();
    await nextTick();

    expect(deleteBtn.disabled).toBe(true);
    delDeferred.resolve();
    await flush();

    expect(mockDelete).toHaveBeenCalledWith('proj-1', 'zone-1', 'rec-2', expect.any(AbortSignal));
    expect(mockRecords).toHaveBeenLastCalledWith(
      'proj-1',
      'zone-1',
      ['A', 'CNAME'],
      1,
      20,
      '',
      expect.any(AbortSignal)
    );
  });
});
