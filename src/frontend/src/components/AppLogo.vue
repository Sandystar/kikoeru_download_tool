<script setup lang="ts">
withDefaults(
  defineProps<{
    size?: number
  }>(),
  {
    size: 36,
  }
)
</script>

<template>
  <div
    class="relative inline-flex shrink-0 items-center justify-center overflow-hidden rounded-xl border border-slate-700/50 bg-[#111936]"
    :style="{ width: `${size}px`, height: `${size}px` }"
  >
    <svg
      viewBox="0 0 32 32"
      class="h-[78%] w-[78%] text-[#2196f3]"
      fill="none"
      stroke="currentColor"
      stroke-width="2"
      stroke-linecap="round"
      stroke-linejoin="round"
    >
      <path d="M6 16v-3a10 10 0 0 1 20 0v3" stroke="#29b6f6" stroke-width="2.5" />
      <rect x="3.5" y="15" width="4.5" height="9" rx="2.25" fill="#334155" stroke="#29b6f6" stroke-width="1.5" />
      <rect x="24" y="15" width="4.5" height="9" rx="2.25" fill="#334155" stroke="#29b6f6" stroke-width="1.5" />
      <line x1="11" y1="16" x2="11" y2="20" stroke="#ff5252" stroke-width="2" />
      <line x1="13.5" y1="13.5" x2="13.5" y2="22.5" stroke="#f44336" stroke-width="2" />
      <line x1="16" y1="11" x2="16" y2="24" stroke="#ff5252" stroke-width="2" />
      <line x1="18.5" y1="13.5" x2="18.5" y2="22.5" stroke="#f44336" stroke-width="2" />
      <line x1="21" y1="16" x2="21" y2="20" stroke="#ff5252" stroke-width="2" />
    </svg>

    <div
      class="absolute bottom-0.5 right-0.5 flex h-4 w-4 items-center justify-center rounded-full border border-white/20 bg-[#f1f5f9]"
    >
      <svg
        viewBox="0 0 16 16"
        class="h-2.5 w-2.5 text-[#7c4dff]"
        fill="none"
        stroke="currentColor"
        stroke-width="2.5"
        stroke-linecap="round"
        stroke-linejoin="round"
      >
        <path d="M8 2v8m0 0l-3-3m3 3l3-3" />
        <path d="M2 13h12" />
      </svg>
    </div>
  </div>
</template>
