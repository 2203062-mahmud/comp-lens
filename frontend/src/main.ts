import { createApp } from 'vue'
import { createPinia } from 'pinia'
import App from './App.vue'
import router from './router'
import { useThemeStore } from './stores/themeStore'
import './styles/main.scss'

const app = createApp(App)
const pinia = createPinia()
app.use(pinia)

// Hydrate persisted theme preference (default: 'system') prior to mount
useThemeStore(pinia)

app.use(router)
app.mount('#app')
