import { computed, ref } from 'vue'
import { defineStore } from 'pinia'
import { api, clearStoredTokens, getStoredAccessToken, setStoredTokens } from '@/api/client'
import type { User } from '@/api/types'

export const useAuthStore = defineStore('auth', () => {
  const user = ref<User | null>(null)
  const accessToken = ref<string | null>(getStoredAccessToken())
  const loading = ref(false)
  const initialized = ref(false)
  const error = ref<string | null>(null)

  const isAuthenticated = computed(() => Boolean(accessToken.value && user.value))

  async function hydrateSession(): Promise<void> {
    if (initialized.value) return
    const tok = getStoredAccessToken()
    if (!tok) {
      initialized.value = true
      return
    }
    accessToken.value = tok
    try {
      const res = await api.me()
      user.value = res.user
    } catch {
      logout()
    } finally {
      initialized.value = true
    }
  }

  async function register(fullName: string, email: string, password: string): Promise<void> {
    loading.value = true
    error.value = null
    try {
      const res = await api.register(fullName, email, password)
      user.value = res.user
      accessToken.value = res.access_token
      setStoredTokens(res.access_token, res.refresh_token)
      initialized.value = true
    } catch (err) {
      error.value = err instanceof Error ? err.message : 'Registration failed'
      throw err
    } finally {
      loading.value = false
    }
  }

  async function login(email: string, password: string): Promise<void> {
    loading.value = true
    error.value = null
    try {
      const res = await api.login(email, password)
      user.value = res.user
      accessToken.value = res.access_token
      setStoredTokens(res.access_token, res.refresh_token)
      initialized.value = true
    } catch (err) {
      error.value = err instanceof Error ? err.message : 'Login failed'
      throw err
    } finally {
      loading.value = false
    }
  }

  function logout(): void {
    user.value = null
    accessToken.value = null
    clearStoredTokens()
  }

  return {
    user,
    accessToken,
    loading,
    initialized,
    error,
    isAuthenticated,
    hydrateSession,
    register,
    login,
    logout,
  }
})
