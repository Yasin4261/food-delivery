<script setup>
import { ref } from 'vue'
import { useRoute, useRouter, RouterLink } from 'vue-router'
import AuthLayout from '@/components/AuthLayout.vue'
import { useAuthStore } from '@/stores/auth'

const auth = useAuthStore()
const route = useRoute()
const router = useRouter()

const email = ref('')
const password = ref('')
const error = ref('')
const loading = ref(false)

async function submit() {
  error.value = ''
  loading.value = true
  try {
    await auth.login(email.value, password.value)
    const redirect = route.query.redirect
    if (redirect) router.push(redirect)
    else router.push({ name: auth.isChef ? 'chef-dashboard' : 'chefs' })
  } catch (e) {
    error.value = e.message || 'login failed'
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <AuthLayout :title="$t('auth.welcomeTitle')" :subtitle="$t('auth.welcomeSubtitle')">
    <form class="space-y-4" @submit.prevent="submit">
      <div>
        <label class="label" for="login-email">{{ $t('auth.email') }}</label>
        <input id="login-email" v-model="email" type="email" class="input" required autocomplete="email" :placeholder="$t('auth.emailPlaceholder')" />
      </div>
      <div>
        <div class="mb-1 flex items-center justify-between">
          <label class="label !mb-0" for="login-password">{{ $t('auth.password') }}</label>
          <RouterLink to="/forgot-password" class="text-xs font-medium text-brand-600 hover:underline">
            {{ $t('auth.forgotPassword') }}
          </RouterLink>
        </div>
        <input
          id="login-password" v-model="password"
          type="password"
          class="input"
          required
          autocomplete="current-password"
          :placeholder="$t('auth.passwordDots')"
        />
      </div>
      <p v-if="error" role="alert" class="rounded-lg bg-red-50 px-3 py-2 text-sm text-red-700">{{ error }}</p>
      <button class="btn-primary w-full" :disabled="loading">{{ loading ? $t('auth.loggingIn') : $t('auth.login') }}</button>
      <p class="text-center text-sm text-gray-500">
        {{ $t('auth.noAccount') }}
        <RouterLink to="/register" class="font-medium text-brand-600 hover:underline">{{ $t('auth.signup') }}</RouterLink>
      </p>
    </form>
  </AuthLayout>
</template>
