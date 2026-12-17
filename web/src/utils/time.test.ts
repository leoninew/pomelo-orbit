import { afterEach, describe, expect, it, vi } from 'vitest';
import { getLocale, setLocale } from '@/i18n';
import { delayAsync, formatDuration, formatRelativeTime, formatTime } from './time';

const initialLocale = getLocale();

afterEach(() => {
  vi.useRealTimers();
  setLocale(initialLocale);
});

describe('delayAsync', () => {
  it('resolves after the configured delay', async () => {
    vi.useFakeTimers();
    const resolved = vi.fn();
    const delayed = delayAsync(1000);
    void delayed.then(resolved);

    await vi.advanceTimersByTimeAsync(999);
    expect(resolved).not.toHaveBeenCalled();

    await vi.advanceTimersByTimeAsync(1);
    await expect(delayed).resolves.toBeUndefined();
    expect(resolved).toHaveBeenCalledOnce();
  });

  it('resolves immediately when the signal is aborted', async () => {
    const controller = new AbortController();
    controller.abort();

    await expect(delayAsync(1000, controller.signal)).resolves.toBeUndefined();
  });

  it('resolves without waiting after abort', async () => {
    vi.useFakeTimers();
    const controller = new AbortController();
    const delayed = delayAsync(1000, controller.signal);

    controller.abort();
    await expect(delayed).resolves.toBeUndefined();
    await vi.advanceTimersByTimeAsync(1000);
  });
});

describe('time formatting', () => {
  it('returns safe fallbacks for invalid dates', () => {
    expect(formatTime('not-a-date')).toBe('-');
    expect(formatTime(null)).toBe('-');
    expect(formatRelativeTime('not-a-date')).toBe('-');
    expect(formatDuration('not-a-date', '2026-12-17T00:05:00Z')).toBe('');
    expect(formatDuration('2026-12-17T00:05:00Z', '2026-12-17T00:00:00Z')).toBe('');
  });

  it('localizes duration units and syncs dayjs locale on locale changes', () => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date('2026-12-17T00:10:00Z'));

    setLocale('zh-CN');
    expect(formatDuration('2026-12-17T00:00:00Z', '2026-12-17T00:02:30Z')).toBe('2分30秒');
    expect(formatRelativeTime('2026-12-17T00:05:00Z')).toContain('前');

    setLocale('en-US');
    expect(formatDuration('2026-12-17T00:00:00Z', '2026-12-17T00:02:30Z')).toBe('2m 30s');
    expect(formatDuration('2026-12-17T00:00:00Z', '2026-12-18T02:00:00Z')).toBe('1d 2h');
    expect(formatRelativeTime('2026-12-17T00:05:00Z')).toContain('ago');
  });
});
