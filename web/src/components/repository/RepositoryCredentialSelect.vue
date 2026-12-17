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
    :empty-text="loadError || t('repository.noData')"
    :filter-options="false"
    @update:model-value="selectValue"
    @search="search"
    @load-more="loadMore"
  />
</template>

<script setup lang="ts">
  import { computed, onBeforeUnmount, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { credentialApi } from '@/api/credential/credential';
  import ComboboxSelect, { type ComboboxOption } from '@/components/ui/ComboboxSelect.vue';
  import { credentialSubtypeLabel } from '@/views/credential/credentialForm';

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
    () => props.placeholder || t('repository.selectPlaceholder')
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
  let timer: ReturnType<typeof setTimeout> | undefined;

  const options = computed(() => {
    if (!selected.value || rows.value.some((row) => row.value === selected.value?.value)) {
      return rows.value;
    }
    return [selected.value, ...rows.value];
  });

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
    const requestGeneration = generation;
    loading.value = true;
    loadError.value = '';
    try {
      const result = await credentialApi.list(projectId, {
        page: nextPage,
        per_page: 100,
        type: 'git',
        search: query.value || undefined,
      });
      if (!active || requestGeneration !== generation || props.projectId !== projectId) {
        return;
      }
      const items: ComboboxOption[] = result.items.map((item) => ({
        value: item.id,
        label: item.name,
        description: credentialSubtypeLabel(item.type, item.subtype),
      }));
      rows.value = nextPage === 1 ? items : [...rows.value, ...items];
      page.value = nextPage;
      hasMore.value = nextPage * 100 < result.total;
      syncSelectedFromRows();
    } catch (reason) {
      if (active && requestGeneration === generation && props.projectId === projectId) {
        loadError.value = reason instanceof Error ? reason.message : t('repository.loadFailed');
      }
    } finally {
      if (active && requestGeneration === generation) {
        loading.value = false;
      }
    }
  }

  function refresh() {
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
    if (timer) {
      clearTimeout(timer);
    }
    timer = setTimeout(() => {
      if (query.value === value.trim()) {
        return;
      }
      query.value = value.trim();
      refresh();
    }, 250);
  }

  function loadMore() {
    if (hasMore.value) {
      void load(page.value + 1);
    }
  }

  function selectValue(value: string | number) {
    const id = String(value);
    selectionSeq += 1;
    selected.value = options.value.find((row) => row.value === id);
    emit('update:modelValue', id);
  }

  async function resolveSelection(id: string, label: string | undefined, projectId: string | null) {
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
    try {
      const item = await credentialApi.get(projectId, id);
      if (
        !active ||
        seq !== selectionSeq ||
        props.projectId !== projectId ||
        props.modelValue !== id
      ) {
        return;
      }
      selected.value = {
        value: id,
        label: item.name,
        description: credentialSubtypeLabel(item.type, item.subtype),
      };
    } catch {
      if (
        active &&
        seq === selectionSeq &&
        props.projectId === projectId &&
        props.modelValue === id
      ) {
        selected.value = undefined;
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
        if (timer) {
          clearTimeout(timer);
          timer = undefined;
        }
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
    if (timer) {
      clearTimeout(timer);
    }
  });
</script>
