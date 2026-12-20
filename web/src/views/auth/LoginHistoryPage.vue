<template>
  <div class="space-y-6">
    <AppToolbar class="flex items-center" :aria-label="t('loginHistory.toolbarAriaLabel')">
      <SearchControl
        v-model="searchText"
        :placeholder="t('loginHistory.searchPlaceholder')"
        :loading="loading"
        @search="handleSearch"
      />
    </AppToolbar>

    <div class="app-list-surface">
      <AppLoadingState v-if="loading" />
      <div v-else-if="loadError" class="flex flex-col items-center gap-3 py-16 text-center">
        <p class="text-sm text-destructive" role="alert">{{ loadError }}</p>
        <button type="button" class="app-button" :disabled="loading" @click="fetchHistory">
          {{ t('common.retry') }}
        </button>
      </div>
      <AppEmptyState v-else-if="history.length === 0" />
      <div v-else class="overflow-x-auto">
        <table class="app-data-table min-w-[920px]">
          <thead>
            <tr>
              <th>{{ t('loginHistory.loginTime') }}</th>
              <th>{{ t('loginHistory.username') }}</th>
              <th>{{ t('loginHistory.ipAddress') }}</th>
              <th>{{ t('loginHistory.userAgent') }}</th>
              <th>{{ t('common.status') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="record in history" :key="record.id">
              <td class="text-foreground"><AppTableTime :time="record.login_at" /></td>
              <td class="text-foreground">{{ record.username }}</td>
              <td class="text-foreground">{{ record.ip_address || '-' }}</td>
              <td class="text-foreground">
                <AppTruncatedText :text="record.user_agent || '-'" class="max-w-md" />
              </td>
              <td>
                <AppBadge variant="status" :tone="record.success ? 'success' : 'error'">
                  {{
                    record.success
                      ? t('loginHistory.statusSuccess')
                      : t('loginHistory.statusFailed')
                  }}
                </AppBadge>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <ListPagination
        v-if="!loading && !loadError && history.length > 0"
        :current="pagination.current"
        :page-size="pagination.pageSize"
        :total="pagination.total"
        :total-pages="totalPages"
        @change-page="goPage"
        @change-page-size="handlePageSizeChange"
      />
    </div>
  </div>
</template>

<script setup lang="ts">
  import AppToolbar from '@/components/ui/AppToolbar.vue';
  import { computed, onMounted, onUnmounted, reactive, ref } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { authApi } from '@/api/auth/auth';
  import AppBadge from '@/components/ui/AppBadge.vue';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import AppTableTime from '@/components/ui/AppTableTime.vue';
  import AppTruncatedText from '@/components/ui/AppTruncatedText.vue';
  import ListPagination from '@/components/ui/ListPagination.vue';
  import SearchControl from '@/components/ui/SearchControl.vue';
  import type { LoginHistoryResp } from '@/gen/proto/orbit/v1/auth/auth';
  import { isAbortError } from '@/utils/api-error';

  const { t } = useI18n();
  const history = ref<LoginHistoryResp[]>([]);
  const searchText = ref('');
  const appliedSearch = ref('');
  const loading = ref(false);
  const loadError = ref('');
  const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
  const totalPages = computed(() => Math.max(1, Math.ceil(pagination.total / pagination.pageSize)));

  let active = true;
  let listSeq = 0;
  let listAbort: AbortController | undefined;

  onUnmounted(() => {
    active = false;
    listSeq += 1;
    listAbort?.abort();
    listAbort = undefined;
  });

  async function fetchHistory() {
    const seq = ++listSeq;
    listAbort?.abort();
    const controller = new AbortController();
    listAbort = controller;
    loading.value = true;
    loadError.value = '';
    try {
      const res = await authApi.listLoginHistory(
        {
          page: pagination.current,
          per_page: pagination.pageSize,
          search: appliedSearch.value || undefined,
        },
        controller.signal
      );
      if (!active || seq !== listSeq) {
        return;
      }
      history.value = res.items;
      pagination.total = res.total;
    } catch (error) {
      if (!active || seq !== listSeq || isAbortError(error)) {
        return;
      }
      loadError.value = error instanceof Error ? error.message : t('loginHistory.loadFailed');
    } finally {
      if (listAbort === controller) {
        listAbort = undefined;
      }
      if (active && seq === listSeq) {
        loading.value = false;
      }
    }
  }

  function handleSearch() {
    appliedSearch.value = searchText.value.trim();
    pagination.current = 1;
    void fetchHistory();
  }

  function goPage(p: number) {
    if (p < 1 || p > totalPages.value || p === pagination.current) {
      return;
    }
    pagination.current = p;
    void fetchHistory();
  }

  function handlePageSizeChange(pageSize: number) {
    if (pageSize === pagination.pageSize) {
      return;
    }
    pagination.pageSize = pageSize;
    pagination.current = 1;
    void fetchHistory();
  }

  onMounted(() => {
    void fetchHistory();
  });
</script>
