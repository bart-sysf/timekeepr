import { createRouter, createWebHistory } from 'vue-router'
import { i18n } from '@/i18n'
import NotFoundView from '@/views/NotFoundView.vue'
import OverviewView from '@/views/OverviewView.vue'

export const routes = [
  { path: '/', component: OverviewView, meta: { titleKey: 'overview.title' } },
  { path: '/:pathMatch(.*)*', component: NotFoundView, meta: { titleKey: 'notFound.title' } },
]

export function createAppRouter(history = createWebHistory()) {
  const router = createRouter({ history, routes })
  router.afterEach((to) => {
    const key = to.meta.titleKey as string | undefined
    document.title = key ? `${i18n.global.t(key)} · TimeKeepr` : 'TimeKeepr'
  })
  return router
}

export const router = createAppRouter()
