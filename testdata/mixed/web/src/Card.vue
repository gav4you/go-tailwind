<script setup lang="ts">
defineProps<{ title: string; active?: boolean; size: 'sm' | 'lg' }>()
const sizes = { sm: 'p-2', lg: 'p-6 xl:p-8' }
</script>

<template>
  <article class="rounded-lg shadow-sm" :class="[sizes[size], active ? 'ring-2 ring-emerald-500' : 'ring-1 ring-slate-200', { 'opacity-50': !title }]">
    <h2 v-bind:class="{ 'text-lg': size === 'lg', 'text-base leading-6': size === 'sm' }" @click.prevent="$emit('open')">{{ title }}</h2>
    <Transition enter-active-class="duration-300 ease-out" enter-from-class="scale-95 opacity-0"><slot v-if="active" /></Transition>
  </article>
</template>

<style scoped>
article { @apply my-3; border-color: theme('colors.slate.300'); }
</style>
