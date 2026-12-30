<template>
  <ComboboxRoot
    v-model:open="open"
    :model-value="modelValue"
    :disabled="disabled"
    :ignore-filter="!filterOptions"
    open-on-click
    @update:model-value="emit('update:modelValue', $event as ComboboxOptionValue)"
  >
    <ComboboxAnchor
      class="app-combobox-anchor"
      :class="[
        widthClass,
        disabled ? 'cursor-not-allowed opacity-60' : '',
        invalid ? 'app-input-error' : '',
        $attrs.class as HTMLAttributes['class'],
      ]"
      :style="$attrs.style as StyleValue"
    >
      <ComboboxInput
        ref="input"
        v-model="searchTerm"
        v-bind="inputAttrs"
        :display-value="displayValue"
        :placeholder="resolvedPlaceholder"
        :disabled="disabled"
        :aria-invalid="invalid ? 'true' : undefined"
        class="min-w-0 grow bg-transparent outline-none placeholder:text-muted-foreground disabled:cursor-not-allowed"
        @input="handleSearchInput"
        @compositionend="handleSearchCompositionEnd"
      />
      <AppClearButton
        v-if="showClearButton"
        :label="t('common.clearSelection')"
        :disabled="disabled"
        @click.stop="clear"
      />
      <ComboboxTrigger as-child>
        <button
          type="button"
          class="text-muted-foreground transition-colors hover:text-foreground disabled:cursor-not-allowed"
          :aria-label="t('common.toggleOptions')"
          :disabled="disabled"
        >
          <ChevronDown class="size-4" aria-hidden="true" />
        </button>
      </ComboboxTrigger>
    </ComboboxAnchor>
    <ComboboxPortal :disabled="!portal">
      <ComboboxContent
        position="popper"
        align="start"
        class="app-popover-content w-[var(--reka-combobox-trigger-width)] overflow-y-auto"
        :side-offset="4"
      >
        <ComboboxEmpty v-if="!loading" class="px-3 py-2 text-sm text-muted-foreground">
          {{ resolvedEmptyText }}
        </ComboboxEmpty>
        <ComboboxItem
          v-for="option in options"
          :key="String(option.value)"
          :value="option.value"
          :text-value="option.label"
          :disabled="option.disabled"
          class="app-option-item"
        >
          <span class="flex min-w-0 flex-1 items-center gap-2 overflow-hidden">
            <AppTruncatedText :text="option.label" as-child>
              <span>{{ option.label }}</span>
            </AppTruncatedText>
            <AppTruncatedText
              v-if="option.description"
              :text="option.description"
              class="max-w-[45%] shrink-0 text-sm text-muted-foreground"
              as-child
            >
              <span>{{ option.description }}</span>
            </AppTruncatedText>
          </span>
          <ComboboxItemIndicator>
            <Check class="size-4 shrink-0 text-primary" aria-hidden="true" />
          </ComboboxItemIndicator>
        </ComboboxItem>
        <div v-if="loading" class="px-3 py-2 text-sm text-muted-foreground">
          {{ t('common.loading') }}
        </div>
        <button
          v-if="hasMore && !loading"
          type="button"
          class="app-option-item w-full text-left"
          @pointerdown.prevent
          @click.stop="emit('load-more')"
        >
          {{ t('common.loadMore') }}
        </button>
      </ComboboxContent>
    </ComboboxPortal>
  </ComboboxRoot>
</template>

<script setup lang="ts">
  import { Check, ChevronDown } from '@lucide/vue';
  import { computed, ref, useAttrs, watch, type HTMLAttributes, type StyleValue } from 'vue';
  import { useI18n } from 'vue-i18n';
  import AppClearButton from '@/components/ui/AppClearButton.vue';
  import {
    ComboboxAnchor,
    ComboboxContent,
    ComboboxEmpty,
    ComboboxInput,
    ComboboxItem,
    ComboboxItemIndicator,
    ComboboxPortal,
    ComboboxRoot,
    ComboboxTrigger,
  } from 'reka-ui';
  import AppTruncatedText from '@/components/ui/AppTruncatedText.vue';

  export type ComboboxOptionValue = string | number;

  export interface ComboboxOption {
    value: ComboboxOptionValue;
    label: string;
    description?: string;
    disabled?: boolean;
  }

  defineOptions({ inheritAttrs: false });

  const props = withDefaults(
    defineProps<{
      modelValue?: ComboboxOptionValue;
      options: ComboboxOption[];
      placeholder?: string;
      disabled?: boolean;
      emptyText?: string;
      portal?: boolean;
      widthClass?: string;
      invalid?: boolean;
      filterOptions?: boolean;
      loading?: boolean;
      hasMore?: boolean;
      resetValue?: ComboboxOptionValue;
    }>(),
    {
      disabled: false,
      portal: true,
      widthClass: 'w-full',
      invalid: false,
      filterOptions: true,
      loading: false,
      hasMore: false,
    }
  );

  const emit = defineEmits<{
    'update:modelValue': [value: ComboboxOptionValue];
    search: [value: string];
    'load-more': [];
  }>();

  const attrs = useAttrs();
  const { t } = useI18n();
  const input = ref<InstanceType<typeof ComboboxInput>>();
  const open = ref(false);
  const searchTerm = ref('');

  const inputAttrs = computed(() =>
    Object.fromEntries(Object.entries(attrs).filter(([key]) => key !== 'class' && key !== 'style'))
  );
  const resolvedPlaceholder = computed(() => props.placeholder ?? t('common.pleaseSelect'));
  const resolvedEmptyText = computed(() => props.emptyText ?? t('common.noData'));

  function displayValue(value: unknown) {
    const option = props.options.find((item) => item.value === value);
    return option?.label ?? '';
  }

  const selectedLabel = computed(() => displayValue(props.modelValue));
  const showClearButton = computed(() => {
    if (props.disabled) {
      return false;
    }
    if (props.resetValue === undefined) {
      return hasValue(props.modelValue) || Boolean(searchTerm.value);
    }
    return (
      (hasValue(props.modelValue) && props.modelValue !== props.resetValue) ||
      (Boolean(searchTerm.value) && searchTerm.value !== selectedLabel.value)
    );
  });

  watch(
    [selectedLabel, open],
    ([label, isOpen]) => {
      if (!isOpen) {
        searchTerm.value = label;
      }
    },
    { immediate: true }
  );

  function handleSearchInput(event: Event) {
    if ('isComposing' in event && event.isComposing) {
      return;
    }
    const target = event.target;
    if (target instanceof HTMLInputElement) {
      emit('search', target.value);
    }
  }

  function handleSearchCompositionEnd(event: CompositionEvent) {
    const target = event.target;
    if (target instanceof HTMLInputElement) {
      emit('search', target.value);
    }
  }

  function hasValue(value: unknown) {
    return value !== undefined && value !== null && value !== '';
  }

  function clear() {
    open.value = false;
    const nextValue = props.resetValue ?? '';
    searchTerm.value = props.resetValue === undefined ? '' : displayValue(nextValue);
    emit('update:modelValue', nextValue);
    emit('search', '');
    input.value?.$el?.focus();
  }
</script>
