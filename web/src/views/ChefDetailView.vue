<script setup>
import { onMounted, ref } from 'vue'
import { formatMoney as money } from '@/lib/money'
import { useRouter } from 'vue-router'
import { api, page } from '@/api/client'
import { useAuthStore } from '@/stores/auth'
import { useCartStore } from '@/stores/cart'
import DietaryBadges from '@/components/DietaryBadges.vue'
import { useFavoritesStore } from '@/stores/favorites'

const props = defineProps({ id: { type: String, required: true } })
const auth = useAuthStore()
const cart = useCartStore()
const favorites = useFavoritesStore()
const router = useRouter()

const canFavorite = auth.isAuthenticated && !auth.isChef

async function toggleFavorite() {
  try {
    await favorites.toggle(chef.value.id)
  } catch (e) {
    error.value = e.message
  }
}

// Opens (or reuses) the thread with this chef and jumps into it.
async function startChat() {
  if (!auth.isAuthenticated) {
    router.push({ name: 'login', query: { redirect: `/chefs/${props.id}` } })
    return
  }
  try {
    const conv = await api.post('/chat/conversations', { chef_id: chef.value.id })
    router.push({ path: '/chat', query: { c: conv.id } })
  } catch (e) {
    error.value = e.message
  }
}

const chef = ref(null)
const items = ref([])
const reviews = ref([])
const reviewsTotal = ref(0)
const loading = ref(true)
const error = ref('')
const justAdded = ref(0) // menu item id flashed after add

const stars = (n) => '★'.repeat(n) + '☆'.repeat(5 - n)
const when = (iso) => new Date(iso).toLocaleDateString()

// Gallery photos beyond the cover (#93); item.images is a JSON array string.
function gallery(item) {
  if (!item.images) return []
  try {
    return JSON.parse(item.images)
  } catch {
    return []
  }
}

function addToCart(item) {
  if (!auth.isAuthenticated) {
    router.push({ name: 'login', query: { redirect: `/chefs/${props.id}` } })
    return
  }
  cart.add(item, chef.value)
  justAdded.value = item.id
  setTimeout(() => (justAdded.value = 0), 1200)
}

onMounted(async () => {
  try {
    chef.value = await api.get(`/chefs/${props.id}`)
    items.value = page(await api.get(`/chefs/${props.id}/menu-items?limit=100`)).items
    const rp = page(await api.get(`/chefs/${props.id}/reviews?limit=20`))
    reviews.value = rp.items
    reviewsTotal.value = rp.total
    if (canFavorite) await favorites.load().catch(() => {})
  } catch (e) {
    error.value = e.message
  } finally {
    loading.value = false
  }
})
</script>

