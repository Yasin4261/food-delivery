<script setup>
import NavBar from '@/components/NavBar.vue'
import VerifyBanner from '@/components/VerifyBanner.vue'
</script>

<template>
  <div class="flex min-h-screen flex-col">
    <NavBar />
    <VerifyBanner />
    <main class="mx-auto w-full max-w-[1240px] grow px-4 py-6 sm:px-6 sm:py-10">
      <RouterView />
    </main>
    <footer class="border-t border-line py-5">
      <div class="mx-auto max-w-[1240px] px-4 text-center text-xs text-gray-600">
        {{ $t('footer.tagline') }}
      </div>
    </footer>
  </div>
</template>
