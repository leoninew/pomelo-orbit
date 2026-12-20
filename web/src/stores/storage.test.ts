// @vitest-environment happy-dom
import { createPinia, setActivePinia } from 'pinia';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { getRawItem, removeRawItem, setRawItem, useStorageStore } from './storage';

describe('useStorageStore', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
    localStorage.clear();
  });

  afterEach(() => {
    vi.restoreAllMocks();
    localStorage.clear();
  });

  it('stores and retrieves JSON values under exact keys and removes key on undefined', () => {
    const store = useStorageStore();

    store.setItem('active_project', { id: 'p-1', name: 'Demo' });
    expect(localStorage.getItem('active_project')).toBe('{"id":"p-1","name":"Demo"}');
    expect(store.getItem<{ id: string; name: string }>('active_project')).toEqual({
      id: 'p-1',
      name: 'Demo',
    });

    store.setItem('active_project', undefined);
    expect(localStorage.getItem('active_project')).toBeNull();
    expect(store.getItem('active_project')).toBeNull();
  });

  it('returns null for malformed JSON and handles storage exceptions safely', () => {
    const store = useStorageStore();
    localStorage.setItem('broken', '{invalid-json');
    expect(store.getItem('broken')).toBeNull();

    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new Error('SecurityError');
    });
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new Error('QuotaExceededError');
    });
    vi.spyOn(Storage.prototype, 'removeItem').mockImplementation(() => {
      throw new Error('SecurityError');
    });

    expect(store.getItem('broken')).toBeNull();
    expect(() => store.setItem('k', 'v')).not.toThrow();
    expect(() => store.removeItem('k')).not.toThrow();
  });

  it('stores raw string values without JSON encoding and degrades safely on SecurityError', () => {
    setRawItem('pomelo_orbit_token', 'raw-token-value');
    expect(localStorage.getItem('pomelo_orbit_token')).toBe('raw-token-value');
    expect(getRawItem('pomelo_orbit_token')).toBe('raw-token-value');

    removeRawItem('pomelo_orbit_token');
    expect(localStorage.getItem('pomelo_orbit_token')).toBeNull();

    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new DOMException('blocked', 'SecurityError');
    });
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new DOMException('blocked', 'SecurityError');
    });
    vi.spyOn(Storage.prototype, 'removeItem').mockImplementation(() => {
      throw new DOMException('blocked', 'SecurityError');
    });

    expect(getRawItem('pomelo_orbit_token')).toBeNull();
    expect(() => setRawItem('pomelo_orbit_token', 'abc')).not.toThrow();
    expect(() => removeRawItem('pomelo_orbit_token')).not.toThrow();
  });
});
