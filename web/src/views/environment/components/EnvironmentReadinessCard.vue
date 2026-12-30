<template>
  <DetailInfoCard :title="t('project.environment.sections.readiness')">
    <template #actions>
      <button
        v-if="activeAccess?.target_type === 'ssh'"
        type="button"
        class="app-button"
        :disabled="operating"
        @click="emit('ssh-command', activeAccess)"
      >
        <KeyRound class="size-4" aria-hidden="true" />
        {{ t('project.initialization.sshCommand') }}
      </button>
      <button
        v-if="activeAccess"
        type="button"
        class="app-button"
        :disabled="operating || !canProbeActiveAccess"
        :aria-busy="probingAccessId === activeAccess.id"
        @click="emit('probe', activeAccess)"
      >
        <RefreshCw
          class="size-4"
          :class="{ 'animate-spin': probingAccessId === activeAccess.id }"
          aria-hidden="true"
        />
        {{
          probingAccessId === activeAccess.id
            ? t('project.environment.probing')
            : t('project.environment.probe')
        }}
      </button>
      <AppTooltip
        :content="!activeAccess ? t('project.environment.terminalRequiresActiveAccess') : undefined"
      >
        <span :tabindex="!activeAccess ? 0 : undefined">
          <button
            type="button"
            class="app-button-primary"
            :disabled="!activeAccess"
            @click="emit('open-terminal')"
          >
            <SquareTerminal class="size-4" aria-hidden="true" />
            {{ t('project.environment.terminal.title') }}
          </button>
        </span>
      </AppTooltip>
    </template>
    <AppEmptyState
      v-if="!activeAccess"
      size="compact"
      :message="t('project.environment.noActiveAccess')"
    />
    <dl v-else class="app-detail-info-grid">
      <div>
        <dt>{{ t('project.environment.activeAccess') }}</dt>
        <dd class="break-all">
          {{ activeAccess.name }}
        </dd>
      </div>
      <div>
        <dt>{{ t('project.environment.lastProbeStatus') }}</dt>
        <dd>
          <AppBadge
            v-if="activeAccess.last_probe_status"
            variant="status"
            :tone="activeAccess.last_probe_status === 'succeeded' ? 'success' : 'error'"
          >
            {{ t(`project.environment.probeStates.${activeAccess.last_probe_status}`) }}
          </AppBadge>
          <span v-else class="text-muted-foreground">
            {{ t('common.notSet') }}
          </span>
        </dd>
      </div>
      <div>
        <dt>{{ t('project.environment.lastProbeAt') }}</dt>
        <dd class="text-muted-foreground">
          {{
            activeAccess.last_probe_at ? formatTime(activeAccess.last_probe_at) : t('common.notSet')
          }}
        </dd>
      </div>
      <div v-if="activeAccess.target_type === 'ssh' && activeAccess.ssh">
        <dt>{{ t('project.environment.hostIdentityPolicy') }}</dt>
        <dd>
          {{
            t(`project.environment.hostIdentityPolicies.${activeAccess.ssh.host_identity_policy}`)
          }}
        </dd>
      </div>
      <div v-if="activeAccess.target_type === 'ssh' && activeAccess.ssh" class="sm:col-span-2">
        <dt>{{ t('project.environment.hostKeyFingerprint') }}</dt>
        <dd class="break-all">
          {{ activeAccess.ssh.host_key_fingerprint || t('common.notSet') }}
        </dd>
      </div>
      <div class="sm:col-span-2">
        <dt>{{ t('project.environment.lastProbeDiagnostic') }}</dt>
        <dd class="break-words text-muted-foreground">
          {{ activeAccess.last_probe_diagnostic || t('common.notSet') }}
        </dd>
      </div>
    </dl>
  </DetailInfoCard>
</template>

<script setup lang="ts">
  import { KeyRound, RefreshCw, SquareTerminal } from '@lucide/vue';
  import { useI18n } from 'vue-i18n';
  import AppBadge from '@/components/ui/AppBadge.vue';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppTooltip from '@/components/ui/AppTooltip.vue';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import type { EnvironmentAccessResp } from '@/gen/proto/orbit/v1/environment/environment';
  import { formatTime } from '@/utils/time';

  defineProps<{
    activeAccess?: EnvironmentAccessResp;
    operating: boolean;
    canProbeActiveAccess: boolean;
    probingAccessId: string;
  }>();

  const emit = defineEmits<{
    'ssh-command': [access: EnvironmentAccessResp];
    probe: [access: EnvironmentAccessResp];
    'open-terminal': [];
  }>();

  const { t } = useI18n();
</script>
