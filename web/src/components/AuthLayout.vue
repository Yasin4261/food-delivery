<script setup>
defineProps({
  title: { type: String, required: true },
  subtitle: { type: String, required: true },
})
</script>

<template>
  <section class="mx-auto grid max-w-5xl overflow-hidden rounded-[2rem] border border-line bg-white shadow-sm md:grid-cols-2">
    <div class="relative min-h-44 overflow-hidden bg-brand-900 md:min-h-[590px]">
      <img
        src="/images/home-table.jpg"
        alt=""
        class="absolute inset-0 h-full w-full object-cover object-center"
        fetchpriority="high"
      />
      <div class="absolute inset-0 bg-gradient-to-t from-brand-900/95 via-brand-900/10 to-transparent"></div>
      <p class="absolute bottom-5 left-6 right-6 max-w-xs font-display text-2xl leading-tight text-white md:bottom-10 md:left-9 md:text-4xl">
        {{ $t('browse.heroTitle') }}
      </p>
    </div>
    <div class="flex flex-col justify-center px-6 py-8 sm:px-10 md:px-12 md:py-12">
      <h1 class="page-title">{{ title }}</h1>
      <p class="page-subtitle mt-2 leading-relaxed">{{ subtitle }}</p>
      <div class="mt-7">
        <slot />
      </div>
    </div>
  </section>
</template>
