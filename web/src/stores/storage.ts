import { defineStore } from 'pinia';

export function getStorage(): Storage | null {
  try {
    return typeof localStorage === 'undefined' ? null : localStorage;
  } catch {
    return null;
  }
}

export function getRawItem(key: string): string | null {
  const storage = getStorage();
  if (!storage) {
    return null;
  }
  try {
    return storage.getItem(key);
  } catch {
    return null;
  }
}

export function setRawItem(key: string, value: string): void {
  const storage = getStorage();
  if (!storage) {
    return;
  }
  try {
    storage.setItem(key, value);
  } catch {
    // Ignore storage quota or security errors.
  }
}

export function removeRawItem(key: string): void {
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
