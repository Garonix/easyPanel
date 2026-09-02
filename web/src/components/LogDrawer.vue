<script setup>
import { ref, watch, onUnmounted, nextTick } from 'vue'
import { 
  X, 
  Terminal, 
  Play, 
  Square, 
  RotateCcw, 
  Copy, 
  Check, 
  ArrowDown, 
  Search,
  Trash2
} from 'lucide-vue-next'
import { streamContainerLogs, fetchContainerLogs } from '../api/client'

const props = defineProps({
  container: {
    type: Object,
    default: null
  },
  isOpen: {
    type: Boolean,
    default: false
  }
})

const emit = defineEmits(['close', 'notify'])

const logs = ref([])
const searchQuery = ref('')
const isStreaming = ref(true)
const autoScroll = ref(true)
const copied = ref(false)
const logContainerRef = ref(null)

let cleanupStream = null

function startStream() {
  if (!props.container?.id) return
  stopStream()
  logs.value = []

  if (isStreaming.value) {
    cleanupStream = streamContainerLogs(
      props.container.id,
      200,
      (line) => {
        logs.value.push(line)
        if (logs.value.length > 2000) {
          logs.value.shift()
        }
        if (autoScroll.value) {
          scrollToBottom()
        }
      },
      (err) => {
        console.error('Log stream error', err)
      }
    )
  } else {
    // Snapshot
    fetchContainerLogs(props.container.id, 200)
      .then(res => {
        logs.value = res.lines || []
        if (autoScroll.value) scrollToBottom()
      })
      .catch(err => {
        emit('notify', { message: '获取日志失败: ' + err.message, type: 'error' })
      })
  }
}

function stopStream() {
  if (cleanupStream) {
    cleanupStream()
    cleanupStream = null
  }
}

function scrollToBottom() {
  nextTick(() => {
    if (logContainerRef.value) {
      logContainerRef.value.scrollTop = logContainerRef.value.scrollHeight
    }
  })
}

function toggleStream() {
  isStreaming.value = !isStreaming.value
  startStream()
}

function clearLogs() {
  logs.value = []
}

async function copyAllLogs() {
  const text = logs.value.join('\n')
  try {
    await navigator.clipboard.writeText(text)
    copied.value = true
    setTimeout(() => copied.value = false, 2000)
  } catch (e) {
    emit('notify', { message: '复制失败', type: 'error' })
  }
}

watch(() => props.isOpen, (val) => {
  if (val && props.container) {
    startStream()
  } else {
    stopStream()
  }
})

watch(() => props.container?.id, () => {
  if (props.isOpen) {
    startStream()
  }
})

onUnmounted(() => {
  stopStream()
})
</script>

<template>
  <div>
    <!-- Backdrop -->
    <Transition
      enter-active-class="transition-opacity ease-linear duration-200"
      enter-from-class="opacity-0"
      enter-to-class="opacity-100"
      leave-active-class="transition-opacity ease-linear duration-150"
      leave-from-class="opacity-100"
      leave-to-class="opacity-0"
    >
      <div 
        v-if="isOpen" 
        @click="emit('close')" 
        class="fixed inset-0 bg-black/15 dark:bg-black/35 backdrop-blur-md transition-all z-50"
      ></div>
    </Transition>

    <!-- Slide-over Drawer -->
    <Transition
      enter-active-class="transform transition ease-in-out duration-200"
      enter-from-class="translate-x-full"
      enter-to-class="translate-x-0"
      leave-active-class="transform transition ease-in-out duration-150"
      leave-from-class="translate-x-0"
      leave-to-class="translate-x-full"
    >
      <aside 
        v-if="isOpen"
        class="fixed inset-y-0 right-0 z-50 w-full max-w-3xl bg-neutral-950 text-neutral-100 shadow-2xl border-l border-neutral-800 flex flex-col"
      >
        <!-- Header -->
        <div class="flex items-center justify-between px-5 py-3.5 border-b border-neutral-800 bg-neutral-900/90">
          <div class="flex items-center gap-2.5 min-w-0">
            <Terminal class="w-4 h-4 text-emerald-400 flex-shrink-0" />
            <div class="truncate">
              <h3 class="text-sm font-bold truncate text-white">
                {{ container?.displayName || 'Container Logs' }}
              </h3>
              <p class="text-[11px] font-mono text-neutral-400 truncate">
                {{ container?.image }} · {{ container?.shortId }}
              </p>
            </div>
          </div>

          <div class="flex items-center gap-2">
            <!-- Stream Toggle -->
            <button
              @click="toggleStream"
              class="flex items-center gap-1 px-2.5 py-1 rounded text-xs font-mono font-medium transition-colors"
              :class="isStreaming ? 'bg-emerald-500/20 text-emerald-400 border border-emerald-500/30' : 'bg-neutral-800 text-neutral-400'"
              :title="isStreaming ? '点击暂停实时推流' : '点击开启实时推流'"
            >
              <span class="w-1.5 h-1.5 rounded-full" :class="isStreaming ? 'bg-emerald-400 animate-pulse' : 'bg-neutral-500'"></span>
              <span>{{ isStreaming ? 'STREAMING' : 'PAUSED' }}</span>
            </button>

            <!-- Auto Scroll -->
            <button
              @click="autoScroll = !autoScroll"
              class="p-1.5 rounded text-neutral-400 hover:text-white hover:bg-neutral-800 transition-colors"
              :class="{ 'text-emerald-400': autoScroll }"
              title="自动滚屏到底部"
            >
              <ArrowDown class="w-4 h-4" />
            </button>

            <!-- Copy -->
            <button
              @click="copyAllLogs"
              class="p-1.5 rounded text-neutral-400 hover:text-white hover:bg-neutral-800 transition-colors"
              title="复制全部日志"
            >
              <Check v-if="copied" class="w-4 h-4 text-emerald-400" />
              <Copy v-else class="w-4 h-4" />
            </button>

            <!-- Clear -->
            <button
              @click="clearLogs"
              class="p-1.5 rounded text-neutral-400 hover:text-white hover:bg-neutral-800 transition-colors"
              title="清屏"
            >
              <Trash2 class="w-4 h-4" />
            </button>

            <!-- Close -->
            <button
              @click="emit('close')"
              class="p-1.5 rounded text-neutral-400 hover:text-white hover:bg-neutral-800 transition-colors ml-2"
            >
              <X class="w-5 h-5" />
            </button>
          </div>
        </div>

        <!-- Terminal Log Viewer -->
        <div 
          ref="logContainerRef"
          class="flex-1 p-4 overflow-y-auto font-mono text-xs leading-relaxed space-y-1 bg-neutral-950 selection:bg-neutral-800 selection:text-white"
        >
          <div v-if="logs.length === 0" class="text-neutral-500 italic py-10 text-center">
            暂无日志输出或容器尚未产生新日志...
          </div>
          <div 
            v-for="(line, idx) in logs" 
            :key="idx"
            class="break-all whitespace-pre-wrap hover:bg-neutral-900/50 px-1 rounded transition-colors text-neutral-300"
          >
            {{ line }}
          </div>
        </div>

        <!-- Footer status -->
        <div class="px-4 py-2 bg-neutral-900 border-t border-neutral-800 text-[11px] font-mono text-neutral-400 flex items-center justify-between">
          <span>日志行数: {{ logs.length }}</span>
          <span>按 ESC 或点击遮罩关闭</span>
        </div>
      </aside>
    </Transition>
  </div>
</template>
