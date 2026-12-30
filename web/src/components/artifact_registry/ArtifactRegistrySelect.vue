<template>
  <ComboboxSelect
    :model-value="effectiveModelValue"
    :options="effectiveOptions"
    :placeholder="resolvedPlaceholder"
    :width-class="widthClass"
    :disabled="disabled"
    :invalid="invalid"
    :loading="loading"
    :has-more="hasMore"
    :reset-value="defaultUnconfigured ? UNCONFIGURED_VALUE : undefined"
    :empty-text="loadError || t('artifactRegistry.noData')"
    :filter-options="false"
    @update:model-value="handleSelect"
    @search="search"
    @load-more="loadMore"
  />
</template>

<script setup lang="ts">
  import { computed } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { artifactRegistryApi } from '@/api/artifact_registry/artifactRegistry';
  import ComboboxSelect, {
    type ComboboxOption,
    type ComboboxOptionValue,
  } from '@/components/ui/ComboboxSelect.vue';
  import { useRemoteSelect } from '@/composables/useRemoteSelect';
  import type { ArtifactRegistryResp } from '@/gen/proto/orbit/v1/artifact_registry/artifact_registry';

  const UNCONFIGURED_VALUE = '__unconfigured__';

  const props = withDefaults(
    defineProps<{
      modelValue: string;
      projectId: string | null;
      selectedLabel?: string;
      placeholder?: string;
      widthClass?: string;
      disabled?: boolean;
      invalid?: boolean;
      defaultUnconfigured?: boolean;
    }>(),
    { widthClass: 'w-full', disabled: false, invalid: false, defaultUnconfigured: false }
  );
  const emit = defineEmits<{ 'update:modelValue': [value: string] }>();

  const { t } = useI18n();
  const resolvedPlaceholder = computed(
    () => props.placeholder || t('artifactRegistry.selectPlaceholder')
  );

  function toOption(item: ArtifactRegistryResp): ComboboxOption {
    const description = item.namespace ? `${item.host}/${item.namespace}` : item.host;
    return {
      value: item.id,
      label: item.name,
      description,
    };
  }

  const { options, loading, hasMore, loadError, search, loadMore, selectValue } = useRemoteSelect({
    projectId: () => props.projectId,
    modelValue: () => props.modelValue,
    selectedLabel: () => props.selectedLabel,
    disabled: () => props.disabled,
    fallbackErrorMessage: () => t('artifactRegistry.loadFailed'),
    fetchList: (projectId, params, signal) => artifactRegistryApi.list(projectId, params, signal),
    fetchById: (projectId, id, signal) => artifactRegistryApi.get(projectId, id, signal),
    toOption,
    onUpdateModelValue: (value) => emit('update:modelValue', value),
  });

  const effectiveModelValue = computed(() =>
    props.defaultUnconfigured ? props.modelValue || UNCONFIGURED_VALUE : props.modelValue
  );

  const effectiveOptions = computed<ComboboxOption[]>(() =>
    props.defaultUnconfigured
      ? [{ value: UNCONFIGURED_VALUE, label: t('artifactRegistry.unconfigured') }, ...options.value]
      : options.value
  );

  function handleSelect(value: ComboboxOptionValue) {
    const id = String(value);
    if (props.defaultUnconfigured && id === UNCONFIGURED_VALUE) {
      selectValue('');
      return;
    }
    selectValue(id);
  }
</script>
