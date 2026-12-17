<template>
  <nav
    v-if="totalPages > 0"
    :aria-label="t('common.pagination')"
    class="app-pagination overflow-x-auto border-t border-border py-4"
    :class="standalone ? '' : 'px-4'"
  >
    <div class="flex min-w-max items-center justify-end gap-3">
      <SelectControl
        :model-value="pageSize"
        :options="pageSizeSelectOptions"
        :reset-value="pageSizeOptions[0]"
        :aria-label="t('common.pageSize')"
        width-class="w-40"
        @update:model-value="handlePageSizeChange"
      />
      <div class="flex items-center gap-1">
        <button
          type="button"
          class="app-pagination-button"
          :disabled="current <= 1"
          :aria-label="t('common.previousPage')"
          :title="t('common.previousPage')"
          @click="goPage(current - 1)"
        >
          <ChevronLeft class="size-4" aria-hidden="true" />
        </button>
        <template
          v-for="(page, index) in visiblePages"
          :key="page === -1 ? `ellipsis-${index}` : page"
        >
          <span
            v-if="page === -1"
            aria-hidden="true"
            class="app-pagination-button pointer-events-none select-none"
          >
            ...
          </span>
          <button
            v-else
            type="button"
            class="app-pagination-button"
            :aria-current="page === current ? 'page' : undefined"
            @click="goPage(page)"
          >
            {{ page }}
          </button>
        </template>
        <button
          type="button"
          class="app-pagination-button"
          :disabled="current >= totalPages"
          :aria-label="t('common.nextPage')"
          :title="t('common.nextPage')"
          @click="goPage(current + 1)"
        >
          <ChevronRight class="size-4" aria-hidden="true" />
        </button>
      </div>
    </div>
  </nav>
</template>

<script setup lang="ts">
  import { ChevronLeft, ChevronRight } from '@lucide/vue';
  import { computed } from 'vue';
  import { useI18n } from 'vue-i18n';
  import SelectControl, { type SelectOptionValue } from '@/components/ui/SelectControl.vue';

  const { t } = useI18n();

  const props = withDefaults(
    defineProps<{
      current: number;
      pageSize: number;
      total: number;
      totalPages: number;
      pageSizeOptions?: number[];
      standalone?: boolean;
    }>(),
    {
      pageSizeOptions: () => [10, 20, 50],
      standalone: false,
    }
  );

  const emit = defineEmits<{
    'change-page': [page: number];
    'change-page-size': [pageSize: number];
  }>();

  function goPage(page: number) {
    if (page < 1 || page > props.totalPages || page === props.current) {
      return;
    }
    emit('change-page', page);
  }

  function handlePageSizeChange(value: SelectOptionValue) {
    const next = Number(value);
    if (!Number.isFinite(next) || next <= 0 || next === props.pageSize) {
      return;
    }
    emit('change-page-size', next);
  }

  const pageSizeSelectOptions = computed(() =>
    props.pageSizeOptions.map((size) => ({
      value: size,
      label: t('common.perPage', { size }),
    }))
  );

  const visiblePages = computed(() => {
    const pages: number[] = [];
    const { current, totalPages } = props;

    if (totalPages <= 7) {
      for (let i = 1; i <= totalPages; i++) {
        pages.push(i);
      }
    } else {
      pages.push(1);

      if (current <= 3) {
        pages.push(2, 3, 4, -1, totalPages);
      } else if (current >= totalPages - 2) {
        pages.push(-1, totalPages - 3, totalPages - 2, totalPages - 1, totalPages);
      } else {
        pages.push(-1, current - 1, current, current + 1, -1, totalPages);
      }
    }

    return pages;
  });
</script>
