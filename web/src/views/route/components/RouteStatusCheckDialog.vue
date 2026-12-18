<template>
  <AppDialog
    :open="open"
    :title="t('route.statusCheck.title')"
    width-class="w-[min(960px,calc(100vw-32px))]"
    @update:open="handleOpenChange"
  >
    <AppLoadingState v-if="loading" size="compact" :label="t('route.statusCheck.querying')" />
    <template v-else-if="result">
      <p class="text-sm text-muted-foreground">
        {{ t('route.statusCheck.checkedAt', { time: formatTime(result.checked_at) }) }}
      </p>
      <div class="max-h-96 overflow-auto" aria-live="polite">
        <table v-if="result.items.length" class="app-data-table min-w-[780px] table-fixed">
          <colgroup>
            <col class="w-[14%]" />
            <col class="w-[10%]" />
            <col class="w-[26%]" />
            <col class="w-[26%]" />
            <col class="w-[14%]" />
            <col class="w-[10%]" />
          </colgroup>
          <thead>
            <tr>
              <th>{{ t('route.fields.name') }}</th>
              <th>{{ t('route.fields.protocol') }}</th>
              <th>{{ t('route.statusCheck.expectedRule') }}</th>
              <th>{{ t('route.statusCheck.observedRule') }}</th>
              <th>{{ t('route.statusCheck.result') }}</th>
              <th>{{ t('common.operation') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="item in result.items"
              :key="item.route_id || `${item.runtime_status}:${item.route_name}`"
            >
              <td class="align-top break-words">
                <div class="text-foreground">{{ item.route_name }}</div>
                <div
                  v-if="item.runtime_status !== 'orphan'"
                  class="mt-0.5 text-sm text-muted-foreground"
                >
                  {{
                    item.recorded_enabled ? t('route.status.enabled') : t('route.status.disabled')
                  }}
                  · {{ t(routeSyncStatusKey(item.sync_status)) }}
                </div>
              </td>
              <td class="align-top whitespace-nowrap">
                <AppBadge variant="category" :tone="routeProtocolBadgeTone(item.protocol)">
                  {{ item.protocol.toUpperCase() }}
                </AppBadge>
              </td>
              <td class="align-top break-words text-foreground">
                {{
                  item.expected_rule ||
                  (item.runtime_status === 'orphan'
                    ? t('route.statusCheck.noOrbitRecord')
                    : !item.recorded_enabled
                      ? t('route.status.disabled')
                      : '-')
                }}
              </td>
              <td class="align-top break-words">
                <div class="text-foreground">{{ item.observed_rule || '-' }}</div>
                <ul
                  v-if="item.differences.length"
                  class="mt-1 space-y-0.5 text-sm text-[var(--orbit-signal-warning-ink)]"
                >
                  <li v-for="(diff, idx) in item.differences" :key="idx">{{ diff }}</li>
                </ul>
              </td>
              <td class="align-top break-words">
                <AppTooltip
                  :content="item.differences.length ? item.differences.join('\n') : undefined"
                >
                  <AppBadge
                    variant="status"
                    :tone="routeRuntimeStatusTone(item.runtime_status)"
                    :class="item.differences.length ? 'cursor-help' : undefined"
                    :tabindex="item.differences.length ? 0 : undefined"
                  >
                    {{ t(`route.statusCheck.results.${item.runtime_status}`) }}
                    <Info
                      v-if="item.differences.length"
                      class="size-3 shrink-0"
                      aria-hidden="true"
                    />
                  </AppBadge>
                </AppTooltip>
              </td>
              <td class="app-table-actions align-top whitespace-nowrap">
                <button
                  v-if="canSyncStatusCheckItem(item)"
                  type="button"
                  class="app-link"
                  @click="syncSingle(item.route_id)"
                >
                  {{ t('route.actions.sync') }}
                </button>
                <button
                  v-else-if="canCleanOrphanStatusCheckItem(item)"
                  type="button"
                  class="app-link-warning"
                  @click="cleanOrphan(item.route_name)"
                >
                  {{ t('route.statusCheck.cleanOrphan') }}
                </button>
                <span v-else class="text-muted-foreground">-</span>
              </td>
            </tr>
          </tbody>
        </table>
        <p v-else class="text-sm text-muted-foreground">{{ t('route.statusCheck.empty') }}</p>
      </div>
    </template>
    <p v-if="error" class="app-field-error break-words" role="alert">{{ error }}</p>
    <template #footer>
      <div class="flex flex-wrap items-center justify-end gap-2">
        <button type="button" class="app-button" @click="handleOpenChange(false)">
          {{ t('common.close') }}
        </button>
        <button
          type="button"
          class="app-button-primary"
          :disabled="loading || !projectId"
          @click="loadStatus"
        >
          {{ t('route.statusCheck.recheck') }}
        </button>
      </div>
    </template>
  </AppDialog>
</template>

<script setup lang="ts">
  import { Info } from '@lucide/vue';
  import { onBeforeUnmount, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { routeApi } from '@/api/route/route';
  import { routeSyncStatusKey } from '@/components/route/routeForm';
  import AppBadge from '@/components/ui/AppBadge.vue';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import AppTooltip from '@/components/ui/AppTooltip.vue';
  import { useToast } from '@/composables/useToast';
  import type { RouteStatusCheckResp } from '@/gen/proto/orbit/v1/route/route';
  import { formatTime } from '@/utils/time';
  import {
    canCleanOrphanStatusCheckItem,
    canSyncStatusCheckItem,
    routeProtocolBadgeTone,
    routeRuntimeStatusTone,
    type RouteStatusSyncTarget,
  } from './routeStatusCheck';

  const props = defineProps<{ open: boolean; projectId: string }>();
  const emit = defineEmits<{
    'update:open': [open: boolean];
    sync: [target: RouteStatusSyncTarget];
  }>();

  const { t } = useI18n();
  const toast = useToast();
  const result = ref<RouteStatusCheckResp>();
  const loading = ref(false);
  const error = ref('');
  let generation = 0;

  watch(
    () => [props.open, props.projectId] as const,
    ([open, projectId]) => {
      generation++;
      result.value = undefined;
      error.value = '';
      loading.value = false;
      if (open && projectId) {
        void loadStatus();
      }
    },
    { immediate: true }
  );
  onBeforeUnmount(() => generation++);

  function handleOpenChange(open: boolean) {
    emit('update:open', open);
  }

  async function loadStatus() {
    if (loading.value || !props.open || !props.projectId) {
      return;
    }
    const current = ++generation;
    const projectId = props.projectId;
    loading.value = true;
    error.value = '';
    result.value = undefined;
    try {
      const response = await routeApi.checkStatus(projectId);
      if (current !== generation) {
        return;
      }
      if (
        response.items.length > 0 &&
        response.items.every((item) => item.runtime_status === 'consistent')
      ) {
        toast.success(t('route.statusCheck.allConsistent'));
        emit('update:open', false);
        return;
      }
      result.value = response;
    } catch (cause) {
      if (current === generation) {
        error.value = cause instanceof Error ? cause.message : t('route.statusCheck.failed');
      }
    } finally {
      if (current === generation) {
        loading.value = false;
      }
    }
  }

  function syncSingle(routeId: string) {
    emit('update:open', false);
    emit('sync', { routeId });
  }

  function cleanOrphan(orphanRouteName: string) {
    emit('update:open', false);
    emit('sync', { orphanRouteName });
  }
</script>
