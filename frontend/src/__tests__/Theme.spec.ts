import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { nextTick } from 'vue'
import ThemeToggle from '@/components/ThemeToggle.vue'
import { THEME_STORAGE_KEY, useThemeStore } from '@/stores/themeStore'

function createMemoryStorage(): Storage {
  const map = new Map<string, string>()
  return {
    get length() {
      return map.size
    },
    clear: () => map.clear(),
    getItem: (key: string) => map.get(key) ?? null,
    key: (index: number) => Array.from(map.keys())[index] ?? null,
    removeItem: (key: string) => {
      map.delete(key)
    },
    setItem: (key: string, value: string) => {
      map.set(key, String(value))
    },
  }
}

function mockMatchMedia(initialDark: boolean) {
  let matches = initialDark
  const listeners = new Set<(e: MediaQueryListEvent) => void>()

  const mql = {
    get matches() {
      return matches
    },
    media: '(prefers-color-scheme: dark)',
    onchange: null,
    addEventListener: vi.fn((_event: string, cb: (e: MediaQueryListEvent) => void) => {
      listeners.add(cb)
    }),
    removeEventListener: vi.fn((_event: string, cb: (e: MediaQueryListEvent) => void) => {
      listeners.delete(cb)
    }),
    addListener: vi.fn(),
    removeListener: vi.fn(),
    dispatchEvent: vi.fn(),
  }

  Object.defineProperty(window, 'matchMedia', {
    writable: true,
    configurable: true,
    value: vi.fn().mockReturnValue(mql),
  })

  return {
    emitSystemChange(nextDark: boolean) {
      matches = nextDark
      for (const cb of listeners) {
        cb({ matches: nextDark } as MediaQueryListEvent)
      }
    },
  }
}

describe('Theme System (Light / Dark / System + Persistence)', () => {
  beforeEach(() => {
    Object.defineProperty(window, 'localStorage', {
      writable: true,
      configurable: true,
      value: createMemoryStorage(),
    })
    document.documentElement.removeAttribute('data-theme')
    document.documentElement.style.colorScheme = ''
  })

  it('defaults to system preference and tracks OS prefers-color-scheme changes', async () => {
    const media = mockMatchMedia(true)
    setActivePinia(createPinia())

    const store = useThemeStore()
    expect(store.preference).toBe('system')
    expect(store.resolvedTheme).toBe('dark')
    expect(document.documentElement.getAttribute('data-theme')).toBe('dark')

    media.emitSystemChange(false)
    await nextTick()

    expect(store.resolvedTheme).toBe('light')
    expect(document.documentElement.getAttribute('data-theme')).toBe('light')
  })

  it('persists selected theme across reload instead of resetting to default', async () => {
    mockMatchMedia(false) // OS is light
    const firstPinia = createPinia()
    setActivePinia(firstPinia)

    const wrapper = mount(ThemeToggle, {
      global: { plugins: [firstPinia] },
    })

    const buttons = wrapper.findAll('button')
    const darkBtn = buttons.find((b) => b.text().includes('Dark'))
    expect(darkBtn).toBeDefined()
    await darkBtn!.trigger('click')

    expect(window.localStorage.getItem(THEME_STORAGE_KEY)).toBe('dark')
    expect(document.documentElement.getAttribute('data-theme')).toBe('dark')
    expect(darkBtn!.attributes('aria-pressed')).toBe('true')

    // Simulate reload: fresh Pinia instance + fresh store while OS prefers light
    document.documentElement.setAttribute('data-theme', 'light')
    setActivePinia(createPinia())
    const reloadedStore = useThemeStore()

    expect(reloadedStore.preference).toBe('dark')
    expect(reloadedStore.resolvedTheme).toBe('dark')
    expect(document.documentElement.getAttribute('data-theme')).toBe('dark')
  })
})
