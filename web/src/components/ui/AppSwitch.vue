<template>
  <SwitchRoot
    :model-value="modelValue"
    :disabled="disabled"
    class="app-switch-root"
    v-bind="$attrs"
    @update:model-value="emit('update:modelValue', Boolean($event))"
  >
    <SwitchThumb class="app-switch-thumb" />
  </SwitchRoot>
</template>

<script setup lang="ts">
  import { SwitchRoot, SwitchThumb } from 'reka-ui';

  defineOptions({
    inheritAttrs: false,
  });

  withDefaults(
    defineProps<{
      modelValue: boolean;
      disabled?: boolean;
    }>(),
    {
      disabled: false,
    }
  );

  const emit = defineEmits<{
    'update:modelValue': [value: boolean];
  }>();
</script>
