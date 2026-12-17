// @vitest-environment happy-dom
import { createApp, h, nextTick, reactive, type SetupContext } from 'vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { ComboboxOption } from '@/components/ui/ComboboxSelect.vue';
import type { ArtifactRegistryResp } from '@/gen/proto/orbit/v1/artifact_registry/artifact_registry';
import i18n from '@/i18n';
import ArtifactRegistrySelect from './ArtifactRegistrySelect.vue';

const { mockList, mockGet, latestProps } = vi.hoisted(() => ({
  mockList: vi.fn(),
  mockGet: vi.fn(),
  latestProps: {
    current: {} as Record<string, unknown>,
  },
}));

vi.mock('@/api/artifact_registry/artifactRegistry', () => ({
  artifactRegistryApi: {
    list: mockList,
    get: mockGet,
  },
}));

vi.mock('@/components/ui/ComboboxSelect.vue', () => ({
  default: (props: Record<string, unknown>, { attrs }: SetupContext) => {
    latestProps.current = { ...props, ...attrs };
    return h('div', { 'data-testid': 'combobox' });
  },
}));

function makeRegistry(id: string, name: string): ArtifactRegistryResp {
  return {
    id,
    name,
    host: 'registry.example.com',
    namespace: 'team',
    credential_id: 'cred-1',
    credential_name: 'Registry Cred',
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
  await Promise.resolve();
  await nextTick();
  await Promise.resolve();
  await nextTick();
}

describe('ArtifactRegistrySelect', () => {
  let container: HTMLDivElement;
  let unmount: (() => void) | undefined;

  beforeEach(() => {
    vi.resetAllMocks();
    latestProps.current = {};
    container = document.createElement('div');
    document.body.appendChild(container);
  });

  afterEach(() => {
    vi.useRealTimers();
    unmount?.();
    unmount = undefined;
    container.remove();
  });

  function mountSelect(initial: {
    modelValue: string;
    projectId: string | null;
    disabled?: boolean;
  }) {
    const emitted: string[] = [];
    const state = reactive({ ...initial });
    const app = createApp({
      render: () =>
        h(ArtifactRegistrySelect, {
          modelValue: state.modelValue,
          projectId: state.projectId,
          disabled: state.disabled,
          'onUpdate:modelValue': (value: string) => {
            emitted.push(value);
            state.modelValue = value;
          },
        }),
    });
    app.use(i18n);
    app.mount(container);
    unmount = () => app.unmount();
    return { state, emitted };
  }

  it('keeps out-of-page selected registry resolved even when a search refreshes the list', async () => {
    vi.useFakeTimers();
    const listFirst = deferred<{ items: ArtifactRegistryResp[]; total: number }>();
    const selectedGet = deferred<ArtifactRegistryResp>();
    mockList.mockReturnValueOnce(listFirst.promise);
    mockGet.mockReturnValueOnce(selectedGet.promise);

    mountSelect({ modelValue: 'reg-extra', projectId: 'proj-1' });
    await flush();

    listFirst.resolve({ items: [makeRegistry('reg-1', 'Primary')], total: 1 });
    await flush();

    const listSearch = deferred<{ items: ArtifactRegistryResp[]; total: number }>();
    mockList.mockReturnValueOnce(listSearch.promise);
    const onSearch = latestProps.current.onSearch as (value: string) => void;
    onSearch('alpha');
    vi.advanceTimersByTime(250);
    await flush();

    selectedGet.resolve(makeRegistry('reg-extra', 'Extra Registry'));
    listSearch.resolve({ items: [], total: 0 });
    await flush();

    const options = latestProps.current.options as ComboboxOption[];
    expect(options).toEqual([
      {
        value: 'reg-extra',
        label: 'Extra Registry',
        description: 'registry.example.com/team',
      },
    ]);
  });

  it('ignores stale get responses when modelValue changes rapidly', async () => {
    const firstGet = deferred<ArtifactRegistryResp>();
    const secondGet = deferred<ArtifactRegistryResp>();
    mockList.mockResolvedValue({ items: [], total: 0 });
    mockGet.mockReturnValueOnce(firstGet.promise).mockReturnValueOnce(secondGet.promise);

    const { state } = mountSelect({ modelValue: 'reg-a', projectId: 'proj-1' });
    await flush();

    state.modelValue = 'reg-b';
    await flush();

    secondGet.resolve(makeRegistry('reg-b', 'Registry B'));
    await flush();
    firstGet.resolve(makeRegistry('reg-a', 'Registry A'));
    await flush();

    const options = latestProps.current.options as ComboboxOption[];
    expect(options.map((item) => item.value)).toEqual(['reg-b']);
  });

  it('clears modelValue on project switch without issuing a cross-project get', async () => {
    mockList.mockResolvedValue({ items: [], total: 0 });
    mockGet.mockResolvedValue(makeRegistry('reg-1', 'Registry 1'));

    const { state, emitted } = mountSelect({ modelValue: 'reg-1', projectId: 'proj-1' });
    await flush();
    expect(mockGet).toHaveBeenCalledTimes(1);

    state.projectId = 'proj-2';
    await flush();

    expect(emitted).toEqual(['']);
    expect(mockGet).toHaveBeenCalledTimes(1);
    expect(mockList).toHaveBeenLastCalledWith(
      'proj-2',
      { page: 1, per_page: 100, search: '' },
      expect.any(AbortSignal)
    );
  });

  it('clears loadError when projectId becomes null', async () => {
    mockList.mockRejectedValueOnce(new Error('network error'));
    const { state } = mountSelect({ modelValue: '', projectId: 'proj-1' });
    await flush();
    expect(latestProps.current['empty-text']).toBe('network error');

    state.projectId = null;
    await flush();
    expect(latestProps.current['empty-text']).toBe(i18n.global.t('artifactRegistry.noData'));
  });
});
