<script setup lang="ts">
import { RouterLink, RouterView, useRouter } from 'vue-router'
import ThemeToggle from '@/components/ThemeToggle.vue'
import { useAuthStore } from '@/stores/authStore'

const auth = useAuthStore()
const router = useRouter()

async function handleLogout(): Promise<void> {
  auth.logout()
  await router.push('/login')
}
</script>

<template>
  <div class="app-shell">
    <header class="app-header">
      <RouterLink to="/" class="brand">
        <span class="brand-mark">CL</span>
        <span>CompLens</span>
      </RouterLink>

      <nav aria-label="Main navigation" class="nav-links">
        <RouterLink to="/">Workspace</RouterLink>
        <RouterLink to="/dashboard">Dashboard</RouterLink>
        <RouterLink to="/settings">Settings</RouterLink>
      </nav>

      <div class="user-controls">
        <ThemeToggle />
        <template v-if="auth.isAuthenticated && auth.user">
          <span class="user-chip">{{ auth.user.full_name }}</span>
          <button type="button" class="logout-btn" @click="handleLogout">Sign Out</button>
        </template>
        <RouterLink v-else to="/login" class="signin-link">Sign In</RouterLink>
      </div>
    </header>

    <main class="app-main">
      <RouterView />
    </main>
  </div>
</template>

<style scoped lang="scss">
.app-shell {
  min-height: 100vh;
  display: flex;
  flex-direction: column;
}

.app-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 1rem;
  padding: 0.8rem 1.5rem;
  border-bottom: 1px solid var(--border-subtle);
  background: var(--bg-surface);
}

.brand {
  display: inline-flex;
  align-items: center;
  gap: 0.55rem;
  font-weight: 800;
  font-size: 1.12rem;
  color: var(--text-primary);
  text-decoration: none;

  .brand-mark {
    background: var(--accent-primary);
    color: var(--accent-on-primary);
    font-size: 0.76rem;
    padding: 0.25rem 0.42rem;
    border-radius: 0.35rem;
    letter-spacing: 0.04em;
  }
}

.nav-links {
  display: flex;
  gap: 1.35rem;

  a {
    color: var(--text-secondary);
    text-decoration: none;
    font-weight: 600;
    font-size: 0.92rem;
    padding: 0.25rem 0;
    border-bottom: 2px solid transparent;

    &:hover {
      color: var(--text-primary);
    }

    &.router-link-active {
      color: var(--accent-text);
      border-bottom-color: var(--accent-text);
    }

    &:focus-visible {
      outline: 2px solid var(--accent-focus);
      outline-offset: 3px;
    }
  }
}

.user-controls {
  display: flex;
  align-items: center;
  gap: 0.75rem;
}

.user-chip {
  font-size: 0.84rem;
  font-weight: 600;
  color: var(--text-secondary);
}

.logout-btn {
  background: var(--bg-muted);
  border: 1px solid var(--border-strong);
  color: var(--text-primary);
  font-size: 0.8rem;
  font-weight: 600;
  padding: 0.35rem 0.7rem;
  border-radius: 0.4rem;
  cursor: pointer;

  &:hover {
    background: var(--bg-hover);
  }

  &:focus-visible {
    outline: 2px solid var(--accent-focus);
    outline-offset: 2px;
  }
}

.signin-link {
  color: var(--accent-text);
  font-weight: 600;
  font-size: 0.88rem;
  text-decoration: none;
}

.app-main {
  flex: 1;
  padding: 1.5rem;
  max-width: 1240px;
  width: 100%;
  margin: 0 auto;
  box-sizing: border-box;
}

@media (max-width: 640px) {
  .app-main {
    padding: 1rem;
  }

  .app-header {
    padding: 0.75rem 1rem;
  }
}
</style>
