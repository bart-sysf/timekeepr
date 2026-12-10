import { createRouter, createWebHistory, type Router } from 'vue-router'
import { i18n } from '@/i18n'
import { setUnauthorizedHandler } from '@/lib/api/client'
import { clear, ensureLoaded, session } from '@/lib/session'
import BillingView from '@/views/BillingView.vue'
import CustomerDetailView from '@/views/CustomerDetailView.vue'
import CustomersView from '@/views/CustomersView.vue'
import EntriesView from '@/views/EntriesView.vue'
import HomeView from '@/views/HomeView.vue'
import LoginView from '@/views/LoginView.vue'
import NotFoundView from '@/views/NotFoundView.vue'
import OrgOverviewView from '@/views/OrgOverviewView.vue'
import ProjectDetailView from '@/views/ProjectDetailView.vue'
import ProjectsView from '@/views/ProjectsView.vue'
import ReportsView from '@/views/ReportsView.vue'
import SettingsView from '@/views/SettingsView.vue'
import WeekView from '@/views/WeekView.vue'

export const routes = [
  { path: '/login', component: LoginView, meta: { public: true, layout: 'bare', titleKey: 'login.title' } },
  { path: '/', component: HomeView, meta: { titleKey: 'noOrganization.title' } },
  { path: '/o/:orgSlug', component: OrgOverviewView, meta: { titleKey: 'overview.title' } },
  { path: '/o/:orgSlug/week', component: WeekView, meta: { titleKey: 'week.title' } },
  { path: '/o/:orgSlug/entries', component: EntriesView, meta: { titleKey: 'entries.title' } },
  { path: '/o/:orgSlug/billing', component: BillingView, meta: { titleKey: 'billing.title' } },
  { path: '/o/:orgSlug/reports', component: ReportsView, meta: { titleKey: 'reports.title', section: 'reports' } },
  { path: '/o/:orgSlug/customers', component: CustomersView, meta: { titleKey: 'customers.title', section: 'customers' } },
  { path: '/o/:orgSlug/customers/:id', component: CustomerDetailView, meta: { titleKey: 'customers.detailTitle', section: 'customers' } },
  { path: '/o/:orgSlug/projects', component: ProjectsView, meta: { titleKey: 'projects.title', section: 'projects' } },
  { path: '/o/:orgSlug/projects/:id', component: ProjectDetailView, meta: { titleKey: 'projects.detailTitle', section: 'projects' } },
  { path: '/o/:orgSlug/settings', component: SettingsView, meta: { titleKey: 'orgSettings.title', section: 'settings' } },
  { path: '/:pathMatch(.*)*', component: NotFoundView, meta: { titleKey: 'notFound.title' } },
]

export function createAppRouter(history = createWebHistory()) {
  const router = createRouter({ history, routes })
  router.beforeEach(async (to) => {
    await ensureLoaded()
    // The app shows the unavailable state; the route itself is not judged.
    if (session.status === 'error') return undefined
    if (session.status === 'anonymous') {
      return to.meta.public ? undefined : { path: '/login', query: { redirect: to.fullPath } }
    }
    return to.path === '/login' ? '/' : undefined
  })
  router.afterEach((to) => {
    const key = to.meta.titleKey as string | undefined
    document.title = key ? `${i18n.global.t(key)} · TimeKeepr` : 'TimeKeepr'
  })
  return router
}

/** A 401 in the middle of a visit ends the session and returns to the login screen. */
export function installUnauthorizedHandler(router: Router): void {
  setUnauthorizedHandler(() => {
    clear()
    const current = router.currentRoute.value
    if (current.path === '/login') return
    void router.push({ path: '/login', query: { redirect: current.fullPath } })
  })
}

export const router = createAppRouter()
