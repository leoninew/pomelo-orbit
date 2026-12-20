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
  import { computed } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { credentialApi } from '@/api/credential/credential';
  import ComboboxSelect from '@/components/ui/ComboboxSelect.vue';
  import { useRemoteSelect } from '@/composables/useRemoteSelect';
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

  const { options, loading, hasMore, loadError, search, loadMore, selectValue } = useRemoteSelect({
    projectId: () => props.projectId,
    modelValue: () => props.modelValue,
    selectedLabel: () => props.selectedLabel,
    disabled: () => props.disabled,
    fallbackErrorMessage: () => t('repository.loadFailed'),
    fetchList: (projectId, { page, per_page, search }, signal) =>
      credentialApi.list(
        projectId,
        { page, per_page, type: 'git', search: search || undefined },
        signal
      ),
    fetchById: (projectId, id, signal) => credentialApi.get(projectId, id, signal),
    toOption: (item) => ({
      value: item.id,
      label: item.name,
      description: credentialSubtypeLabel(item.type, item.subtype),
    }),
    onUpdateModelValue: (value) => emit('update:modelValue', value),
  });
</script>
