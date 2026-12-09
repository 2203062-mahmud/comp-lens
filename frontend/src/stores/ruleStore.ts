import { computed, ref } from 'vue'
import { defineStore } from 'pinia'
import { api } from '@/api/client'
import type { RuleProfile, TestFramework, WCAGLevel } from '@/api/types'

export const useRuleStore = defineStore('rules', () => {
  const profiles = ref<RuleProfile[]>([])
  const loading = ref(false)
  const error = ref<string | null>(null)

  const defaultProfile = computed(
    () => profiles.value.find((p) => p.is_builtin) ?? profiles.value[0] ?? null,
  )

  async function fetchProfiles(): Promise<void> {
    loading.value = true
    error.value = null
    try {
      const res = await api.listRules()
      profiles.value = res.items
    } catch (err) {
      error.value = err instanceof Error ? err.message : 'Failed to load rule profiles'
    } finally {
      loading.value = false
    }
  }

  async function createProfile(payload: {
    name: string
    description: string
    wcag_level: WCAGLevel
    test_runner: TestFramework
    rules_json: Record<string, boolean>
  }): Promise<RuleProfile> {
    loading.value = true
    error.value = null
    try {
      const res = await api.createRule(payload)
      profiles.value.push(res.rule_profile)
      return res.rule_profile
    } catch (err) {
      error.value = err instanceof Error ? err.message : 'Failed to create rule profile'
      throw err
    } finally {
      loading.value = false
    }
  }

  async function deleteProfile(id: string): Promise<void> {
    await api.deleteRule(id)
    profiles.value = profiles.value.filter((p) => p.id !== id)
  }

  return {
    profiles,
    defaultProfile,
    loading,
    error,
    fetchProfiles,
    createProfile,
    deleteProfile,
  }
})
