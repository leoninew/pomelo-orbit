import { beforeEach, describe, expect, it } from 'vitest';
import { useToast } from './useToast';

describe('useToast', () => {
  beforeEach(() => {
    useToast().clear();
  });

  it('assigns monotonic integer ids, caps the queue at 5, and supports remove and clear', () => {
    const toast = useToast();

    for (let i = 1; i <= 7; i += 1) {
      toast.info(`msg-${i}`);
    }

    expect(toast.toasts.value.map((item) => item.text)).toEqual([
      'msg-3',
      'msg-4',
      'msg-5',
      'msg-6',
      'msg-7',
    ]);

    const ids = toast.toasts.value.map((item) => item.id);
    expect(ids.every((id) => Number.isInteger(id))).toBe(true);
    for (let i = 1; i < ids.length; i += 1) {
      expect(ids[i]).toBeGreaterThan(ids[i - 1] ?? 0);
    }

    toast.remove(ids[0] ?? 0);
    expect(toast.toasts.value.map((item) => item.text)).toEqual([
      'msg-4',
      'msg-5',
      'msg-6',
      'msg-7',
    ]);

    toast.clear();
    expect(toast.toasts.value).toEqual([]);
  });
});
