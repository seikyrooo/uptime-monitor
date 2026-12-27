import { createRouter, createWebHistory } from 'vue-router'
import { token } from './api'

export const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/', component: () => import('./pages/MonitorsPage.vue') },
    { path: '/masuk', component: () => import('./pages/SignInPage.vue'), meta: { open: true } },
    { path: '/status', component: () => import('./pages/StatusPage.vue'), meta: { open: true, public: true } },
    { path: '/baru', component: () => import('./pages/MonitorForm.vue') },
    { path: '/layanan/:id', component: () => import('./pages/MonitorPage.vue'), props: true },
    { path: '/layanan/:id/ubah', component: () => import('./pages/MonitorForm.vue'), props: true },
    { path: '/akun', component: () => import('./pages/AccountPage.vue') },
    { path: '/:rest(.*)', redirect: '/' },
  ],
  scrollBehavior: (_to, _from, saved) => saved ?? { top: 0 },
})

router.beforeEach((to) => {
  const signedIn = token.get() !== null
  if (!to.meta.open && !signedIn) return '/masuk'
  if (to.path === '/masuk' && signedIn) return '/'
})
