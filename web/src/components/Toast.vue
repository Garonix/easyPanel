<script setup>
import { X } from 'lucide-vue-next'

defineProps({
  toasts: {
    type: Array,
    default: () => []
  }
})

const emit = defineEmits(['close'])
</script>

<template>
  <div class="fixed bottom-5 right-5 z-50 flex flex-col gap-2 max-w-md w-full pointer-events-none px-4">
    <TransitionGroup
      enter-active-class="transform ease-out duration-200 transition"
      enter-from-class="translate-y-2 opacity-0 sm:translate-y-0 sm:translate-x-2"
      enter-to-class="translate-y-0 opacity-100 sm:translate-x-0"
      leave-active-class="transition ease-in duration-150"
      leave-from-class="opacity-100"
      leave-to-class="opacity-0"
    >
      <div
        v-for="toast in toasts"
        :key="toast.id"
        class="pointer-events-auto flex items-center justify-between p-3.5 rounded-xl shadow-lg border text-sm backdrop-blur-md"
        :class="{
          'bg-white/95 dark:bg-neutral-900/95 border-neutral-200 dark:border-neutral-800 text-neutral-800 dark:text-neutral-200': toast.type === 'info',
          'bg-emerald-50/95 dark:bg-emerald-950/90 border-emerald-200 dark:border-emerald-800 text-emerald-900 dark:text-emerald-200': toast.type === 'success',
          'bg-rose-50/95 dark:bg-rose-950/90 border-rose-200 dark:border-rose-800 text-rose-900 dark:text-rose-200': toast.type === 'error',
          'bg-amber-50/95 dark:bg-amber-950/90 border-amber-200 dark:border-amber-800 text-amber-900 dark:text-amber-200': toast.type === 'warning'
        }"
      >
        <div class="flex items-center gap-2.5">
          <span
            class="w-2 h-2 rounded-full flex-shrink-0"
            :class="{
              'bg-blue-500': toast.type === 'info',
              'bg-emerald-500': toast.type === 'success',
              'bg-rose-500': toast.type === 'error',
              'bg-amber-500': toast.type === 'warning'
            }"
          ></span>
          <span class="font-medium leading-snug">{{ toast.message }}</span>
        </div>
        <button
          @click="emit('close', toast.id)"
          class="ml-3 text-neutral-400 hover:text-neutral-600 dark:hover:text-neutral-200 transition-colors p-1"
        >
          <X class="w-3.5 h-3.5" />
        </button>
      </div>
    </TransitionGroup>
  </div>
</template>
