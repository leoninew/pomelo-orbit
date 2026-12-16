<template>
  <div>
    <div role="tablist" class="mb-4 flex border-b border-border">
      <button
        v-for="tab in tabs"
        :key="tab.value"
        role="tab"
        type="button"
        :aria-selected="activeScope === tab.value"
        class="app-tab"
        @click="activeScope = tab.value"
      >
        {{ tab.label }} ({{ tab.count }})
      </button>
    </div>
    <div role="tabpanel" class="overflow-x-auto">
      <AppEmptyState v-if="visibleVariables.length === 0" size="compact" />
      <table v-else class="app-data-table min-w-[1020px]">
        <thead>
          <tr>
            <th>{{ t('variableDeclaration.name') }}</th>
            <th>类型</th>
            <th>{{ t('variableDeclaration.stage') }}</th>
            <th>{{ t('variableDeclaration.description') }}</th>
            <th>{{ t('variableDeclaration.value') }}</th>
            <th v-if="!readonly" class="w-32">{{ t('common.operation') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="variable in visibleVariables"
            :key="variableKey(variable)"
            :class="isUserModified(variable) ? 'bg-[var(--workspace-brand-soft)]/35' : ''"
          >
            <td>
              <div class="flex flex-wrap items-center gap-2">
                <span class="text-foreground">{{ variable.name }}</span>
                <AppBadge
                  v-if="statusBadge(variable)"
                  variant="pill"
                  :tone="statusBadge(variable)!.tone"
                >
                  {{ statusBadge(variable)!.label }}
                </AppBadge>
              </div>
            </td>
            <td>
              <AppBadge variant="category">{{ variable.kind }}</AppBadge>
            </td>
            <td>
              <AppTruncatedText
                v-if="variable.stage_binding"
                :text="stageLabel(variable)"
                class="max-w-40 text-foreground"
              />
              <span v-else class="text-muted-foreground">
                {{ t('variableDeclaration.global') }}
              </span>
            </td>
            <td>
              <AppTruncatedText
                v-if="variableDescription(variable)"
                :text="variableDescription(variable)"
                class="max-w-md text-muted-foreground"
              />
            </td>
            <td>
              <div class="min-w-0 max-w-sm">
                <AppTruncatedText
                  v-if="displayValue(variable)"
                  :text="displayValue(variable)"
                  :class="
                    isUserModified(variable)
                      ? 'text-[var(--workspace-brand-ink)]'
                      : 'text-foreground'
                  "
                />
                <div
                  v-if="originalInfo(variable)"
                  class="mt-0.5 flex min-w-0 items-center gap-1 text-sm text-muted-foreground"
                >
                  <span class="shrink-0">{{ originalInfo(variable)!.label }}：</span>
                  <AppTruncatedText :text="originalInfo(variable)!.value" class="min-w-0" />
                </div>
              </div>
            </td>
            <td v-if="!readonly" class="app-table-actions w-32">
              <div class="flex items-center gap-3">
                <button v-if="canEdit(variable)" class="app-link" @click="emit('edit', variable)">
                  {{ t('common.edit') }}
                </button>
                <button
                  v-if="canEdit(variable)"
                  class="app-link-danger"
                  @click="emit('delete', variable)"
                >
                  {{ t('common.reset') }}
                </button>
                <button
                  v-if="canOverride(variable)"
                  class="app-link"
                  @click="emit('override', variable)"
                >
                  {{ t('common.edit') }}
                </button>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>
</template>

<script setup lang="ts">
  import { useI18n } from 'vue-i18n';
  import { computed, ref } from 'vue';
  import AppBadge, { type BadgeTone } from '@/components/ui/AppBadge.vue';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppTruncatedText from '@/components/ui/AppTruncatedText.vue';
  import type { VariableResp } from '@/gen/proto/orbit/v1/common/common';
  import {
    activeVariableConfiguration,
    formatVariableValue,
    variableOverrideState,
  } from '@/utils/variableDeclaration';

  const props = withDefaults(
    defineProps<{
      variables: VariableResp[];
      readonly?: boolean;
      allowOverride?: boolean;
    }>(),
    { readonly: false, allowOverride: false }
  );

  const { t } = useI18n();

  const emit = defineEmits<{
    (e: 'edit', variable: VariableResp): void;
    (e: 'delete', variable: VariableResp): void;
    (e: 'override', variable: VariableResp): void;
  }>();

  type VariableScope = 'global' | 'stage';

  const activeScope = ref<VariableScope>('global');
  const globalVariables = computed(() =>
    props.variables.filter((variable) => variable.scope === 'global')
  );
  const stageVariables = computed(() =>
    props.variables.filter((variable) => variable.scope === 'stage')
  );
  const visibleVariables = computed(() =>
    activeScope.value === 'global' ? globalVariables.value : stageVariables.value
  );
  const tabs = computed(() => [
    { value: 'global' as const, label: '全局变量', count: globalVariables.value.length },
    { value: 'stage' as const, label: '阶段变量', count: stageVariables.value.length },
  ]);

  function variableKey(variable: VariableResp) {
    return (
      variable.name + ':' + (variable.stage_binding?.stage_id || 'global') + ':' + variable.kind
    );
  }

  function stageLabel(variable: VariableResp) {
    return variable.stage_binding?.stage_name || variable.stage_binding?.stage_id || '';
  }

  function variableDescription(variable: VariableResp) {
    return (
      variable.stage_override?.description ||
      variable.global_configuration?.description ||
      variable.configuration?.description ||
      ''
    );
  }

  function displayValue(variable: VariableResp) {
    return formatVariableValue(
      activeVariableConfiguration(variable),
      t('variableDeclaration.secretSet')
    );
  }

  function isUserModified(variable: VariableResp) {
    if (props.readonly) {
      return false;
    }
    const { status } = variableOverrideState(variable);
    return status === 'overridden' || status === 'modified';
  }

  function statusBadge(variable: VariableResp): { label: string; tone: BadgeTone } | undefined {
    if (props.readonly) {
      return undefined;
    }
    const { status } = variableOverrideState(variable);
    if (status === 'overridden') {
      return { label: t('variableDeclaration.overridden'), tone: 'primary' };
    }
    if (status === 'modified') {
      return { label: t('variableDeclaration.modified'), tone: 'primary' };
    }
    if (status === 'inherited_global') {
      return { label: t('variableDeclaration.inheritedGlobal'), tone: 'info' };
    }
    return undefined;
  }

  function originalInfo(variable: VariableResp): { label: string; value: string } | undefined {
    if (props.readonly) {
      return undefined;
    }
    const { original } = variableOverrideState(variable);
    if (!original) {
      return undefined;
    }
    const value = formatVariableValue(original.configuration, t('variableDeclaration.secretSet'));
    if (!value) {
      return undefined;
    }
    const labelKey =
      original.source === 'template'
        ? 'variableDeclaration.originalTemplate'
        : original.source === 'global'
          ? 'variableDeclaration.originalGlobal'
          : 'variableDeclaration.originalDefault';
    return { label: t(labelKey), value };
  }

  function canEdit(variable: VariableResp) {
    return (
      !props.readonly &&
      variable.editable &&
      Boolean(variable.configuration?.editable || variable.stage_override?.editable)
    );
  }

  function canOverride(variable: VariableResp) {
    return (
      !props.readonly &&
      props.allowOverride &&
      variable.editable &&
      variable.scope === 'stage' &&
      !variable.configuration?.editable &&
      !variable.stage_override?.editable
    );
  }
</script>
