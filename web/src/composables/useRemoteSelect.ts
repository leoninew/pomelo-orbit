import { computed, getCurrentScope, onScopeDispose, ref, watch, type Ref } from 'vue';
import type { ComboboxOption } from '@/components/ui/ComboboxSelect.vue';
import { isAbortError } from '@/utils/api-error';

export interface RemoteSelectPage<TItem> {
  items: TItem[];
  total: number;
}

export interface UseRemoteSelectOptions<TListItem, TDetailItem = TListItem> {
  projectId: Ref<string | null> | (() => string | null);
  modelValue: Ref<string> | (() => string);
  selectedLabel?: Ref<string | undefined> | (() => string | undefined);
  disabled?: Ref<boolean> | (() => boolean);
  pageSize?: number;
  debounceMs?: number;
  fallbackErrorMessage: () => string;
  fetchList: (
    projectId: string,
    params: { page: number; per_page: number; search: string },
    signal: AbortSignal
  ) => Promise<RemoteSelectPage<TListItem>>;
  fetchById: (projectId: string, id: string, signal: AbortSignal) => Promise<TDetailItem>;
  toOption: (item: TListItem) => ComboboxOption;
  detailToOption?: (item: TDetailItem) => ComboboxOption;
  onUpdateModelValue: (value: string) => void;
}

function readSource<T>(source: Ref<T> | (() => T)): T {
  return typeof source === 'function' ? source() : source.value;
}

