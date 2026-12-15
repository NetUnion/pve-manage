import { createApp } from 'vue'
import { VueQueryPlugin } from '@tanstack/vue-query'
import App from './App.vue'
import router from './router'
import { setUnauthorizedHandler } from './lib/api'
import { clearUserQueries, isLogoutInProgress } from './composables/useSession'
import { queryClient } from './lib/query-client'
import './assets/main.css'

let loginRedirectPending = false

createApp(App).use(router).use(VueQueryPlugin, { queryClient }).mount('#app')

void router.isReady().then(() => {
  setUnauthorizedHandler(() => {
    const current = router.currentRoute.value
    if (loginRedirectPending || isLogoutInProgress() || current.name === 'login') return
    loginRedirectPending = true
    clearUserQueries()
    void router.replace({
      name: 'login',
      query: { redirect: current.fullPath, reason: 'expired' },
    }).finally(() => {
      loginRedirectPending = false
    })
  })
})
