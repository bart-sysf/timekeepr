import { createApp } from 'vue'
import App from './App.vue'
import { i18n } from './i18n'
import { installUnauthorizedHandler, router } from './router'
import './styles/main.css'

document.documentElement.lang = i18n.global.locale.value
installUnauthorizedHandler(router)
createApp(App).use(router).use(i18n).mount('#app')
