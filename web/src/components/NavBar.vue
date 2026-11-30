<script setup>
import { computed, watch } from 'vue'
import { useRouter, RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useAuthStore } from '@/stores/auth'
import { useCartStore } from '@/stores/cart'
import { useNotificationsStore } from '@/stores/notifications'
import { setLocale } from '@/i18n'

const auth = useAuthStore()
const cart = useCartStore()
const notifications = useNotificationsStore()
const router = useRouter()
const { locale } = useI18n()

const cartCount = computed(() => cart.count)
const initial = computed(() => (auth.user?.username || auth.user?.email || '?')[0].toUpperCase())
const otherLocale = computed(() => (locale.value === 'tr' ? 'en' : 'tr'))

// Poll the badge counts while a session is active.
watch(
  () => auth.isAuthenticated,
  (loggedIn) => (loggedIn ? notifications.start() : notifications.stop()),
  { immediate: true },
)

async function logout() {
  await auth.logout()
  router.push({ name: 'login' })
}
</script>

<template>
  <header class="sticky top-0 z-40 border-b border-line bg-canvas/95 backdrop-blur">
    <nav :aria-label="$t('nav.main')" class="mx-auto flex max-w-[1240px] flex-wrap items-center gap-x-2 px-4 sm:gap-x-4 sm:px-6">
      <RouterLink :to="auth.isChef ? '/chef' : '/'" class="flex shrink-0 items-center gap-1.5 py-3 text-base sm:gap-2.5 sm:text-xl font-semibold tracking-tight">
        <span class="brand-mark size-8 sm:size-10" aria-hidden="true">Hc</span>
        <span>Home<span class="text-brand-600">Chef</span></span>
      </RouterLink>

      <div v-if="auth.isAuthenticated" class="order-last flex w-full min-w-0 flex-wrap gap-0.5 border-t border-line py-2 lg:order-none lg:w-auto lg:border-0">
        <template v-if="auth.isChef">
          <RouterLink to="/chef" class="nav-link px-2 text-xs sm:px-3 sm:text-sm" exact-active-class="router-link-active">
            {{ $t('nav.dashboard') }}
            <span v-if="notifications.pendingChefOrders" class="nav-count" :title="$t('nav.pendingTitle')">
              {{ notifications.pendingChefOrders }}
            </span>
          </RouterLink>
          <RouterLink to="/chef/menus" class="nav-link px-2 text-xs sm:px-3 sm:text-sm" exact-active-class="router-link-active">
            {{ $t('nav.myMenus') }}
          </RouterLink>
        </template>
        <template v-else>
          <RouterLink to="/" class="nav-link px-2 text-xs sm:px-3 sm:text-sm">{{ $t('nav.browse') }}</RouterLink>
          <RouterLink to="/search" class="nav-link px-2 text-xs sm:px-3 sm:text-sm">{{ $t('nav.search') }}</RouterLink>
          <RouterLink to="/orders" class="nav-link px-2 text-xs sm:px-3 sm:text-sm">
            {{ $t('nav.myOrders') }}
            <span v-if="notifications.activeOrders" class="nav-count" :title="$t('nav.activeTitle')">
              {{ notifications.activeOrders }}
            </span>
          </RouterLink>
          <RouterLink to="/favorites" class="nav-link px-2 text-xs sm:px-3 sm:text-sm">{{ $t('nav.favorites') }}</RouterLink>
        </template>
        <RouterLink to="/chat" class="nav-link px-2 text-xs sm:px-3 sm:text-sm">{{ $t('nav.chat') }}</RouterLink>
        <RouterLink v-if="auth.isAdmin" to="/admin" class="nav-link px-2 text-xs sm:px-3 sm:text-sm">{{ $t('nav.admin') }}</RouterLink>
      </div>

      <div class="ml-auto flex items-center gap-1.5 py-2 sm:gap-2">
        <button
          type="button"
          class="nav-link px-1.5 text-xs font-semibold uppercase sm:px-3"
          :aria-label="otherLocale === 'tr' ? 'Türkçe' : 'English'"
          @click="setLocale(otherLocale)"
        >
          {{ otherLocale }}
        </button>

        <template v-if="auth.isAuthenticated">
          <RouterLink v-if="!auth.isChef" to="/cart" class="nav-link border border-line bg-white px-2 text-xs sm:px-3 sm:text-sm">
            {{ $t('nav.cart') }}
            <span v-if="cartCount" class="nav-count">{{ cartCount }}</span>
          </RouterLink>
          <RouterLink to="/profile" class="rounded-full p-0.5" :aria-label="$t('nav.profileTitle')" :title="$t('nav.profileTitle')">
            <span class="flex size-8 items-center sm:size-9 justify-center rounded-full bg-brand-100 text-sm font-bold text-brand-800">{{ initial }}</span>
          </RouterLink>
          <button type="button" class="nav-link px-2 text-xs sm:px-3 sm:text-sm" @click="logout">{{ $t('nav.logout') }}</button>
        </template>
        <template v-else>
          <RouterLink to="/login" class="nav-link px-2 text-xs sm:px-3 sm:text-sm">{{ $t('nav.login') }}</RouterLink>
          <RouterLink to="/register" class="btn-primary">{{ $t('nav.signup') }}</RouterLink>
        </template>
      </div>
    </nav>
  </header>
</template>
