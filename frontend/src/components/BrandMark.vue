<script setup lang="ts">
// 应用品牌标识：与桌面图标同源（渐变圆角方 + 上升折线 + 领航星）。
// 小尺寸用简化几何，保证在 18px 下依然清晰。
withDefaults(defineProps<{ size?: number }>(), { size: 18 })

// 同页可能出现多个实例，渐变 id 必须唯一，否则互相抢占
const uid = 'bm' + Math.random().toString(36).slice(2, 8)
</script>

<template>
  <svg
    class="brand-mark"
    :width="size"
    :height="size"
    viewBox="0 0 1024 1024"
    fill="none"
    xmlns="http://www.w3.org/2000/svg"
    aria-hidden="true"
  >
    <defs>
      <linearGradient :id="uid + 'bg'" x1="150" y1="40" x2="880" y2="990" gradientUnits="userSpaceOnUse">
        <stop offset="0" stop-color="#3E7FEE" />
        <stop offset="0.46" stop-color="#4B5FD9" />
        <stop offset="1" stop-color="#7A50C6" />
      </linearGradient>
      <clipPath :id="uid + 'clip'">
        <rect x="0" y="0" width="1024" height="1024" rx="232" />
      </clipPath>
    </defs>
    <g :clip-path="`url(#${uid}clip)`">
      <rect x="0" y="0" width="1024" height="1024" :fill="`url(#${uid}bg)`" />
    </g>
    <path
      d="M330 700 L616 410"
      stroke="#FFFFFF"
      stroke-width="150"
      stroke-linecap="round"
    />
    <path
      d="M792 150 C804 232 848 274 926 284 C848 294 804 336 792 418 C780 336 736 294 658 284 C736 274 780 232 792 150 Z"
      fill="#FFFFFF"
    />
  </svg>
</template>

<style scoped>
.brand-mark {
  display: block;
  flex: none;
}
</style>
