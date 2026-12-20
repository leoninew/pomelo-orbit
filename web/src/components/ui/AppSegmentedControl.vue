<template>
  <ToggleGroupRoot
    type="single"
    :model-value="modelValue"
    :aria-label="ariaLabel"
    class="app-segmented-control"
    v-bind="$attrs"
    @update:model-value="handleUpdate"
  >
    <ToggleGroupItem
      v-for="item in items"
      :key="item.value"
      :value="item.value"
      :aria-label="item.ariaLabel"
      :title="item.title"
      class="app-segmented-item"
    >
      <slot :name="item.value" :item="item">
        {{ item.label }}
      </slot>
    </ToggleGroupItem>
  </ToggleGroupRoot>
</template>

<script setup lang="ts">
  import { ToggleGroupItem, ToggleGroupRoot } from 'reka-ui';

  defineOptions({
    inheritAttrs: false,
  });

  export interface AppSegmentedControlItem {
    value: string;
    label?: string;
    ariaLabel?: string;
    title?: string;
  }

  withDefaults(
    defineProps<{
      modelValue: string;
      items: AppSegmentedControlItem[];
      ariaLabel?: string;
    }>(),
    {
      ariaLabel: undefined,
    }
  );

  const emit = defineEmits<{
    'update:modelValue': [value: string];
  }>();

  function handleUpdate(value: unknown) {
    if (typeof value === 'string' && value) {
      emit('update:modelValue', value);
    }
  }
</script>
