<script setup lang="ts">
import { nextTick, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import SettingsMenu from '@/components/SettingsMenu.vue'
import { safeRedirect } from '@/lib/redirect'
import { login } from '@/lib/session'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()

const username = ref('')
const password = ref('')
const messageKey = ref('')
const busy = ref(false)
const usernameInput = ref<HTMLInputElement>()
const alertBox = ref<HTMLElement>()

onMounted(() => usernameInput.value?.focus())

async function submit() {
  if (busy.value) return
  busy.value = true
  messageKey.value = ''
  const result = await login(username.value, password.value)
  busy.value = false
  if (result === 'ok') {
    await router.push(safeRedirect(route.query.redirect))
    return
  }
  password.value = ''
  messageKey.value = result === 'invalid' ? 'login.invalid' : result === 'rate_limited' ? 'login.rateLimited' : 'login.error'
  await nextTick()
  alertBox.value?.focus()
}
</script>

<template>
  <div class="login">
    <header class="shell-header">
      <p class="brand">
        {{ t('app.name') }}
      </p>
      <SettingsMenu />
    </header>
    <main
      id="main"
      class="login-main"
    >
      <form
        class="login-card"
        novalidate
        @submit.prevent="submit"
      >
        <h1>{{ t('login.title') }}</h1>
        <p
          v-if="messageKey"
          ref="alertBox"
          class="form-alert"
          role="alert"
          tabindex="-1"
          data-testid="login-alert"
        >
          {{ t(messageKey) }}
        </p>
        <div class="field">
          <label for="login-username">{{ t('login.username') }}</label>
          <input
            id="login-username"
            ref="usernameInput"
            v-model="username"
            name="username"
            type="text"
            autocomplete="username"
            autocapitalize="none"
            spellcheck="false"
            required
          >
        </div>
        <div class="field">
          <label for="login-password">{{ t('login.password') }}</label>
          <input
            id="login-password"
            v-model="password"
            name="password"
            type="password"
            autocomplete="current-password"
            required
          >
        </div>
        <button
          type="submit"
          class="button"
          :disabled="busy"
        >
          {{ t('login.submit') }}
        </button>
      </form>
    </main>
  </div>
</template>
