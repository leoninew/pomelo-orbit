<template>
  <section class="space-y-5" aria-labelledby="initialization-probe-checklist-heading">
    <div class="space-y-3">
      <h2 id="initialization-probe-checklist-heading" class="app-detail-section-title">
        {{ t('project.initialization.probeChecklistTitle') }}
      </h2>
      <div class="overflow-hidden rounded-lg border border-border">
        <ul class="divide-y divide-border">
          <li
            v-for="item in probeChecks"
            :key="item.key"
            class="flex items-center gap-3 px-4 py-3 sm:px-5"
          >
            <div
              class="flex size-7 shrink-0 items-center justify-center rounded-full"
              :class="probeCheckIconClass"
            >
              <LoaderCircle
                v-if="probeCheckState === 'checking'"
                class="size-4 animate-spin"
                aria-hidden="true"
              />
              <CheckCircle2
                v-else-if="probeCheckState === 'success'"
                class="size-4"
                aria-hidden="true"
              />
              <XCircle v-else-if="probeCheckState === 'error'" class="size-4" aria-hidden="true" />
              <CircleDashed v-else class="size-4" aria-hidden="true" />
            </div>
            <span class="min-w-0 flex-1 text-sm text-foreground">
              {{ item.label }}
            </span>
            <span
              class="text-sm"
              :class="probeCheckState === 'error' ? 'text-destructive' : 'text-muted-foreground'"
            >
              {{ probeCheckStateLabel }}
            </span>
          </li>
        </ul>
      </div>
    </div>

    <hr class="border-border" />

    <p v-if="probeStatus === 'failed' && probeDiagnostic" class="app-field-error" role="alert">
      {{ probeDiagnostic }}
    </p>
    <p v-else-if="probeStatus === 'succeeded'" class="text-sm text-muted-foreground">
      {{ t('project.initialization.probeLastRun') }}:
      <span class="text-foreground">{{ formatTime(probeLastRun) }}</span>
    </p>
    <p v-if="environmentSubmitError" class="app-field-error" role="alert">
      {{ environmentSubmitError }}
    </p>

    <div class="flex flex-wrap justify-end gap-2">
      <button
        type="button"
        class="app-button"
        :disabled="operating"
        :aria-busy="isProbing"
        @click="emit('probe')"
      >
        <LoaderCircle v-if="isProbing" class="size-4 animate-spin" aria-hidden="true" />
        {{ isProbing ? t('project.initialization.probing') : t('project.initialization.probe') }}
      </button>
      <button
        v-if="ciReturnTo && canContinueToGateway"
        type="button"
        class="app-button"
        :disabled="operating"
        @click="emit('continue-ci')"
      >
        {{ t('project.initialization.continueCI') }}
      </button>
      <button
        type="button"
        class="app-button-primary"
        :disabled="operating || !canContinueToGateway"
        @click="emit('next')"
      >
        {{ t('project.initialization.next') }}
        <ArrowRight class="size-4" aria-hidden="true" />
      </button>
    </div>
  </section>
</template>

<script setup lang="ts">
  import { ArrowRight, CheckCircle2, CircleDashed, LoaderCircle, XCircle } from '@lucide/vue';
  import { computed } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { formatTime } from '@/utils/time';

  type ProbeCheckState = 'pending' | 'checking' | 'success' | 'error';

  const props = defineProps<{
    targetType: string;
    platform: string;
    probeStatus: string;
    probeDiagnostic: string;
    probeLastRun?: string;
    environmentSubmitError: string;
    operating: boolean;
    isProbing: boolean;
    ciReturnTo: string;
    canContinueToGateway: boolean;
  }>();

  const emit = defineEmits<{
    probe: [];
    'continue-ci': [];
    next: [];
  }>();

  const { t } = useI18n();

  const probeChecks = computed(() => {
    const items = [
      {
        key: props.targetType === 'local' ? 'workspace' : 'target',
        label: t(
          props.targetType === 'local'
            ? 'project.initialization.probeChecks.workspace'
            : 'project.initialization.probeChecks.target'
        ),
      },
      { key: 'docker', label: t('project.initialization.probeChecks.docker') },
      { key: 'compose', label: t('project.initialization.probeChecks.compose') },
    ];
    if (props.targetType === 'ssh' && props.platform === 'windows') {
      items.splice(1, 0, {
        key: 'wsl',
        label: t('project.initialization.probeChecks.wsl'),
      });
    }
    return items;
  });

  const probeCheckState = computed<ProbeCheckState>(() => {
    if (props.isProbing) {
      return 'checking';
    }
    if (props.probeStatus === 'succeeded') {
      return 'success';
    }
    if (props.probeStatus === 'failed') {
      return 'error';
    }
    return 'pending';
  });

  const probeCheckIconClass = computed(() => {
    if (probeCheckState.value === 'success') {
      return 'bg-[var(--orbit-signal-success-soft)] text-[var(--orbit-signal-success-ink)]';
    }
    if (probeCheckState.value === 'error') {
      return 'bg-destructive/10 text-destructive';
    }
    if (probeCheckState.value === 'checking') {
      return 'bg-[var(--workspace-brand-soft)] text-[var(--workspace-brand-ink)]';
    }
    return 'bg-muted text-muted-foreground';
  });

  const probeCheckStateLabel = computed(() =>
    t(`project.initialization.probeCheckStates.${probeCheckState.value}`)
  );
</script>
