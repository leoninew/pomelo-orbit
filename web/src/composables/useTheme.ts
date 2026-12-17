import { computed, effectScope, ref, watch } from 'vue';

export type Theme = 'system' | 'light' | 'dark';
type EffectiveTheme = 'light' | 'dark';

const THEME_STORAGE_KEY = 'pomelo-orbit-theme';

const theme = ref<Theme>('system');
const systemTheme = ref<EffectiveTheme>('light');
const effectiveTheme = computed<EffectiveTheme>(() =>
  theme.value === 'system' ? systemTheme.value : theme.value
);
let initialized = false;
const themeScope = effectScope(true);

function isTheme(value: string | null): value is Theme {
  return value === 'system' || value === 'light' || value === 'dark';
}

function getSavedTheme(): Theme | null {
  if (typeof localStorage === 'undefined') {
    return null;
  }
  try {
    const savedTheme = localStorage.getItem(THEME_STORAGE_KEY);
    return isTheme(savedTheme) ? savedTheme : null;
  } catch {
    return null;
  }
}

function saveTheme(nextTheme: Theme) {
  if (typeof localStorage === 'undefined') {
    return;
  }
  try {
    localStorage.setItem(THEME_STORAGE_KEY, nextTheme);
  } catch {
    // Ignore storage errors in restricted browsing contexts.
  }
}

function getColorSchemeMediaQuery(): MediaQueryList | null {
  if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') {
    return null;
  }
  return window.matchMedia('(prefers-color-scheme: dark)');
}

function getSystemTheme(): EffectiveTheme {
  return getColorSchemeMediaQuery()?.matches ? 'dark' : 'light';
}

function applyTheme(nextEffectiveTheme: EffectiveTheme) {
  if (typeof document === 'undefined') {
    return;
  }
  const root = document.documentElement;
  root.classList.toggle('dark', nextEffectiveTheme === 'dark');
  root.dataset.theme = nextEffectiveTheme;
}

function initializeTheme() {
  if (initialized) {
    return;
  }
  initialized = true;

  const savedTheme = getSavedTheme();
  if (savedTheme) {
    theme.value = savedTheme;
  }
  systemTheme.value = getSystemTheme();
  applyTheme(effectiveTheme.value);

  const mediaQuery = getColorSchemeMediaQuery();
  if (mediaQuery && typeof mediaQuery.addEventListener === 'function') {
    mediaQuery.addEventListener('change', (event) => {
      systemTheme.value = event.matches ? 'dark' : 'light';
    });
  }

  themeScope.run(() => {
    watch([theme, effectiveTheme], ([nextTheme, nextEffectiveTheme]) => {
      saveTheme(nextTheme);
      applyTheme(nextEffectiveTheme);
    });
  });
}

export function useTheme() {
  initializeTheme();

  function setTheme(newTheme: Theme) {
    theme.value = newTheme;
  }

  function cycleTheme() {
    const themes: Theme[] = ['system', 'light', 'dark'];
    const currentIndex = themes.indexOf(theme.value);
    const nextIndex = (currentIndex + 1) % themes.length;
    setTheme(themes[nextIndex]);
  }

  return {
    theme,
    effectiveTheme,
    setTheme,
    cycleTheme,
  };
}
