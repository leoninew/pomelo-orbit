import { ref } from 'vue';

export type ToastType = 'success' | 'error' | 'warning' | 'info';

export interface Toast {
  id: number;
  type: ToastType;
  text: string;
  duration: number;
}

const MAX_TOASTS = 5;

// Global singleton state shared across all composable instances
const toasts = ref<Toast[]>([]);
let nextId = 1;

export function useToast() {
  function show(type: ToastType, text: string, duration = 3000) {
    const id = nextId++;
    const nextToast: Toast = { id, type, text, duration };
    toasts.value = [...toasts.value.slice(-(MAX_TOASTS - 1)), nextToast];
  }

  function remove(id: number) {
    toasts.value = toasts.value.filter((toast) => toast.id !== id);
  }

  function clear() {
    toasts.value = [];
  }

  return {
    toasts,
    remove,
    clear,
    success: (text: string, duration?: number) => show('success', text, duration),
    error: (text: string, duration?: number) => show('error', text, duration),
    warning: (text: string, duration?: number) => show('warning', text, duration),
    info: (text: string, duration?: number) => show('info', text, duration),
  };
}
