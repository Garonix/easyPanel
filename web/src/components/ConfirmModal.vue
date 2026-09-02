<script setup>
import { 
  AlertTriangle, 
  Trash2, 
  Sparkles, 
  Info, 
  RefreshCw, 
  X 
} from 'lucide-vue-next'

const props = defineProps({
  visible: {
    type: Boolean,
    default: false
  },
  title: {
    type: String,
    default: '确认操作'
  },
  description: {
    type: String,
    default: ''
  },
  confirmText: {
    type: String,
    default: '确认'
  },
  cancelText: {
    type: String,
    default: '取消'
  },
  type: {
    type: String,
    default: 'danger' // 'danger' | 'warning' | 'info' | 'primary'
  },
  loading: {
    type: Boolean,
    default: false
  },
  details: {
    type: Array,
    default: () => []
  }
})

const emit = defineEmits(['confirm', 'cancel'])
</script>

<template>
  <Teleport to="body">
    <Transition
      enter-active-class="transition duration-200 ease-out"
      enter-from-class="opacity-0"
      enter-to-class="opacity-100"
      leave-active-class="transition duration-150 ease-in"
      leave-from-class="opacity-100"
      leave-to-class="opacity-0"
    >
      <div 
        v-if="visible"
        class="fixed inset-0 z-50 bg-black/15 dark:bg-black/35 backdrop-blur-md flex items-center justify-center p-4 transition-all"
        @click.self="!loading && emit('cancel')"
      >
        <div class="bg-white dark:bg-neutral-900 border border-neutral-200/80 dark:border-neutral-800 rounded-2xl shadow-2xl max-w-md w-full p-6 space-y-4 animate-in fade-in zoom-in-95 duration-200 font-sans">
          
          <!-- Header with Icon -->
          <div class="flex items-start gap-3">
            <div 
              class="p-2.5 rounded-xl flex-shrink-0"
              :class="{
                'bg-rose-500/10 text-rose-600 dark:text-rose-400': type === 'danger',
                'bg-amber-500/10 text-amber-600 dark:text-amber-400': type === 'warning',
                'bg-blue-500/10 text-blue-600 dark:text-blue-400': type === 'info',
                'bg-indigo-500/10 text-indigo-600 dark:text-indigo-400': type === 'primary'
              }"
            >
              <Trash2 v-if="type === 'danger'" class="w-5 h-5" />
              <AlertTriangle v-else-if="type === 'warning'" class="w-5 h-5" />
              <Sparkles v-else-if="type === 'primary'" class="w-5 h-5" />
              <Info v-else class="w-5 h-5" />
            </div>

            <div class="min-w-0 flex-1">
              <h3 class="text-sm font-bold text-neutral-900 dark:text-white">
                {{ title }}
              </h3>
              <p v-if="description" class="text-xs text-neutral-500 dark:text-neutral-400 mt-1 leading-relaxed">
                {{ description }}
              </p>
            </div>
          </div>

          <!-- Key/Value Details Box (Optional) -->
          <div 
            v-if="details && details.length > 0" 
            class="p-3.5 rounded-xl bg-neutral-50 dark:bg-neutral-950/70 border border-neutral-200/60 dark:border-neutral-800/80 text-xs space-y-2 font-mono"
          >
            <div 
              v-for="(item, idx) in details" 
              :key="idx"
              class="flex items-center justify-between text-neutral-600 dark:text-neutral-400"
            >
              <span class="text-neutral-400 dark:text-neutral-500">{{ item.label }}:</span>
              <span class="font-medium text-neutral-900 dark:text-white truncate max-w-[240px]" :title="item.value">
                {{ item.value }}
              </span>
            </div>
          </div>

          <!-- Buttons -->
          <div class="flex items-center justify-end gap-2 pt-2 font-sans">
            <button
              @click="emit('cancel')"
              :disabled="loading"
              class="px-4 py-2 rounded-xl text-xs font-medium bg-neutral-100 hover:bg-neutral-200 dark:bg-neutral-800 dark:hover:bg-neutral-700 text-neutral-700 dark:text-neutral-300 transition-colors btn-interaction disabled:opacity-50"
            >
              {{ cancelText }}
            </button>
            <button
              @click="emit('confirm')"
              :disabled="loading"
              class="flex items-center gap-1.5 px-4 py-2 rounded-xl text-xs font-medium text-white transition-all btn-interaction disabled:opacity-50 shadow-sm"
              :class="{
                'bg-rose-600 hover:bg-rose-500 shadow-rose-600/30': type === 'danger',
                'bg-amber-600 hover:bg-amber-500 shadow-amber-600/30': type === 'warning',
                'bg-blue-600 hover:bg-blue-500 shadow-blue-600/30': type === 'info',
                'bg-indigo-600 hover:bg-indigo-500 shadow-indigo-600/30': type === 'primary'
              }"
            >
              <RefreshCw v-if="loading" class="w-3.5 h-3.5 animate-spin" />
              <span>{{ loading ? '处理中...' : confirmText }}</span>
            </button>
          </div>

        </div>
      </div>
    </Transition>
  </Teleport>
</template>
