<script setup lang="ts">
withDefaults(defineProps<{ name: string; size?: number }>(), { size: 16 })
</script>

<template>
  <svg class="icon" :style="{ width: size + 'px', height: size + 'px' }" aria-hidden="true">
    <use :href="'#i-' + name" />
  </svg>
</template>
