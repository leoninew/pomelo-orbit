<template>
  <ComboboxSelect
    :model-value="modelValue"
    :options="options"
    :placeholder="resolvedPlaceholder"
    :width-class="widthClass"
    :disabled="disabled"
    :invalid="invalid"
    :loading="loading"
    :has-more="hasMore"
    :empty-text="loadError || t('artifactRegistry.noData')"
    :filter-options="false"
    @update:model-value="selectValue"
    @search="search"
    @load-more="loadMore"
  />
</template>

<script setup lang="ts">
  import { computed, onBeforeUnmount, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { artifactRegistryApi } from '@/api/artifact_registry/artifactRegistry';
  import ComboboxSelect, { type ComboboxOption } from '@/components/ui/ComboboxSelect.vue';
  import type { ArtifactRegistryResp } from '@/gen/proto/orbit/v1/artifact_registry/artifact_registry';
  import { isAbortError } from '@/views/artifact_registry/artifactRegistryForm';

  const props = withDefaults(
    defineProps<{
      modelValue: string;
      projectId: string | null;
      selectedLabel?: string;
      placeholder?: string;
      widthClass?: string;
      disabled?: boolean;
      invalid?: boolean;
    }>(),
    { widthClass: 'w-full', disabled: false, invalid: false }
  );
  const emit = defineEmits<{ 'update:modelValue': [value: string] }>();

  const { t } = useI18n();
  const resolvedPlaceholder = computed(
    () => props.placeholder || t('artifactRegistry.selectPlaceholder')
  );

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

  function toOption(item: ArtifactRegistryResp): ComboboxOption {
    const description = item.namespace ? `${item.host}/${item.namespace}` : item.host;
    return {
      value: item.id,
      label: item.name,
      description,
    };
  }

  const options = computed(() => {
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
    if (!props.modelValue) {
      return;
    }
    const matched = rows.value.find((row) => row.value === props.modelValue);
    if (matched) {
      selected.value = matched;
    }
  }

  async function load(nextPage: number) {
    const projectId = props.projectId;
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
      const result = await artifactRegistryApi.list(
        projectId,
        {
          page: nextPage,
          per_page: 100,
          search: query.value,
        },
        controller.signal
      );
      if (!active || requestGeneration !== generation || props.projectId !== projectId) {
        return;
      }
      const items = result.items.map(toOption);
      rows.value = nextPage === 1 ? items : [...rows.value, ...items];
      page.value = nextPage;
      hasMore.value = nextPage * 100 < result.total;
      syncSelectedFromRows();
    } catch (reason) {
      if (
        active &&
        requestGeneration === generation &&
        props.projectId === projectId &&
        !isAbortError(reason)
      ) {
        loadError.value =
          reason instanceof Error ? reason.message : t('artifactRegistry.loadFailed');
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
    if (props.projectId) {
      void load(1);
    }
  }

  function search(value: string) {
    clearSearchTimer();
    if (props.disabled) {
      return;
    }
    timer = setTimeout(() => {
      timer = undefined;
      if (!active || props.disabled || !props.projectId) {
        return;
      }
      const nextQuery = value.trim();
      if (query.value === nextQuery) {
        return;
      }
      query.value = nextQuery;
      refresh();
    }, 250);
  }

  function loadMore() {
    if (!props.disabled && hasMore.value) {
      void load(page.value + 1);
    }
  }

  function selectValue(value: string | number) {
    if (props.disabled) {
      return;
    }
    const id = String(value);
    selectionAbort?.abort();
    selectionAbort = undefined;
    selectionSeq += 1;
    selected.value = options.value.find((row) => row.value === id);
    emit('update:modelValue', id);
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
      const item = await artifactRegistryApi.get(projectId, id, controller.signal);
      if (
        !active ||
        seq !== selectionSeq ||
        props.projectId !== projectId ||
        props.modelValue !== id
      ) {
        return;
      }
      selected.value = toOption(item);
    } catch (reason) {
      if (
        active &&
        seq === selectionSeq &&
        props.projectId === projectId &&
        props.modelValue === id &&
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
    () => [props.projectId, props.modelValue, props.selectedLabel] as const,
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
          emit('update:modelValue', '');
          return;
        }
      }

      if (projectChanged || id !== prevId || label !== previous?.[2]) {
        void resolveSelection(id, label, projectId);
      }
    },
    { immediate: true }
  );

  onBeforeUnmount(() => {
    active = false;
    generation += 1;
    selectionSeq += 1;
    listAbort?.abort();
    selectionAbort?.abort();
    clearSearchTimer();
  });
</script>
