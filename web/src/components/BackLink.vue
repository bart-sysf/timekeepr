<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'

const props = defineProps<{ slug: string; list: 'customers' | 'projects' }>()
const { t } = useI18n()
const route = useRoute()
const router = useRouter()

/** The list as it was left, with its filter, when the visit came from there. */
const href = computed(() => {
  // The history state is not reactive; it changes with the route.
  void route.fullPath
  const listPath = `/o/${props.slug}/${props.list}`
  const back = router.options.history.state.back
  return typeof back === 'string' && back.split('?')[0] === listPath ? back : listPath
})
</script>

<template>
  <RouterLink
    class="back-link"
    :to="href"
    data-testid="back-link"
  >
    {{ t(`${list}.back`) }}
  </RouterLink>
</template>
