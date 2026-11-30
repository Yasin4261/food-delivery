<script setup>
import { onMounted, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { api, page } from '@/api/client'
import { useAuthStore } from '@/stores/auth'
import { useFavoritesStore } from '@/stores/favorites'

const auth = useAuthStore()
const favorites = useFavoritesStore()

const chefs = ref([])
const loading = ref(true)
const error = ref('')

// Optional "deliver to me" filter by coordinates.
const lat = ref('')
const lng = ref('')
const nearbyActive = ref(false)

// Sort + minimum rating for the browse list (server-validated whitelist).
const sort = ref('')
const minRating = ref('')

// Customers see and use the favorite hearts; chefs don't favorite themselves.
const canFavorite = auth.isAuthenticated && !auth.isChef

async function toggleFavorite(chef) {
  try {
    await favorites.toggle(chef.id)
  } catch (e) {
    error.value = e.message
  }
}

async function loadAll() {
  loading.value = true
  error.value = ''
  nearbyActive.value = false
  try {
    const p = new URLSearchParams({ limit: '50' })
    if (sort.value) p.set('sort', sort.value)
    if (minRating.value) p.set('min_rating', minRating.value)
    chefs.value = page(await api.get(`/chefs?${p}`)).items
  } catch (e) {
    error.value = e.message
  } finally {
    loading.value = false
  }
}

async function loadNearby() {
  if (lat.value === '' || lng.value === '') return loadAll()
  loading.value = true
  error.value = ''
  try {
    const p = new URLSearchParams({ lat: lat.value, lng: lng.value, limit: '50' })
    chefs.value = page(await api.get(`/chefs/nearby?${p}`)).items
    nearbyActive.value = true
  } catch (e) {
    error.value = e.message
  } finally {
    loading.value = false
  }
}

const initial = (chef) => (chef.business_name || '?')[0].toUpperCase()

onMounted(() => {
  loadAll()
  if (canFavorite) favorites.load().catch(() => {})
})
</script>

<template>
  <div class="space-y-9 sm:space-y-12">
    <section aria-labelledby="storefront-title" class="grid overflow-hidden rounded-[2rem] bg-brand-900 text-white md:grid-cols-[minmax(0,1fr)_minmax(0,1.05fr)]">
      <div class="flex flex-col items-start justify-center px-6 py-9 sm:px-10 sm:py-12 lg:px-12">
        <h1 id="storefront-title" class="max-w-lg font-display text-[clamp(2.6rem,6vw,5.25rem)] leading-[0.98] tracking-[-0.065em]">
          {{ $t('browse.heroTitle') }}
        </h1>
        <p class="mt-5 max-w-sm text-sm leading-relaxed text-brand-100 sm:text-base">{{ $t('browse.subtitle') }}</p>
        <a href="#kitchens" class="btn mt-6 gap-3 bg-[#f5e1be] px-5 text-brand-900 hover:bg-[#fff2d8]">
          {{ $t('browse.explore') }}
          <span aria-hidden="true">↓</span>
        </a>
      </div>
      <img
        src="/images/home-table.jpg"
        alt=""
        fetchpriority="high"
        class="h-52 w-full object-cover object-center sm:h-64 md:h-full md:min-h-[390px]"
      />
    </section>

    <section id="kitchens" aria-labelledby="kitchens-title" class="scroll-mt-36 space-y-5">
      <div class="flex flex-wrap items-end justify-between gap-4">
        <h2 id="kitchens-title" class="page-title">{{ $t('browse.title') }}</h2>

        <div class="flex flex-wrap items-center gap-2">
          <select v-model="sort" :aria-label="$t('browse.sortLabel')" class="input w-auto max-w-full" @change="loadAll">
            <option value="">{{ $t('filters.sortDefault') }}</option>
            <option value="rating">{{ $t('filters.sortRating') }}</option>
            <option value="popular">{{ $t('filters.sortPopular') }}</option>
          </select>
          <select v-model="minRating" :aria-label="$t('browse.ratingLabel')" class="input w-auto max-w-full" @change="loadAll">
            <option value="">{{ $t('filters.anyRating') }}</option>
            <option value="3">★ 3+</option>
            <option value="4">★ 4+</option>
            <option value="4.5">★ 4.5+</option>
          </select>
          <details class="relative">
            <summary class="btn-ghost cursor-pointer">
              {{ $t('browse.locationFilter') }}
              <span aria-hidden="true">⌄</span>
            </summary>
            <form class="card z-10 mt-2 w-[min(17rem,calc(100vw-2rem))] space-y-3 shadow-lg sm:absolute sm:right-0 sm:top-full" @submit.prevent="loadNearby">
              <div class="grid grid-cols-2 gap-2">
                <label class="label">
                  {{ $t('browse.lat') }}
                  <input v-model="lat" inputmode="decimal" type="number" step="any" required class="input mt-1" placeholder="41.0082" />
                </label>
                <label class="label">
                  {{ $t('browse.lng') }}
                  <input v-model="lng" inputmode="decimal" type="number" step="any" required class="input mt-1" placeholder="28.9784" />
                </label>
              </div>
              <button class="btn-primary w-full">{{ $t('browse.nearby') }}</button>
            </form>
          </details>
          <button v-if="nearbyActive" type="button" class="btn-ghost" @click="loadAll">{{ $t('browse.showAll') }}</button>
        </div>
      </div>

      <p v-if="error" role="alert" class="rounded-xl bg-red-50 px-4 py-3 text-sm text-red-700">{{ error }}</p>

      <div v-if="loading" aria-hidden="true" class="grid gap-5 sm:grid-cols-2 lg:grid-cols-3">
        <div v-for="n in 3" :key="n" class="skeleton h-64"></div>
      </div>

      <div v-else-if="!chefs.length" class="rounded-[1.5rem] border border-dashed border-brand-300 bg-brand-50 px-5 py-10 text-center">
        <p class="font-display text-2xl text-brand-900">{{ $t('browse.empty') }}</p>
        <p class="mt-2 text-sm text-gray-600">{{ $t('browse.emptyHint') }}</p>
      </div>

      <ul v-else class="grid gap-5 sm:grid-cols-2 lg:grid-cols-3">
        <li v-for="chef in chefs" :key="chef.id" class="group relative min-w-0 rounded-2xl">
          <RouterLink :to="`/chefs/${chef.id}`" class="card-hover block h-full overflow-hidden p-0">
            <div class="relative grid h-44 place-items-center overflow-hidden bg-brand-100">
              <img
                v-if="chef.image_url"
                :src="chef.image_url"
                alt=""
                loading="lazy"
                class="h-full w-full object-cover transition duration-300 group-hover:scale-[1.03]"
              />
              <span v-else aria-hidden="true" class="grid size-[5.5rem] place-items-center rounded-full border border-brand-300 bg-brand-50 font-display text-4xl italic text-brand-700">
                {{ initial(chef) }}
              </span>
              <span
                v-if="chef.is_online"
                class="absolute bottom-3 left-3 rounded-full bg-white px-2.5 py-1 text-xs font-semibold text-brand-800"
              >
                <span class="mr-1 inline-block size-2 rounded-full bg-brand-500" aria-hidden="true"></span>
                {{ $t('dashboard.online') }}
              </span>
            </div>
            <div class="space-y-2 p-4">
              <div class="flex items-start justify-between gap-2">
                <h3 class="min-w-0 break-words font-display text-xl leading-tight">{{ chef.business_name }}</h3>
                <span class="badge shrink-0 bg-amber-50 text-amber-800">★ {{ chef.rating?.toFixed(1) ?? '—' }} ({{ chef.total_reviews }})</span>
              </div>
              <p v-if="chef.specialty" class="truncate text-sm text-gray-600">{{ chef.specialty }}</p>
              <div class="flex min-w-0 items-center justify-between gap-2">
                <p class="truncate text-sm text-gray-600">{{ chef.kitchen_city || chef.kitchen_address }}</p>
                <span v-if="chef.is_open_now === false" class="badge shrink-0 bg-gray-100 text-gray-600">{{ $t('hours.closedBadge') }}</span>
              </div>
            </div>
          </RouterLink>
          <button
            v-if="canFavorite"
            type="button"
            class="absolute right-3 top-3 grid size-10 place-items-center rounded-full bg-white text-xl text-clay shadow-sm hover:bg-canvas"
            :aria-label="favorites.has(chef.id) ? $t('favorites.removeTitle') : $t('favorites.addTitle')"
            :aria-pressed="favorites.has(chef.id)"
            @click="toggleFavorite(chef)"
          >
            <span aria-hidden="true">{{ favorites.has(chef.id) ? '♥' : '♡' }}</span>
          </button>
        </li>
      </ul>
    </section>
  </div>
</template>
