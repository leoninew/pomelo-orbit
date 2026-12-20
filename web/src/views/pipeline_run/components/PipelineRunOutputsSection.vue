<template>
  <DetailInfoCard :title="t('pipelineRun.imageArtifacts')">
    <template #actions>
      <SearchControl
        v-model="artifactSearchText"
        :placeholder="t('pipelineRun.searchArtifactsPlaceholder')"
        :loading="outputsStatus === 'loading'"
        class="shrink-0"
        @search="appliedArtifactSearch = artifactSearchText"
      />
    </template>
    <AppLoadingState v-if="outputsStatus === 'loading'" size="compact" />
    <div v-else-if="outputsStatus === 'error'" class="py-8 text-center text-sm">
      <p class="text-destructive">
        {{ outputsError || t('pipelineRun.toast.loadOutputsFailed') }}
      </p>
      <button type="button" class="app-button mt-3" @click="emit('retry-outputs')">
        {{ t('common.retry') }}
      </button>
    </div>
    <AppEmptyState v-else-if="filteredArtifacts.length === 0" size="compact" />
    <div v-else class="overflow-x-auto">
      <table class="app-data-table table-fixed min-w-[1040px]">
        <colgroup>
          <col class="w-[23%]" />
          <col class="w-[16%]" />
          <col class="w-[17%]" />
          <col class="w-[30%]" />
          <col class="w-[14%]" />
        </colgroup>
        <thead>
          <tr>
            <th>ID</th>
            <th>{{ t('pipelineRun.fields.storageLocation') }}</th>
            <th>{{ t('pipelineRun.stage') }} / {{ t('common.name') }}</th>
            <th>{{ t('pipelineRun.fields.imageRef') }}</th>
            <th>{{ t('common.createdAt') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="artifact in filteredArtifacts" :key="artifact.id">
            <td class="break-all">
              <router-link
                :to="projectPath(projectId, `/artifact/${artifact.id}`)"
                class="app-link"
              >
                {{ artifact.id }}
              </router-link>
            </td>
            <td class="overflow-hidden">
              <ArtifactStorageDisplay :project-id="projectId" :artifact="artifact" truncate />
            </td>
            <td class="overflow-hidden text-foreground">
              <AppTruncatedText :text="`${artifact.stage_name} / ${artifact.name}`" />
            </td>
            <td class="overflow-hidden text-foreground">
              <AppTruncatedText :text="artifact.image_ref" />
            </td>
            <td class="text-muted-foreground">
              <AppTableTime :time="artifact.created_at" />
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </DetailInfoCard>

  <DetailInfoCard :title="t('pipelineRun.outputs')">
    <template #actions>
      <SearchControl
        v-model="outputSearchText"
        :placeholder="t('pipelineRun.searchOutputsPlaceholder')"
        :loading="outputsStatus === 'loading'"
        class="shrink-0"
        @search="appliedOutputSearch = outputSearchText"
      />
    </template>
    <AppLoadingState v-if="outputsStatus === 'loading'" size="compact" />
    <div v-else-if="outputsStatus === 'error'" class="py-8 text-center text-sm">
      <p class="text-destructive">
        {{ outputsError || t('pipelineRun.toast.loadOutputsFailed') }}
      </p>
      <button type="button" class="app-button mt-3" @click="emit('retry-outputs')">
        {{ t('common.retry') }}
      </button>
    </div>
    <AppEmptyState v-else-if="filteredOutputs.length === 0" size="compact" />
    <div v-else class="overflow-x-auto">
      <table class="app-data-table min-w-[640px]">
        <thead>
          <tr>
            <th>{{ t('pipelineRun.stage') }}</th>
            <th>{{ t('pipelineRun.fields.collector') }}</th>
            <th>{{ t('common.name') }}</th>
            <th>{{ t('pipelineRun.fields.output') }}</th>
            <th>{{ t('common.createdAt') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="output in filteredOutputs" :key="output.id">
            <td class="text-foreground">{{ output.stage_name }}</td>
            <td>
              <AppBadge variant="pill">
                {{ output.collector }}
              </AppBadge>
            </td>
            <td class="text-foreground">{{ output.name }}</td>
            <td>
              <AppTruncatedText
                v-if="artifactOutput(output)"
                :text="artifactOutput(output)"
                class="app-code-content max-w-xs"
              />
              <span v-else class="text-muted-foreground">-</span>
            </td>
            <td class="text-muted-foreground">
              <AppTableTime :time="output.created_at" />
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </DetailInfoCard>
</template>

<script setup lang="ts">
  import { computed, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import ArtifactStorageDisplay from '@/components/artifact/ArtifactStorageDisplay.vue';
  import AppBadge from '@/components/ui/AppBadge.vue';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import AppTableTime from '@/components/ui/AppTableTime.vue';
  import AppTruncatedText from '@/components/ui/AppTruncatedText.vue';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import SearchControl from '@/components/ui/SearchControl.vue';
  import type {
    ArtifactResp,
    PipelineRunOutputResp,
  } from '@/gen/proto/orbit/v1/pipeline_run/artifact';
  import { artifactOutput, filterRunArtifacts, filterRunOutputs } from '../artifactOutput';
  import { projectPath } from '@/router/projectScope';

  const props = defineProps<{
    projectId: string;
    contextKey: string;
    artifacts: ArtifactResp[];
    outputs: PipelineRunOutputResp[];
    outputsStatus: 'idle' | 'loading' | 'success' | 'error';
    outputsError: string;
  }>();

  const emit = defineEmits<{
    'retry-outputs': [];
  }>();

  const { t } = useI18n();
  const artifactSearchText = ref('');
  const appliedArtifactSearch = ref('');
  const outputSearchText = ref('');
  const appliedOutputSearch = ref('');

  watch(
    () => props.contextKey,
    () => {
      artifactSearchText.value = '';
      appliedArtifactSearch.value = '';
      outputSearchText.value = '';
      appliedOutputSearch.value = '';
    }
  );

  const filteredArtifacts = computed(() =>
    filterRunArtifacts(props.artifacts, appliedArtifactSearch.value, t('pipelineRun.localImage'))
  );
  const filteredOutputs = computed(() =>
    filterRunOutputs(props.outputs, appliedOutputSearch.value)
  );
</script>
