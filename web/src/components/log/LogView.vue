<template>
  <div class="flex h-full min-h-0 min-w-0 flex-1 flex-col">
    <div class="relative min-h-0 flex-1">
      <MonacoEditor
        :model-value="initialText"
        language="plaintext"
        height="100%"
        :readonly="true"
        @mount="mountEditor"
      />
      <div
        v-if="!state?.text"
        role="status"
        aria-live="polite"
        class="pointer-events-none absolute inset-0 flex items-center justify-center text-sm text-muted-foreground"
      >
        {{ emptyText }}
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
  import type { editor, IDisposable } from 'monaco-editor';
  import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import MonacoEditor from '@/components/ui/MonacoEditor.vue';
  import type { LogState } from '@/composables/useLogStream';

  const LF_EOL = 0 as editor.EndOfLineSequence;

  const props = defineProps<{ state?: LogState }>();
  const { t } = useI18n();
  const initialText = ref(props.state?.text ?? '');
  const emptyText = computed(() =>
    t(
      props.state?.status === 'complete' || props.state?.status === 'error'
        ? 'logs.empty'
        : 'logs.waiting'
    )
  );

  let instance: editor.IStandaloneCodeEditor | undefined;
  let scrollListener: IDisposable | undefined;
  let applyToken = 0;
  let activeApplyToken = 0;
  let version = props.state?.version ?? 0;
  let appliedRemovedLines = props.state?.removedLines ?? 0;

  function runApplying(fn: () => void) {
    const token = ++applyToken;
    activeApplyToken = token;
    try {
      fn();
    } finally {
      void nextTick(() => {
        if (activeApplyToken === token) {
          activeApplyToken = 0;
        }
      });
    }
  }

  function setModelValueLF(model: editor.ITextModel | null | undefined, value: string) {
    if (!model) {
      return;
    }
    model.setValue(value);
    model.setEOL(LF_EOL);
  }

  function bottom() {
    if (instance) {
      instance.setScrollTop(instance.getScrollHeight());
    }
  }

  function save() {
    if (instance) {
      props.state?.saveViewState(instance.saveViewState());
    }
  }

  function follow() {
    const following = !props.state?.follow;
    props.state?.setFollow(following);
    if (following) {
      runApplying(() => {
        bottom();
        save();
      });
    }
  }

  function find() {
    void instance?.getAction('actions.find')?.run();
  }

  defineExpose({ find, follow });

  function mountEditor(ed: editor.IStandaloneCodeEditor) {
    scrollListener?.dispose();
    scrollListener = undefined;
    instance = ed;
    runApplying(() => {
      ed.updateOptions({ contextmenu: false, find: { addExtraSpaceOnTop: false } });
      setModelValueLF(ed.getModel(), props.state?.text ?? '');
      version = props.state?.version ?? 0;
      appliedRemovedLines = props.state?.removedLines ?? 0;
      if (props.state?.follow) {
        bottom();
      } else if (props.state?.viewState) {
        ed.restoreViewState(props.state.viewState);
      }
    });
    scrollListener = ed.onDidScrollChange((event) => {
      if (activeApplyToken !== 0 || !props.state || !instance) {
        return;
      }
      if (!event.scrollTopChanged) {
        if (event.scrollHeightChanged && props.state.follow) {
          runApplying(() => {
            bottom();
          });
        }
        return;
      }
      props.state.setFollow(
        instance.getScrollTop() + instance.getLayoutInfo().height >= instance.getScrollHeight() - 8
      );
      save();
    });
  }

  watch(
    () => props.state,
    (state, previous) => {
      if (!instance) {
        initialText.value = state?.text ?? '';
        version = state?.version ?? 0;
        appliedRemovedLines = state?.removedLines ?? 0;
        return;
      }
      const ed = instance;
      runApplying(() => {
        if (previous) {
          previous.saveViewState(ed.saveViewState());
        }
        setModelValueLF(ed.getModel(), state?.text ?? '');
        version = state?.version ?? 0;
        appliedRemovedLines = state?.removedLines ?? 0;
        if (state?.follow) {
          bottom();
        } else if (state?.viewState) {
          ed.restoreViewState(state.viewState);
        }
      });
    }
  );

  watch(
    () => props.state?.version,
    () => {
      const state = props.state;
      const ed = instance;
      const model = ed?.getModel();
      if (!state || !ed || !model) {
        if (!ed) {
          initialText.value = state?.text ?? '';
        }
        return;
      }
      runApplying(() => {
        const scrollTop = ed.getScrollTop();
        const visibleLine = ed.getVisibleRanges()[0]?.startLineNumber ?? 1;
        const lineOffset = ed.getTopForLineNumber(visibleLine) - scrollTop;
        const removedDelta = Math.max(0, (state.removedLines ?? 0) - appliedRemovedLines);
        if (state.patch && state.version === version + 1) {
          const end = model.getPositionAt(model.getValueLength());
          model.applyEdits([
            {
              range: {
                startLineNumber: end.lineNumber,
                startColumn: end.column,
                endLineNumber: end.lineNumber,
                endColumn: end.column,
              },
              text: state.patch.append,
            },
          ]);
          if (state.patch.removedChars) {
            const removeEnd = model.getPositionAt(state.patch.removedChars);
            model.applyEdits([
              {
                range: {
                  startLineNumber: 1,
                  startColumn: 1,
                  endLineNumber: removeEnd.lineNumber,
                  endColumn: removeEnd.column,
                },
                text: '',
              },
            ]);
          }
        } else {
          setModelValueLF(model, state.text);
        }
        version = state.version;
        appliedRemovedLines = state.removedLines ?? 0;
        if (state.follow) {
          bottom();
        } else {
          ed.setScrollTop(
            Math.max(
              0,
              ed.getTopForLineNumber(Math.max(1, visibleLine - removedDelta)) - lineOffset
            )
          );
        }
        save();
      });
    },
    { flush: 'post' }
  );

  onBeforeUnmount(() => {
    save();
    scrollListener?.dispose();
    scrollListener = undefined;
    instance = undefined;
  });
</script>
