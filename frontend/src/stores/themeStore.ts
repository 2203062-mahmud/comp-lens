import { computed, ref, watch } from 'vue'
import { defineStore } from 'pinia'

export type ThemePreference = 'system' | 'light' | 'dark'
export type ResolvedTheme = 'light' | 'dark'

export const THEME_STORAGE_KEY = 'complens_theme_preference'

function getStorage(): Storage | null {
  try {
    if (typeof window !== 'undefined' && window.localStorage && typeof window.localStorage.getItem === 'function') {
      return window.localStorage
    }
  } catch {
    // Ignore storage access errors in restricted environments
  }
  return null
}

function readStoredPreference(): ThemePreference {
  try {
    const raw = getStorage()?.getItem(THEME_STORAGE_KEY)
    if (raw === 'light' || raw === 'dark' || raw === 'system') {
      return raw
    }
  } catch {
    // Ignore storage access errors
  }
  return 'system'
}

function writeStoredPreference(pref: ThemePreference): void {
  try {
    getStorage()?.setItem(THEME_STORAGE_KEY, pref)
  } catch {
    // Ignore storage quota / SSR test env warnings
  }
}

function querySystemDark(): boolean {
  if (typeof window !== 'undefined' && typeof window.matchMedia === 'function') {
    return window.matchMedia('(prefers-color-scheme: dark)').matches
  }
  return false
}

function applyThemeToDOM(theme: ResolvedTheme): void {
  if (typeof document !== 'undefined' && document.documentElement) {
    document.documentElement.setAttribute('data-theme', theme)
    document.documentElement.style.colorScheme = theme
  }
}

export const useThemeStore = defineStore('theme', () => {
  const preference = ref<ThemePreference>(readStoredPreference())
  const systemPrefersDark = ref<boolean>(querySystemDark())

  const resolvedTheme = computed<ResolvedTheme>(() => {
    if (preference.value === 'system') {
      return systemPrefersDark.value ? 'dark' : 'light'
    }
    return preference.value
  })

  function setPreference(next: ThemePreference): void {
    preference.value = next
    writeStoredPreference(next)
    applyThemeToDOM(resolvedTheme.value)
  }

  // Listen for OS theme changes so 'system' mode stays reactive without reload
  if (typeof window !== 'undefined' && typeof window.matchMedia === 'function') {
    const mql = window.matchMedia('(prefers-color-scheme: dark)')
    const onChange = (e: MediaQueryListEvent) => {
      systemPrefersDark.value = e.matches
    }
    if (typeof mql.addEventListener === 'function') {
      mql.addEventListener('change', onChange)
    } else if (typeof mql.addListener === 'function') {
      mql.addListener(onChange)
    }
  }

  watch(
    resolvedTheme,
    (theme) => {
      applyThemeToDOM(theme)
    },
    { immediate: true },
  )

  return {
    preference,
    systemPrefersDark,
    resolvedTheme,
    setPreference,
  }
})
