<script setup>
import { ref, watch, onUnmounted, nextTick } from 'vue'
import { Terminal } from '@xterm/xterm'
import { FitAddon } from '@xterm/addon-fit'
import '@xterm/xterm/css/xterm.css'
import { 
  X, 
  Terminal as TerminalIcon, 
  RotateCcw, 
  Maximize2, 
  Minimize2, 
  Trash2,
  Boxes
} from 'lucide-vue-next'
import { getTerminalWsUrl } from '../api/client'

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

const terminalContainerRef = ref(null)
const isConnected = ref(false)
const isFullscreen = ref(false)

let term = null
let fitAddon = null
let socket = null

function initTerminal() {
  if (!terminalContainerRef.value || !props.container?.id) return

  if (term) {
    term.dispose()
    term = null
  }

  term = new Terminal({
    cursorBlink: true,
    fontFamily: 'ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, "Liberation Mono", "Courier New", monospace',
    fontSize: 13,
    lineHeight: 1.25,
    theme: {
      background: '#0a0a0a',
      foreground: '#e5e5e5',
      cursor: '#3b82f6',
      selectionBackground: '#262626',
      black: '#171717',
      red: '#ef4444',
      green: '#10b981',
      yellow: '#f59e0b',
      blue: '#3b82f6',
      magenta: '#d946ef',
      cyan: '#06b6d4',
      white: '#f5f5f5',
    },
    convertEol: true,
  })

  fitAddon = new FitAddon()
  term.loadAddon(fitAddon)
  term.open(terminalContainerRef.value)

  nextTick(() => {
    fitAddon.fit()
    connectWebSocket()
  })

  term.onData((data) => {
    if (socket && socket.readyState === WebSocket.OPEN) {
      socket.send(data)
    }
  })
}

function connectWebSocket() {
  if (!props.container?.id) return
  if (socket) {
    socket.close()
    socket = null
  }

  const url = getTerminalWsUrl('container', props.container.id)
  socket = new WebSocket(url)
  socket.binaryType = 'arraybuffer'

  socket.onopen = () => {
    isConnected.value = true
    term.focus()
    sendResize()
  }

  socket.onmessage = (event) => {
    if (event.data instanceof ArrayBuffer) {
      const buffer = new Uint8Array(event.data)
      term.write(buffer)
    } else {
      term.write(event.data)
    }
  }

  socket.onclose = () => {
    isConnected.value = false
    term.writeln('\r\n\x1b[33m[Container Shell session disconnected]\x1b[0m\r\n')
  }

  socket.onerror = (err) => {
    isConnected.value = false
  }
}

function sendResize() {
  if (!term || !fitAddon || !socket || socket.readyState !== WebSocket.OPEN) return
  fitAddon.fit()
  const dims = {
    type: 'resize',
    cols: term.cols,
    rows: term.rows,
  }
  socket.send(JSON.stringify(dims))
}

function handleReconnect() {
  if (term) term.clear()
  connectWebSocket()
}

function handleClear() {
  if (term) term.clear()
}

function handleResize() {
  if (fitAddon) {
    fitAddon.fit()
    sendResize()
  }
}

watch(() => props.isOpen, (val) => {
  if (val && props.container) {
    nextTick(() => {
      initTerminal()
    })
  } else {
    if (socket) socket.close()
    if (term) term.dispose()
    term = null
    socket = null
  }
})

onUnmounted(() => {
  if (socket) socket.close()
  if (term) term.dispose()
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

    <!-- Slide Drawer / Modal -->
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
        class="fixed inset-y-0 right-0 z-50 w-full max-w-4xl bg-neutral-950 text-neutral-100 shadow-2xl border-l border-neutral-800 flex flex-col"
        :class="{ '!inset-4 !max-w-none !w-auto rounded-2xl border': isFullscreen }"
      >
        <!-- Header -->
        <div class="flex items-center justify-between px-5 py-3.5 border-b border-neutral-800 bg-neutral-900/90">
          <div class="flex items-center gap-2.5 min-w-0">
            <Boxes class="w-4 h-4 text-blue-400 flex-shrink-0" />
            <div class="truncate">
              <div class="flex items-center gap-2">
                <h3 class="text-sm font-bold truncate text-white">
                  容器终端 · {{ container?.displayName }}
                </h3>
                <span 
                  class="px-1.5 py-0.2 rounded text-[10px] font-mono"
                  :class="isConnected ? 'bg-emerald-500/10 text-emerald-400 border border-emerald-500/20' : 'bg-rose-500/10 text-rose-400 border border-rose-500/20'"
                >
                  {{ isConnected ? 'CONNECTED' : 'DISCONNECTED' }}
                </span>
              </div>
              <p class="text-[11px] font-mono text-neutral-400 truncate">
                {{ container?.image }} · {{ container?.shortId }}
              </p>
            </div>
          </div>

          <div class="flex items-center gap-1.5">
            <button
              @click="handleReconnect"
              class="flex items-center gap-1 px-2.5 py-1 rounded text-xs font-mono text-neutral-400 hover:text-white hover:bg-neutral-800 transition-colors btn-interaction"
              title="重新连接"
            >
              <RotateCcw class="w-3 h-3" />
              <span>重连</span>
            </button>

            <button
              @click="handleClear"
              class="p-1.5 rounded text-neutral-400 hover:text-white hover:bg-neutral-800 transition-colors btn-interaction"
              title="清屏"
            >
              <Trash2 class="w-3.5 h-3.5" />
            </button>

            <button
              @click="isFullscreen = !isFullscreen; nextTick(handleResize)"
              class="p-1.5 rounded text-neutral-400 hover:text-white hover:bg-neutral-800 transition-colors btn-interaction"
              :title="isFullscreen ? '退出全屏' : '全屏'"
            >
              <Minimize2 v-if="isFullscreen" class="w-3.5 h-3.5" />
              <Maximize2 v-else class="w-3.5 h-3.5" />
            </button>

            <button
              @click="emit('close')"
              class="p-1.5 rounded text-neutral-400 hover:text-white hover:bg-neutral-800 transition-colors ml-2"
            >
              <X class="w-5 h-5" />
            </button>
          </div>
        </div>

        <!-- Terminal Body -->
        <div 
          ref="terminalContainerRef"
          class="flex-1 p-3 bg-neutral-950 overflow-hidden"
        ></div>

        <!-- Footer -->
        <div class="px-4 py-2 bg-neutral-900 border-t border-neutral-800 text-[11px] font-mono text-neutral-400 flex items-center justify-between">
          <span>终端环境: sh / bash · 交互模式</span>
          <span>按 ESC 或点击右上角关闭</span>
        </div>
      </aside>
    </Transition>
  </div>
</template>
