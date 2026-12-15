<template>
  <AppEmptyState
    v-if="environment.accesses.length === 0"
    size="compact"
    :message="t('project.environment.access.empty')"
  />
  <div v-else class="overflow-x-auto">
    <table class="app-data-table table-fixed min-w-[900px]">
      <colgroup>
        <col class="w-[18%]" />
        <col class="w-36" />
        <col />
        <col class="w-28" />
        <col class="w-24" />
        <col class="w-28" />
        <col class="w-56" />
      </colgroup>
      <thead>
        <tr>
          <th>{{ t('project.environment.access.columns.name') }}</th>
          <th>{{ t('project.environment.access.columns.type') }}</th>
          <th>{{ t('project.environment.access.columns.target') }}</th>
          <th>{{ t('common.status') }}</th>
          <th>{{ t('project.environment.access.columns.probe') }}</th>
          <th>{{ t('project.environment.lastProbeAt') }}</th>
          <th>{{ t('common.operation') }}</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="access in environment.accesses" :key="access.id">
          <td class="max-w-0 text-foreground">
            <AppTruncatedText :text="access.name" />
          </td>

          <td class="whitespace-nowrap text-foreground">
            {{ t(`project.environment.targetTypes.${access.target_type}`) }}
          </td>

          <td class="max-w-0">
            <AppTruncatedText
              v-if="accessTargetText(access)"
              :text="accessTargetText(access)"
              class="text-foreground"
            />
            <span v-else class="text-muted-foreground">
              {{ t('project.environment.access.localNodeUnbound') }}
            </span>
          </td>

          <td class="whitespace-nowrap">
            <AppBadge v-if="access.is_active_on_node" variant="status" tone="success">
              {{ t('project.environment.access.status.active') }}
            </AppBadge>
            <AppBadge v-else-if="access.needs_local_claim" variant="status" tone="warning">
              {{ t('project.environment.access.status.unbound') }}
            </AppBadge>
            <AppBadge v-else variant="status" tone="default">
              <CircleMinus class="size-4 shrink-0" aria-hidden="true" />
              {{ t('project.environment.access.status.inactive') }}
            </AppBadge>
          </td>

          <td class="whitespace-nowrap">
            <AppBadge
              v-if="access.last_probe_status"
              variant="status"
              :tone="access.last_probe_status === 'succeeded' ? 'success' : 'error'"
              :title="access.last_probe_diagnostic || undefined"
            >
              {{ t(`project.environment.probeStates.${access.last_probe_status}`) }}
            </AppBadge>
            <span v-else class="text-muted-foreground">-</span>
          </td>

          <td class="whitespace-nowrap">
            <AppTableTime v-if="access.last_probe_at" :time="access.last_probe_at" />
            <span v-else class="text-muted-foreground">-</span>
          </td>

          <td class="app-table-actions whitespace-nowrap">
            <div class="flex items-center gap-3">
              <template v-if="!access.is_active_on_node">
                <button
                  v-if="access.can_activate_on_node"
                  type="button"
                  class="app-link-success"
                  :disabled="busy"
                  data-action="activate"
                  :data-access-id="access.id"
                  @click="emit('activate', access)"
                >
                  {{
                    access.needs_local_claim
                      ? t('project.environment.access.claimAndActivate')
                      : t('project.environment.access.activate')
                  }}
                </button>
                <AppTooltip v-else :content="activationDisabledMessage(access)">
                  <span tabindex="0">
                    <button
                      type="button"
                      class="app-link"
                      disabled
                      :title="activationDisabledMessage(access)"
                      data-action="activate"
                      :data-access-id="access.id"
                    >
                      {{
                        access.needs_local_claim
                          ? t('project.environment.access.claimAndActivate')
                          : t('project.environment.access.activate')
                      }}
                    </button>
                  </span>
                </AppTooltip>
              </template>

              <button
                v-if="canProbe(access)"
                type="button"
                class="app-link"
                :disabled="busy"
                :aria-busy="probingAccessId === access.id"
                data-action="probe"
                :data-access-id="access.id"
                @click="emit('probe', access)"
              >
                {{
                  probingAccessId === access.id
                    ? t('project.environment.probing')
                    : t('project.environment.probe')
                }}
              </button>
              <AppTooltip v-else :content="probeDisabledMessage(access)">
                <span tabindex="0">
                  <button
                    type="button"
                    class="app-link"
                    disabled
                    :title="probeDisabledMessage(access)"
                    data-action="probe"
                    :data-access-id="access.id"
                  >
                    {{ t('project.environment.probe') }}
                  </button>
                </span>
              </AppTooltip>

              <button
                type="button"
                class="app-link"
                :disabled="busy"
                data-action="edit"
                :data-access-id="access.id"
                @click="emit('edit', access)"
              >
                {{ t('common.edit') }}
              </button>

              <AppActionMenu
                v-if="access.target_type === 'ssh'"
                :options="sshMoreOptions"
                @select="handleMoreAction($event, access)"
              >
                <template #trigger>
                  <button
                    type="button"
                    class="app-link inline-flex items-center gap-1"
                    :disabled="busy"
                    data-action="more"
                    :data-access-id="access.id"
                  >
                    {{ t('project.environment.access.more') }}
                    <ChevronDown class="size-4" aria-hidden="true" />
                  </button>
                </template>
              </AppActionMenu>

              <button
                v-else
                type="button"
                class="app-link-danger"
                :disabled="busy"
                data-action="delete"
                :data-access-id="access.id"
                @click="emit('delete', access)"
              >
                {{ t('common.delete') }}
              </button>
            </div>
          </td>
        </tr>
      </tbody>
    </table>
  </div>
