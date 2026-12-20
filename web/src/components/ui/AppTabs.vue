<template>
  <TabsRoot
    :model-value="modelValue"
    v-bind="$attrs"
    @update:model-value="emit('update:modelValue', String($event))"
  >
    <div v-if="scrollable" class="overflow-x-auto border-b border-border">
      <TabsList :aria-label="ariaLabel" :class="['flex min-w-max gap-1', listClass]">
        <TabsTrigger
          v-for="item in items"
          :key="item.value"
          :value="item.value"
          :disabled="item.disabled"
          class="app-tab"
        >
          {{ item.label }}
        </TabsTrigger>
      </TabsList>
    </div>
    <TabsList
      v-else
      :aria-label="ariaLabel"
      :class="['flex gap-1 border-b border-border', listClass]"
    >
      <TabsTrigger
        v-for="item in items"
        :key="item.value"
        :value="item.value"
        :disabled="item.disabled"
        class="app-tab"
      >
        {{ item.label }}
      </TabsTrigger>
    </TabsList>
    <TabsContent v-for="item in items" :key="item.value" :value="item.value" :class="contentClass">
      <slot :name="item.value" :item="item" />
    </TabsContent>
  </TabsRoot>
</template>

<script setup lang="ts">
  import { TabsContent, TabsList, TabsRoot, TabsTrigger } from 'reka-ui';

  defineOptions({
    inheritAttrs: false,
  });

  export interface AppTabItem {
    value: string;
    label: string;
    disabled?: boolean;
  }

  withDefaults(
    defineProps<{
      modelValue: string;
      items: AppTabItem[];
      ariaLabel?: string;
      scrollable?: boolean;
      listClass?: string;
      contentClass?: string;
    }>(),
    {
      ariaLabel: undefined,
      scrollable: false,
      listClass: undefined,
      contentClass: undefined,
    }
  );

  const emit = defineEmits<{
    'update:modelValue': [value: string];
  }>();
</script>
