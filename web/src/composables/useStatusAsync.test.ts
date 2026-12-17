import { afterEach, describe, expect, it, vi } from 'vitest';
import { useStatusAsync } from './useStatusAsync';

afterEach(() => {
  vi.restoreAllMocks();
});

describe('useStatusAsync', () => {
  it('ignores stale completion/rejection from earlier calls and does not log to console.error', async () => {
    const consoleErrorSpy = vi.spyOn(console, 'error').mockImplementation(() => {});
    const { status, loading, error, execute } = useStatusAsync();

    let rejectFirst!: (reason: Error) => void;
    const firstCall = execute(
      () =>
        new Promise<string>((_resolve, reject) => {
          rejectFirst = reject;
        })
    );

    const secondCall = execute(async () => 'fresh');
    await expect(secondCall).resolves.toBe('fresh');
    expect(status.value).toBe('loaded');
    expect(loading.value).toBe(false);
    expect(error.value).toBeUndefined();

    rejectFirst(new Error('stale failure'));
    await expect(firstCall).rejects.toThrow('stale failure');

    expect(status.value).toBe('loaded');
    expect(loading.value).toBe(false);
    expect(error.value).toBeUndefined();
    expect(consoleErrorSpy).not.toHaveBeenCalled();

    await expect(execute(() => Promise.reject(new Error('latest failure')))).rejects.toThrow(
      'latest failure'
    );
    expect(status.value).toBe('error');
    expect(error.value).toBe('latest failure');
    expect(consoleErrorSpy).not.toHaveBeenCalled();
  });
});
