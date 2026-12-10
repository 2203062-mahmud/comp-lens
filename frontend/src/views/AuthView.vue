<script setup lang="ts">
import { ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useAuthStore } from '@/stores/authStore'

const auth = useAuthStore()
const router = useRouter()
const route = useRoute()

const mode = ref<'login' | 'register'>('login')
const fullName = ref('')
const email = ref('')
const password = ref('')
const formError = ref<string | null>(null)

async function handleSubmit(): Promise<void> {
  formError.value = null
  try {
    if (mode.value === 'register') {
      await auth.register(fullName.value, email.value, password.value)
    } else {
      await auth.login(email.value, password.value)
    }
    const redirect = typeof route.query.redirect === 'string' ? route.query.redirect : '/'
    await router.push(redirect)
  } catch (err) {
    formError.value = err instanceof Error ? err.message : 'Authentication failed'
  }
}
</script>

<template>
  <section class="auth-wrapper">
    <div class="auth-card">
      <div class="auth-header">
        <h1>{{ mode === 'login' ? 'Sign in to CompLens' : 'Create Developer Account' }}</h1>
        <p>
          Automated WCAG 2.1 AA accessibility, Vue 3 / TypeScript best-practice, and unit-test
          auditing workspace.
        </p>
      </div>

      <div class="mode-tabs" role="tablist" aria-label="Authentication mode">
        <button
          type="button"
          role="tab"
          :aria-selected="mode === 'login'"
          :class="{ active: mode === 'login' }"
          @click="mode = 'login'"
        >
          Sign In
        </button>
        <button
          type="button"
          role="tab"
          :aria-selected="mode === 'register'"
          :class="{ active: mode === 'register' }"
          @click="mode = 'register'"
        >
          Register
        </button>
      </div>

      <div v-if="formError" class="error-alert" role="alert">
        {{ formError }}
      </div>

      <form class="auth-form" @submit.prevent="handleSubmit">
        <div v-if="mode === 'register'" class="field">
          <label for="auth-fullname">Full Name</label>
          <input
            id="auth-fullname"
            v-model="fullName"
            type="text"
            required
            minlength="2"
            autocomplete="name"
            placeholder="e.g. Mahmudul Hasan"
          />
        </div>

        <div class="field">
          <label for="auth-email">Email Address</label>
          <input
            id="auth-email"
            v-model="email"
            type="email"
            required
            autocomplete="email"
            placeholder="developer@example.com"
          />
        </div>

        <div class="field">
          <label for="auth-password">Password</label>
          <input
            id="auth-password"
            v-model="password"
            type="password"
            required
            minlength="8"
            :autocomplete="mode === 'login' ? 'current-password' : 'new-password'"
            placeholder="Minimum 8 characters"
          />
        </div>

        <button type="submit" class="primary-btn" :disabled="auth.loading">
          {{
            auth.loading
              ? 'Authenticating...'
              : mode === 'login'
                ? 'Sign In'
                : 'Create Account & Continue'
          }}
        </button>
      </form>
    </div>
  </section>
</template>

<style scoped lang="scss">
.auth-wrapper {
  display: flex;
  justify-content: center;
  padding: 2.5rem 1rem;
}

.auth-card {
  width: 100%;
  max-width: 440px;
  background: var(--bg-surface);
  border: 1px solid var(--border-subtle);
  border-radius: 0.85rem;
  padding: 2rem;
  box-shadow: var(--shadow-card);
}

.auth-header {
  margin-bottom: 1.25rem;

  h1 {
    margin: 0 0 0.4rem 0;
    font-size: 1.4rem;
    color: var(--text-primary);
  }

  p {
    margin: 0;
    font-size: 0.88rem;
    color: var(--text-muted);
    line-height: 1.45;
  }
}

.mode-tabs {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 0.4rem;
  background: var(--bg-subtle);
  padding: 0.3rem;
  border-radius: 0.5rem;
  margin-bottom: 1.25rem;

  button {
    border: none;
    background: transparent;
    padding: 0.5rem;
    border-radius: 0.35rem;
    font-weight: 600;
    color: var(--text-secondary);
    cursor: pointer;

    &.active {
      background: var(--bg-surface);
      color: var(--text-primary);
      box-shadow: 0 1px 3px rgba(0, 0, 0, 0.14);
    }

    &:focus-visible {
      outline: 2px solid var(--accent-focus);
      outline-offset: 2px;
    }
  }
}

.error-alert {
  background: var(--status-danger-bg);
  border: 1px solid var(--status-danger-border);
  color: var(--status-danger-text);
  padding: 0.7rem 0.9rem;
  border-radius: 0.5rem;
  font-size: 0.86rem;
  margin-bottom: 1rem;
}

.auth-form {
  display: flex;
  flex-direction: column;
  gap: 1rem;
}

.field {
  display: flex;
  flex-direction: column;
  gap: 0.35rem;

  label {
    font-size: 0.85rem;
    font-weight: 600;
    color: var(--text-secondary);
  }

  input {
    padding: 0.6rem 0.75rem;
    background: var(--input-bg);
    border: 1px solid var(--input-border);
    border-radius: 0.45rem;
    font-size: 0.92rem;
    color: var(--text-primary);

    &:focus {
      outline: 2px solid var(--accent-focus);
      outline-offset: 1px;
      border-color: var(--accent-focus);
    }
  }
}

.primary-btn {
  margin-top: 0.35rem;
  padding: 0.7rem 1rem;
  background: var(--accent-primary);
  color: var(--accent-on-primary);
  border: none;
  border-radius: 0.5rem;
  font-weight: 700;
  font-size: 0.95rem;
  cursor: pointer;

  &:hover:not(:disabled) {
    background: var(--accent-primary-hover);
  }

  &:disabled {
    opacity: 0.65;
    cursor: not-allowed;
  }

  &:focus-visible {
    outline: 2px solid var(--accent-focus);
    outline-offset: 2px;
  }
}
</style>