<template>
  <div class="space-y-6">
    <p v-if="error" class="rounded-lg bg-red-50 px-3 py-2 text-sm text-red-700">{{ error }}</p>

    <div v-if="loading" class="space-y-4">
      <div class="skeleton h-28"></div>
      <div class="grid gap-3 sm:grid-cols-2"><div class="skeleton h-24"></div><div class="skeleton h-24"></div></div>
    </div>

    <template v-else-if="chef">
      <div class="grid overflow-hidden rounded-[2rem] border border-line bg-white sm:grid-cols-[minmax(0,1fr)_2fr]">
        <div class="relative grid min-h-44 place-items-center overflow-hidden bg-brand-100 sm:min-h-64">
          <img v-if="chef.image_url" :src="chef.image_url" alt="" class="absolute inset-0 h-full w-full object-cover" />
          <div v-else aria-hidden="true" class="grid size-24 place-items-center rounded-full border border-brand-300 bg-brand-50 font-display text-5xl italic text-brand-700">
            {{ (chef.business_name || '?')[0].toUpperCase() }}
          </div>
        </div>
        <div class="flex min-w-0 flex-col items-start justify-center px-6 py-6 sm:px-8">
          <div class="flex flex-wrap items-center gap-2">
            <h1 class="page-title">{{ chef.business_name }}</h1>
            <span v-if="chef.is_online" class="badge bg-green-100 text-green-700">{{ $t('chef.online') }}</span>
            <span v-if="chef.is_open_now === false" class="badge bg-gray-100 text-gray-500">{{ $t('hours.closedBadge') }}</span>
            <button
              v-if="canFavorite"
              type="button"
              class="ml-auto grid size-10 place-items-center rounded-full border border-line bg-canvas text-xl text-clay hover:border-brand-300"
              :aria-pressed="favorites.has(chef.id)"
              :aria-label="favorites.has(chef.id) ? $t('favorites.removeTitle') : $t('favorites.addTitle')"
              :title="favorites.has(chef.id) ? $t('favorites.removeTitle') : $t('favorites.addTitle')"
              @click="toggleFavorite"
            >
              <span aria-hidden="true">{{ favorites.has(chef.id) ? '♥' : '♡' }}</span>
            </button>
          </div>
          <p v-if="chef.bio" class="mt-1 text-gray-600">{{ chef.bio }}</p>
          <p class="mt-1 text-sm text-gray-500">{{ chef.kitchen_address }}</p>
          <p class="mt-1 text-sm">
            <span class="badge bg-amber-50 text-amber-700">★ {{ chef.rating?.toFixed(1) ?? '—' }}</span>
            <span class="ml-1 text-gray-400">{{ chef.total_reviews }} · {{ $t('chef.reviews').toLowerCase() }}</span>
          </p>
          <button v-if="!auth.isChef" class="btn-ghost mt-3" @click="startChat">{{ $t('chef.chatWithChef') }}</button>
        </div>
      </div>

      <div>
        <h2 class="page-title mb-4">{{ $t('chef.menu') }}</h2>
        <div v-if="!items.length" class="empty-state">
          <span class="empty-state-emoji">🥘</span>
          <p class="font-medium text-gray-600">{{ $t('chef.noDishes') }}</p>
          <p class="text-sm">{{ $t('chef.noDishesHint') }}</p>
        </div>
        <div v-else class="grid gap-3 sm:grid-cols-2">
          <div v-for="item in items" :key="item.id" class="card flex flex-wrap items-start justify-between gap-3">
            <img v-if="item.image_url" :src="item.image_url" :alt="item.name" loading="lazy" class="size-16 shrink-0 rounded-xl object-cover sm:size-20" />
            <div class="min-w-[8rem] flex-1">
              <h3 class="font-display text-xl">{{ item.name }}</h3>
              <p v-if="item.description" class="text-sm text-gray-600">{{ item.description }}</p>
              <p class="mt-1.5 flex flex-wrap items-center gap-1">
                <span class="badge bg-brand-50 text-brand-700">{{ money(item.price) }}</span>
                <span v-if="item.total_reviews" class="badge bg-amber-50 text-amber-700">
                  ★ {{ item.rating?.toFixed(1) }}
                </span>
                <DietaryBadges :item="item" />
              </p>
              <div v-if="gallery(item).length" class="mt-2 flex flex-wrap gap-1.5">
                <a v-for="url in gallery(item)" :key="url" :href="url" target="_blank" rel="noopener">
                  <img :src="url" class="h-14 w-14 rounded-lg object-cover transition hover:opacity-80" alt="" />
                </a>
              </div>
            </div>
            <button
              class="btn-primary shrink-0"
              :class="justAdded === item.id && 'bg-green-600 hover:bg-green-600'"
              :disabled="!item.is_available"
              @click="addToCart(item)"
            >
              {{ justAdded === item.id ? $t('chef.added') : item.is_available ? $t('chef.add') : $t('chef.soldOut') }}
            </button>
          </div>
        </div>
      </div>

      <div>
        <h2 class="page-title mb-4">{{ $t('chef.reviews') }} <span class="text-sm font-normal text-gray-400">({{ reviewsTotal }})</span></h2>
        <div v-if="!reviews.length" class="empty-state">
          <span class="empty-state-emoji">⭐</span>
          <p class="font-medium text-gray-600">{{ $t('chef.noReviews') }}</p>
          <p class="text-sm">{{ $t('chef.noReviewsHint') }}</p>
        </div>
        <div v-else class="space-y-3">
          <div v-for="r in reviews" :key="r.id" class="card py-3">
            <div class="flex items-center justify-between">
              <span class="text-amber-400">{{ stars(r.rating) }}</span>
              <span class="text-xs text-gray-400">{{ when(r.created_at) }}</span>
            </div>
            <p v-if="r.comment" class="mt-1 text-sm text-gray-600">{{ r.comment }}</p>
          </div>
        </div>
      </div>
    </template>
  </div>
</template>
