<script setup>
import { ref } from 'vue'
import { useRouter, RouterLink } from 'vue-router'
import AuthLayout from '@/components/AuthLayout.vue'
import { useAuthStore } from '@/stores/auth'

const auth = useAuthStore()
const router = useRouter()

const form = ref({ username: '', email: '', password: '', role: 'customer' })
const error = ref('')
const loading = ref(false)

async function submit() {
  error.value = ''
  loading.value = true
  try {
    await auth.register({ ...form.value })
    router.push({ name: auth.isChef ? 'chef-dashboard' : 'chefs' })
  } catch (e) {
    error.value = e.message || 'registration failed'
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <AuthLayout :title="$t('auth.joinTitle')" :subtitle="$t('auth.joinSubtitle')">
    <form class="space-y-4" @submit.prevent="submit">
      <div>
        <label class="label" for="register-username">{{ $t('auth.username') }}</label>
        <input id="register-username" v-model="form.username" class="input" required minlength="3" autocomplete="username" :placeholder="$t('auth.usernamePlaceholder')" />
      </div>
      <div>
        <label class="label" for="register-email">{{ $t('auth.email') }}</label>
        <input id="register-email" v-model="form.email" type="email" class="input" required autocomplete="email" :placeholder="$t('auth.emailPlaceholder')" />
      </div>
      <div>
        <label class="label" for="register-password">{{ $t('auth.password') }}</label>
        <input id="register-password" v-model="form.password" type="password" class="input" required minlength="6" autocomplete="new-password" :placeholder="$t('auth.passwordMin')" />
      </div>
      <fieldset>
        <legend class="label">{{ $t('auth.iWantTo') }}</legend>
        <div class="grid grid-cols-2 gap-2">
          <button
            type="button"
            class="rounded-lg border px-3 py-2 text-sm font-medium transition"
            :class="form.role === 'customer' ? 'border-brand-500 bg-brand-50 text-brand-700' : 'border-gray-300 text-gray-600 hover:bg-gray-50'"
            :aria-pressed="form.role === 'customer'"
            @click="form.role = 'customer'"
          >
            {{ $t('auth.orderFood') }}
          </button>
          <button
            type="button"
            class="rounded-lg border px-3 py-2 text-sm font-medium transition"
            :class="form.role === 'chef' ? 'border-brand-500 bg-brand-50 text-brand-700' : 'border-gray-300 text-gray-600 hover:bg-gray-50'"
            :aria-pressed="form.role === 'chef'"
            @click="form.role = 'chef'"
          >
            {{ $t('auth.cookSell') }}
          </button>
        </div>
      </fieldset>
      <p v-if="error" role="alert" class="rounded-lg bg-red-50 px-3 py-2 text-sm text-red-700">{{ error }}</p>
      <button class="btn-primary w-full" :disabled="loading">
        {{ loading ? $t('auth.creating') : $t('auth.createAccount') }}
      </button>
      <p class="text-center text-sm text-gray-500">
        {{ $t('auth.haveAccount') }}
        <RouterLink to="/login" class="font-medium text-brand-600 hover:underline">{{ $t('auth.login') }}</RouterLink>
      </p>
    </form>
  </AuthLayout>
</template>
