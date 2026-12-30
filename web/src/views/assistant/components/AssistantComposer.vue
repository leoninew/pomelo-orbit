<template>
  <form class="shrink-0 px-4 pb-4 pt-2 sm:px-6 sm:pb-5" novalidate @submit.prevent="emit('send')">
    <div class="dialogue-composer mx-auto w-full max-w-[78rem] rounded-lg p-3">
      <AppTextarea
        :model-value="modelValue"
        class="dialogue-composer-input data-[disabled]:opacity-60"
        :placeholder="t('assistant.placeholder')"
        :aria-label="t('assistant.placeholder')"
        :aria-describedby="composerHintId"
        :disabled="pending || disabled"
        rows="2"
        @update:model-value="emit('update:modelValue', String($event ?? ''))"
        @keydown="handleKeydown"
      />
      <div class="mt-3 flex flex-wrap items-center justify-between gap-3">
        <p :id="composerHintId" class="px-1 text-sm text-muted-foreground">
          {{ t('assistant.inputHint') }}
        </p>
        <button
          v-if="pending"
          class="app-button ml-auto shrink-0"
          type="button"
          @click="emit('stop')"
        >
          <Square class="size-4" aria-hidden="true" />
          {{ t('assistant.stop') }}
        </button>
        <button
          v-else
          class="app-button-primary ml-auto shrink-0"
          type="submit"
          :disabled="disabled || !modelValue.trim()"
        >
          <Send class="size-4" aria-hidden="true" />
          {{ t('assistant.send') }}
        </button>
      </div>
    </div>
  </form>
</template>

<script setup lang="ts">
  import { Send, Square } from '@lucide/vue';
  import { useId } from 'vue';
  import { useI18n } from 'vue-i18n';
  import AppTextarea from '@/components/ui/AppTextarea.vue';

  defineProps<{
    modelValue: string;
    pending: boolean;
    disabled: boolean;
  }>();

  const emit = defineEmits<{
    'update:modelValue': [value: string];
    send: [];
    stop: [];
  }>();

  const { t } = useI18n();
  const composerHintId = useId();

  function handleKeydown(event: KeyboardEvent) {
    if (event.key !== 'Enter' || event.shiftKey || event.altKey || event.ctrlKey || event.metaKey) {
      return;
    }
    if (event.isComposing || event.keyCode === 229) {
      return;
    }
    event.preventDefault();
    emit('send');
  }
</script>

<style scoped>
  .dialogue-composer {
    border: 1px solid hsl(var(--input));
    background: hsl(var(--card));
    box-shadow: var(--orbit-shadow-card);
    transition:
      border-color 150ms,
      box-shadow 150ms;
  }

  .dialogue-composer:hover {
    border-color: hsl(var(--muted-foreground) / 0.5);
  }

  .dialogue-composer:focus-within {
    border-color: hsl(var(--ring));
    box-shadow:
      var(--orbit-shadow-card),
      0 0 0 2px hsl(var(--ring) / 0.2);
  }

  .dialogue-composer-input {
    min-height: 0;
    resize: none;
    border: 0;
    background: transparent;
    padding: 0.25rem;
  }

  .dialogue-composer-input:hover,
  .dialogue-composer-input:focus-within {
    background: transparent;
    box-shadow: none;
  }

  .dialogue-composer-input :deep(.app-textarea-element) {
    field-sizing: content;
    height: auto;
    min-height: 2.75rem;
    max-height: min(12.375rem, 25dvh);
    overflow-y: auto;
  }

  @media (prefers-reduced-motion: reduce) {
    .dialogue-composer {
      transition: none;
    }
  }
</style>
