<template>
  <div class="monaco-editor-wrapper" :class="wrapperClass">
    <vue-monaco-editor
      v-model:value="content"
      :language="language"
      :theme="editorTheme"
      :options="editorOptions"
      :height="height"
      @mount="handleMount"
    />
  </div>
</template>

<script setup lang="ts">
  import { computed, onBeforeUnmount, shallowRef, watch } from 'vue';
  import { useTheme } from '@/composables/useTheme';
  import type { editor } from 'monaco-editor';

  interface Props {
    modelValue: string;
    language?: string;
    height?: string | number;
    readonly?: boolean;
    hasError?: boolean;
  }

  const props = withDefaults(defineProps<Props>(), {
    language: 'shell',
    height: '400px',
    readonly: false,
    hasError: false,
  });

  const emit = defineEmits<{
    'update:modelValue': [value: string];
    mount: [editor: editor.IStandaloneCodeEditor];
  }>();

  const { effectiveTheme } = useTheme();
  const editorInstance = shallowRef<editor.IStandaloneCodeEditor>();

  const content = computed({
    get: () => props.modelValue,
    set: (value: string) => emit('update:modelValue', value),
  });

  const editorTheme = computed(() => (effectiveTheme.value === 'dark' ? 'vs-dark' : 'vs'));

  const wrapperClass = computed(() => ({
    'monaco-editor-error': props.hasError,
    'monaco-editor-readonly': props.readonly,
  }));

  const editorOptions = computed<editor.IStandaloneEditorConstructionOptions>(() => ({
    minimap: { enabled: false },
    fontSize: 12,
    lineNumbers: 'on',
    scrollBeyondLastLine: false,
    automaticLayout: true,
    tabSize: 2,
    wordWrap: 'on',
    readOnly: props.readonly,
    scrollbar: {
      verticalScrollbarSize: 8,
      horizontalScrollbarSize: 8,
    },
    padding: {
      top: 8,
      bottom: 8,
    },
    renderLineHighlight: props.readonly ? 'none' : 'line',
    overviewRulerBorder: false,
    hideCursorInOverviewRuler: true,
    overviewRulerLanes: 0,
  }));

  function handleMount(instance: editor.IStandaloneCodeEditor) {
    editorInstance.value = instance;
    emit('mount', instance);
  }

  watch(editorTheme, (newTheme) => {
    if (editorInstance.value) {
      editorInstance.value.updateOptions({ theme: newTheme });
    }
  });

  onBeforeUnmount(() => {
    editorInstance.value = undefined;
  });
</script>

<style scoped>
  .monaco-editor-wrapper {
    height: 100%;
    overflow: hidden;
    border: 1px solid hsl(var(--border));
    border-radius: 0.375rem;
    background: hsl(var(--card));
  }

  .monaco-editor-error {
    border-color: hsl(var(--destructive));
  }

  .monaco-editor-readonly {
    background: hsl(var(--muted) / 0.3);
  }

  .monaco-editor-wrapper :deep(.monaco-editor) {
    border-radius: inherit;
  }
</style>