</template>

<script setup lang="ts">
  import { ChevronDown, CircleMinus } from '@lucide/vue';
  import { computed } from 'vue';
  import { useI18n } from 'vue-i18n';
  import AppActionMenu from '@/components/ui/AppActionMenu.vue';
  import AppBadge from '@/components/ui/AppBadge.vue';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppTableTime from '@/components/ui/AppTableTime.vue';
  import AppTooltip from '@/components/ui/AppTooltip.vue';
  import AppTruncatedText from '@/components/ui/AppTruncatedText.vue';
  import type {
    EnvironmentAccessResp,
    EnvironmentResp,
  } from '@/gen/proto/orbit/v1/environment/environment';
  import {
    accessActivationDisabledReason,
    accessProbeDisabledReason,
    canProbeEnvironmentAccess,
  } from '@/components/environment/environmentForm';

  const props = withDefaults(
    defineProps<{
      environment: EnvironmentResp;
      busy?: boolean;
      probingAccessId?: string;
    }>(),
    {
      busy: false,
      probingAccessId: '',
    }
  );

  const emit = defineEmits<{
    activate: [access: EnvironmentAccessResp];
    probe: [access: EnvironmentAccessResp];
    'ssh-command': [access: EnvironmentAccessResp];
    edit: [access: EnvironmentAccessResp];
    delete: [access: EnvironmentAccessResp];
  }>();

  const { t } = useI18n();

  const sshMoreOptions = computed(() => [
    { value: 'ssh-command', label: t('project.initialization.sshCommand') },
    { value: 'delete', label: t('common.delete'), destructive: true },
  ]);

  function accessTargetText(access: EnvironmentAccessResp): string {
    if (access.target_type === 'ssh' && access.ssh) {
      return `${access.ssh.username}@${access.ssh.host}:${access.ssh.port}`;
    }
    return access.local_node_id || '';
  }

  function handleMoreAction(action: string, access: EnvironmentAccessResp) {
    if (action === 'ssh-command') {
      emit('ssh-command', access);
    } else if (action === 'delete') {
      emit('delete', access);
    }
  }

  function canProbe(access: EnvironmentAccessResp): boolean {
    return canProbeEnvironmentAccess(access, props.environment.current_node_id);
  }

  function activationDisabledMessage(access: EnvironmentAccessResp): string {
    const reason = accessActivationDisabledReason(access, props.environment);
    if (reason === 'missing_node_id') {
      return t('project.environment.access.cannotActivateMissingNodeId');
    }
    if (reason === 'platform_mismatch') {
      const localPlatform = props.environment.local_display?.platform || '';
      const envPlatform = props.environment.platform || '';
      return t('project.environment.access.cannotActivatePlatformMismatch', {
        localPlatform: localPlatform
          ? t(`project.environment.platforms.${localPlatform}`)
          : t('common.notSet'),
        envPlatform: envPlatform
          ? t(`project.environment.platforms.${envPlatform}`)
          : t('common.notSet'),
      });
    }
    return t('project.environment.access.cannotActivateOtherNode', {
      nodeId: access.local_node_id || t('common.notSet'),
      currentNodeId: props.environment.current_node_id || t('common.notSet'),
    });
  }

  function probeDisabledMessage(access: EnvironmentAccessResp): string {
    const reason = accessProbeDisabledReason(access, props.environment.current_node_id);
    if (reason === 'missing_node_id') {
      return t('project.environment.access.cannotProbeMissingNodeId');
    }
    if (reason === 'needs_local_claim') {
      return t('project.environment.access.cannotProbeNeedsClaim');
    }
    return t('project.environment.access.cannotProbeOtherNode', {
      nodeId: access.local_node_id || t('common.notSet'),
    });
  }
</script>
