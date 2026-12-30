import { computed, ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { artifactRegistryApi } from '@/api/artifact_registry/artifactRegistry';
import type { ComboboxOption } from '@/components/ui/ComboboxSelect.vue';
import type { VersionComponentResp } from '@/gen/proto/orbit/v1/application/version';
import type { ArtifactResp } from '@/gen/proto/orbit/v1/pipeline_run/artifact';

interface UseComponentRegistryArtifactsOptions {
  projectId: () => string | null;
  registryId: () => string;
  isActive: () => boolean;
}

export function useComponentRegistryArtifacts(options: UseComponentRegistryArtifactsOptions) {
  const { t } = useI18n();

  const registryArtifacts = ref<ArtifactResp[]>([]);
  const artifactsLoading = ref(false);
  const artifactLoadError = ref('');
  const artifactSearchTerm = ref('');
  const artifactPage = ref(1);
  const artifactTotalPages = ref(1);
  const selectedArtifactImageRef = ref('');
  const selectedArtifactOption = ref<ComboboxOption>();

  let artifactSeq = 0;
  let artifactAbort: AbortController | undefined;

  const artifactsHasMore = computed(() => artifactPage.value < artifactTotalPages.value);

  function toArtifactOption(artifact: ArtifactResp): ComboboxOption {
    const label = artifact.image_name
      ? `${artifact.image_name}:${artifact.tag || 'latest'}`
      : artifact.image_ref;
    const commit = artifact.source_commit_sha ? artifact.source_commit_sha.slice(0, 8) : '';
    return {
      value: artifact.id,
      label,
      description: commit || undefined,
    };
  }

  const artifactOptions = computed<ComboboxOption[]>(() => {
    const mapped = registryArtifacts.value.map(toArtifactOption);
    const current = selectedArtifactOption.value;
    if (current && !mapped.some((item) => item.value === current.value)) {
      return [current, ...mapped];
    }
    return mapped;
  });

  function cancelPendingArtifacts() {
    artifactSeq += 1;
    artifactAbort?.abort();
    artifactAbort = undefined;
  }

  function clearSelectedArtifact() {
    selectedArtifactImageRef.value = '';
    selectedArtifactOption.value = undefined;
  }

  function clearRegistryArtifacts() {
    cancelPendingArtifacts();
    registryArtifacts.value = [];
    artifactsLoading.value = false;
    artifactLoadError.value = '';
    artifactSearchTerm.value = '';
    artifactPage.value = 1;
    artifactTotalPages.value = 1;
  }

  function hydrateSelectedArtifact(component: VersionComponentResp) {
    if (!component.artifact_id) {
      return;
    }
    selectedArtifactImageRef.value = component.artifact_image_ref || component.image;
    selectedArtifactOption.value = {
      value: component.artifact_id,
      label: component.artifact_image_ref || component.artifact_name || component.image,
      description: component.artifact_source_commit_sha
        ? component.artifact_source_commit_sha.slice(0, 8)
        : undefined,
    };
  }

  async function loadRegistryArtifacts(registryId: string, page: number, append: boolean) {
    const projectId = options.projectId();
    if (!projectId || !registryId) {
      return;
    }
    const seq = ++artifactSeq;
    artifactAbort?.abort();
    const controller = new AbortController();
    artifactAbort = controller;
    artifactsLoading.value = true;
    artifactLoadError.value = '';
    try {
      const resp = await artifactRegistryApi.listArtifacts(
        projectId,
        registryId,
        {
          page,
          per_page: 20,
          search: artifactSearchTerm.value.trim() || undefined,
        },
        controller.signal
      );
      if (
        !options.isActive() ||
        seq !== artifactSeq ||
        options.projectId() !== projectId ||
        options.registryId() !== registryId
      ) {
        return;
      }
      registryArtifacts.value = append ? [...registryArtifacts.value, ...resp.items] : resp.items;
      artifactPage.value = resp.page;
      artifactTotalPages.value = Math.max(1, resp.pages);
    } catch (error) {
      if (
        !options.isActive() ||
        seq !== artifactSeq ||
        options.projectId() !== projectId ||
        options.registryId() !== registryId
      ) {
        return;
      }
      artifactLoadError.value =
        error instanceof Error
          ? error.message
          : t('application.componentDetail.hints.registryArtifactsLoadFailed');
    } finally {
      if (artifactAbort === controller) {
        artifactAbort = undefined;
      }
      if (options.isActive() && seq === artifactSeq) {
        artifactsLoading.value = false;
      }
    }
  }

  function handleArtifactSearch(term: string) {
    artifactSearchTerm.value = term;
    const registryId = options.registryId();
    if (registryId) {
      void loadRegistryArtifacts(registryId, 1, false);
    }
  }

  function loadMoreArtifacts() {
    const registryId = options.registryId();
    if (!registryId || artifactsLoading.value || artifactPage.value >= artifactTotalPages.value) {
      return;
    }
    void loadRegistryArtifacts(registryId, artifactPage.value + 1, true);
  }

  function selectArtifactById(id: string): string | undefined {
    const found = registryArtifacts.value.find((item) => item.id === id);
    if (!found) {
      return undefined;
    }
    selectedArtifactImageRef.value = found.image_ref;
    selectedArtifactOption.value = toArtifactOption(found);
    return found.image_ref;
  }

  return {
    artifactsLoading,
    artifactLoadError,
    artifactsHasMore,
    artifactOptions,
    selectedArtifactImageRef,
    cancelPendingArtifacts,
    clearSelectedArtifact,
    clearRegistryArtifacts,
    hydrateSelectedArtifact,
    loadRegistryArtifacts,
    handleArtifactSearch,
    loadMoreArtifacts,
    selectArtifactById,
  };
}
