<script setup lang="ts">
import { computed, useId } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { searchFromQuery } from '@/lib/status'

defineProps<{ label: string }>()
const route = useRoute()
const router = useRouter()
const id = useId()
const search = computed(() => searchFromQuery(route.query))

// The search lives in ?q= so it survives a reload and the way back from a detail page.
function update(event: Event) {
  const value = (event.target as HTMLInputElement).value
  const query = { ...route.query }
  if (value.trim()) query.q = value
  else delete query.q
  void router.replace({ query })
}
</script>

<template>
  <div class="catalog-search">
    <label
      :for="id"
      class="sr-only"
    >{{ label }}</label>
    <input
      :id="id"
      type="search"
      :value="search"
      :placeholder="label"
      autocomplete="off"
      enterkeyhint="search"
      data-testid="catalog-search"
      @input="update"
    >
  </div>
</template>
