import { defineStore } from 'pinia';

function getStorage(): Storage | null {
  try {
    return typeof localStorage === 'undefined' ? null : localStorage;
  } catch {
    return null;
  }
}

export const useStorageStore = defineStore('storage', () => {
  function getItem<T>(key: string): T | null {
    const storage = getStorage();
    if (!storage) {
      return null;
    }
    try {
      const value = storage.getItem(key);
      if (value === null || value === '') {
        return null;
      }
      return JSON.parse(value) as T;
    } catch {
      return null;
    }
  }

  function removeItem(key: string): void {
    const storage = getStorage();
    if (!storage) {
      return;
    }
    try {
      storage.removeItem(key);
    } catch {
      // Ignore storage errors in restricted browsing contexts.
    }
  }

  function setItem<T>(key: string, value: T): void {
    if (value === undefined) {
      removeItem(key);
      return;
    }
    const storage = getStorage();
    if (!storage) {
      return;
    }
    try {
      const serialized = JSON.stringify(value);
      if (serialized === undefined) {
        removeItem(key);
        return;
      }
      storage.setItem(key, serialized);
    } catch {
      // Ignore storage quota or security errors.
    }
  }

  return { getItem, setItem, removeItem };
});