export function useRemoteSelect<TListItem, TDetailItem = TListItem>(
  options: UseRemoteSelectOptions<TListItem, TDetailItem>
) {
  const pageSize = options.pageSize ?? 100;
  const debounceMs = options.debounceMs ?? 200;
  const detailToOption =
    options.detailToOption ??
    ((item: TDetailItem) => options.toOption(item as unknown as TListItem));

  const getProjectId = () => readSource(options.projectId);
  const getModelValue = () => readSource(options.modelValue);
  const getSelectedLabel = () =>
    options.selectedLabel ? readSource(options.selectedLabel) : undefined;
  const isDisabled = () => (options.disabled ? readSource(options.disabled) : false);

  const rows = ref<ComboboxOption[]>([]);
  const selected = ref<ComboboxOption>();
  const loading = ref(false);
  const hasMore = ref(false);
  const loadError = ref('');
  const query = ref('');
  const page = ref(0);

  let active = true;
  let generation = 0;
  let selectionSeq = 0;
  let listAbort: AbortController | undefined;
  let selectionAbort: AbortController | undefined;
  let timer: ReturnType<typeof setTimeout> | undefined;

  const selectOptions = computed(() => {
    if (!selected.value || rows.value.some((row) => row.value === selected.value?.value)) {
      return rows.value;
    }
    return [selected.value, ...rows.value];
  });

  function clearSearchTimer() {
    if (timer !== undefined) {
      clearTimeout(timer);
      timer = undefined;
    }
  }

  function syncSelectedFromRows() {
    const id = getModelValue();
    if (!id) {
      return;
    }
    const matched = rows.value.find((row) => row.value === id);
    if (matched) {
      selected.value = matched;
    }
  }

  async function load(nextPage: number) {
    const projectId = getProjectId();
    if (!projectId) {
      loadError.value = '';
      loading.value = false;
      return;
    }
    if (loading.value) {
      return;
    }
    listAbort?.abort();
    const controller = new AbortController();
    listAbort = controller;
    const requestGeneration = generation;
    loading.value = true;
    loadError.value = '';
    try {
      const result = await options.fetchList(
        projectId,
        {
          page: nextPage,
          per_page: pageSize,
          search: query.value,
        },
        controller.signal
      );
      if (!active || requestGeneration !== generation || getProjectId() !== projectId) {
        return;
      }
      const items = result.items.map(options.toOption);
      rows.value = nextPage === 1 ? items : [...rows.value, ...items];
      page.value = nextPage;
      hasMore.value = nextPage * pageSize < result.total;
      syncSelectedFromRows();
    } catch (reason) {
      if (
        active &&
        requestGeneration === generation &&
        getProjectId() === projectId &&
        !isAbortError(reason)
      ) {
        loadError.value = reason instanceof Error ? reason.message : options.fallbackErrorMessage();
      }
    } finally {
      if (listAbort === controller) {
        listAbort = undefined;
      }
      if (active && requestGeneration === generation) {
        loading.value = false;
      }
    }
  }

  function refresh() {
    listAbort?.abort();
    listAbort = undefined;
    generation += 1;
    loading.value = false;
    loadError.value = '';
    rows.value = [];
    page.value = 0;
    hasMore.value = false;
    if (getProjectId()) {
      void load(1);
    }
  }

  function search(value: string) {
    clearSearchTimer();
    if (isDisabled()) {
      return;
    }
    timer = setTimeout(() => {
      timer = undefined;
      if (!active || isDisabled() || !getProjectId()) {
        return;
      }
      const nextQuery = value.trim();
      if (query.value === nextQuery) {
        return;
      }
      query.value = nextQuery;
      refresh();
    }, debounceMs);
  }

  function loadMore() {
    if (!isDisabled() && hasMore.value) {
      void load(page.value + 1);
    }
  }

  function selectValue(value: string | number) {
    if (isDisabled()) {
      return;
    }
    const id = String(value);
    selectionAbort?.abort();
    selectionAbort = undefined;
    selectionSeq += 1;
    selected.value = selectOptions.value.find((row) => row.value === id);
    options.onUpdateModelValue(id);
  }

  async function resolveSelection(id: string, label: string | undefined, projectId: string | null) {
    selectionAbort?.abort();
    selectionAbort = undefined;
    const seq = ++selectionSeq;
    if (!id || !projectId) {
      selected.value = undefined;
      return;
    }
    const known = rows.value.find((row) => row.value === id);
    if (known) {
      selected.value = known;
      return;
    }
    if (label) {
      selected.value = { value: id, label };
      return;
    }
    const controller = new AbortController();
    selectionAbort = controller;
    try {
      const item = await options.fetchById(projectId, id, controller.signal);
      if (
        !active ||
        seq !== selectionSeq ||
        getProjectId() !== projectId ||
        getModelValue() !== id
      ) {
        return;
      }
      selected.value = detailToOption(item);
    } catch (reason) {
      if (
        active &&
        seq === selectionSeq &&
        getProjectId() === projectId &&
        getModelValue() === id &&
        !isAbortError(reason)
      ) {
        selected.value = undefined;
      }
    } finally {
      if (selectionAbort === controller) {
        selectionAbort = undefined;
      }
    }
  }

  watch(
    () => [getProjectId(), getModelValue(), getSelectedLabel()] as const,
    ([projectId, id, label], previous) => {
      const prevProjectId = previous?.[0];
      const prevId = previous?.[1];
      const projectChanged = previous === undefined || prevProjectId !== projectId;

      if (projectChanged) {
        clearSearchTimer();
        selectionAbort?.abort();
        selectionAbort = undefined;
        query.value = '';
        selected.value = undefined;
        selectionSeq += 1;
        refresh();
        if (prevProjectId && prevProjectId !== projectId && id && id === prevId) {
          options.onUpdateModelValue('');
          return;
        }
      }

      if (projectChanged || id !== prevId || label !== previous?.[2]) {
        void resolveSelection(id, label, projectId);
      }
    },
    { immediate: true }
  );

  function dispose() {
    active = false;
    generation += 1;
    selectionSeq += 1;
    listAbort?.abort();
    selectionAbort?.abort();
    clearSearchTimer();
  }

  if (getCurrentScope()) {
    onScopeDispose(dispose);
  }

  return {
    options: selectOptions,
    loading,
    hasMore,
    loadError,
    search,
    loadMore,
    selectValue,
    refresh,
  };
}
