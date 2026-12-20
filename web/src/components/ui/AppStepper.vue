<template>
  <StepperRoot
    :model-value="modelValue"
    :orientation="orientation"
    :linear="linear"
    :aria-label="ariaLabel"
    class="space-y-1"
    v-bind="$attrs"
    @update:model-value="handleUpdate"
  >
    <StepperItem
      v-for="item in items"
      :key="item.key"
      v-slot="{ state }"
      :step="item.step"
      :completed="item.completed"
      :disabled="item.disabled"
      class="group"
    >
      <div class="flex min-w-0 items-start gap-3">
        <StepperTrigger
          class="mt-0.5 inline-flex size-9 shrink-0 items-center justify-center rounded-full border text-sm font-medium outline-none transition-colors focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 disabled:cursor-not-allowed"
          :class="[
            state === 'active'
              ? 'border-primary bg-primary text-primary-foreground'
              : state === 'completed'
                ? 'border-[var(--workspace-brand-border)] bg-[var(--workspace-brand-soft)] text-[var(--workspace-brand-ink)]'
                : 'border-border bg-background text-muted-foreground',
            item.disabled ? 'opacity-60' : 'hover:border-primary/60',
          ]"
        >
          <StepperIndicator class="inline-flex size-4 items-center justify-center">
            <Check v-if="state === 'completed'" class="size-4" aria-hidden="true" />
            <span v-else>{{ item.step }}</span>
          </StepperIndicator>
        </StepperTrigger>
        <div class="min-w-0 pt-0.5">
          <StepperTitle
            class="block text-sm font-medium text-foreground transition-colors group-data-[disabled]:text-muted-foreground"
          >
            {{ item.title }}
          </StepperTitle>
          <StepperDescription
            v-if="item.description"
            class="mt-1 block text-sm text-muted-foreground"
          >
            {{ item.description }}
          </StepperDescription>
        </div>
      </div>
      <StepperSeparator
        v-if="item.step < items.length"
        class="my-2 ml-[1.125rem] h-7 w-px"
        :class="item.step < progressStep ? 'bg-primary' : 'bg-border'"
      />
    </StepperItem>
  </StepperRoot>
</template>

<script setup lang="ts">
  import { Check } from '@lucide/vue';
  import {
    StepperDescription,
    StepperIndicator,
    StepperItem,
    StepperRoot,
    StepperSeparator,
    StepperTitle,
    StepperTrigger,
  } from 'reka-ui';

  defineOptions({
    inheritAttrs: false,
  });

  export interface AppStepperItem {
    key: string;
    step: number;
    title: string;
    description?: string;
    completed?: boolean;
    disabled?: boolean;
  }

  withDefaults(
    defineProps<{
      modelValue: number;
      items: AppStepperItem[];
      progressStep?: number;
      ariaLabel?: string;
      orientation?: 'horizontal' | 'vertical';
      linear?: boolean;
    }>(),
    {
      progressStep: 0,
      ariaLabel: undefined,
      orientation: 'vertical',
      linear: false,
    }
  );

  const emit = defineEmits<{
    'update:modelValue': [value: number | undefined];
  }>();

  function handleUpdate(value: number | undefined) {
    emit('update:modelValue', value);
  }
</script>
