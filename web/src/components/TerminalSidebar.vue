<script setup>
import { ref, watch, onMounted, onUnmounted, nextTick } from 'vue'
import { Terminal } from '@xterm/xterm'
import { FitAddon } from '@xterm/addon-fit'
import '@xterm/xterm/css/xterm.css'
import { 
  Terminal as TerminalIcon, 
  RotateCcw, 
  Maximize2, 
  Minimize2, 
  Trash2,
  ChevronLeft,
  Columns,
  X
} from 'lucide-vue-next'
import { getTerminalWsUrl } from '../api/client'

const props = defineProps({
  isOpen: {
    type: Boolean,
    default: true
  }
})

const emit = defineEmits(['update:isOpen', 'notify'])

const terminalContainerRef = ref(null)
const isConnected = ref(false)
const widthMode = ref('normal') // 'normal' (440px) | 'wide' (640px) | 'fullscreen'

let term = null
let fitAddon = null
let socket = null

function initTerminal() {
  if (!terminalContainerRef.value) return

  if (term) {
    term.dispose()
    term = null
  }

  term = new Terminal({
    cursorBlink: true,
    fontFamily: 'ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, "Liberation Mono", "Courier New", monospace',
    fontSize: 12.5,
    lineHeight: 1.25,
    theme: {
      background: '#0a0a0a',
      foreground: '#e5e5e5',
      cursor: '#10b981',
      selectionBackground: '#262626',
      black: '#171717',
      red: '#ef4444',
      green: '#10b981',
      yellow: '#f59e0b',
      blue: '#3b82f6',
      magenta: '#d946ef',
      cyan: '#06b6d4',
      white: '#f5f5f5',
      brightBlack: '#525252',
      brightRed: '#f87171',
      brightGreen: '#34d399',
      brightYellow: '#fbbf24',
      brightBlue: '#60a5fa',
      brightMagenta: '#e879f9',
      brightCyan: '#22d3ee',
      brightWhite: '#ffffff',
    },
    convertEol: true,
  })

  fitAddon = new FitAddon()
  term.loadAddon(fitAddon)
  term.open(terminalContainerRef.value)

  nextTick(() => {
    fitAddon.fit()
    connectWebSocket()
    // Trigger another fit after slide-in transition finishes
    setTimeout(() => {
      if (fitAddon) {
        fitAddon.fit()
        sendResize()
      }
    }, 320)
  })

  term.onData((data) => {
    if (socket && socket.readyState === WebSocket.OPEN) {
      socket.send(data)
    }
  })
}

function connectWebSocket() {
  if (socket) {
    socket.close()
    socket = null
  }

  const url = getTerminalWsUrl('host')
  socket = new WebSocket(url)
  socket.binaryType = 'arraybuffer'

  socket.onopen = () => {
    isConnected.value = true
    term.focus()
    sendResize()
  }

  socket.onmessage = (event) => {
    if (event.data instanceof ArrayBuffer) {
      const decoder = new TextDecoder()
      const text = decoder.decode(event.data)
      term.write(text)
    } else if (typeof event.data === 'string') {
      term.write(event.data)
    }
  }

  socket.onclose = () => {
    isConnected.value = false
    term.writeln('\r\n\x1b[33m[Host Terminal session disconnected]\x1b[0m\r\n')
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

function toggleWidth() {
  if (widthMode.value === 'normal') {
    widthMode.value = 'wide'
  } else if (widthMode.value === 'wide') {
    widthMode.value = 'fullscreen'
  } else {
    widthMode.value = 'normal'
  }
  nextTick(() => {
    setTimeout(() => {
      if (fitAddon) {
        fitAddon.fit()
        sendResize()
      }
    }, 200)
  })
}

function handleClose() {
  emit('update:isOpen', false)
}

function handleResizeEvent() {
  if (fitAddon) {
    fitAddon.fit()
    sendResize()
  }
}

onMounted(() => {
  initTerminal()
  window.addEventListener('resize', handleResizeEvent)
})

onUnmounted(() => {
  if (socket) socket.close()
  if (term) term.dispose()
  window.removeEventListener('resize', handleResizeEvent)
})
</script>

<template>
  <aside 
    class="h-full flex-shrink-0 border-r border-neutral-800 bg-neutral-950 text-neutral-100 flex flex-col transition-all duration-300 ease-in-out z-30 shadow-2xl"
    :class="{
      'w-[440px]': widthMode === 'normal',
      'w-[640px]': widthMode === 'wide',
      'fixed inset-0 w-full h-full': widthMode === 'fullscreen'
    }"
  >
    <!-- Sidebar Header (Aligned with h-16 Navbar height) -->
    <div class="h-16 flex items-center justify-between px-4 border-b border-neutral-800 bg-neutral-900/90 select-none flex-shrink-0">
      <div class="flex items-center gap-2">
        <TerminalIcon class="w-4 h-4 text-emerald-400" />
        <span class="text-xs font-bold font-mono text-white tracking-wide">主机终端</span>
        <span 
          class="w-2 h-2 rounded-full"
          :class="isConnected ? 'bg-emerald-500 shadow-sm shadow-emerald-500/50' : 'bg-rose-500'"
          :title="isConnected ? '已连接' : '已断开'"
        ></span>
      </div>

      <div class="flex items-center gap-1">
        <!-- Width toggle -->
        <button
          @click="toggleWidth"
          class="p-1.5 rounded text-neutral-400 hover:text-white hover:bg-neutral-800 transition-colors btn-interaction"
          :title="widthMode === 'normal' ? '展开为加宽宽度' : widthMode === 'wide' ? '切换为全屏' : '恢复默认宽度'"
        >
          <component :is="widthMode === 'fullscreen' ? Minimize2 : Columns" class="w-3.5 h-3.5" />
        </button>

        <!-- Clear -->
        <button
          @click="handleClear"
          class="p-1.5 rounded text-neutral-400 hover:text-white hover:bg-neutral-800 transition-colors btn-interaction"
          title="清屏"
        >
          <Trash2 class="w-3.5 h-3.5" />
        </button>

        <!-- Reconnect -->
        <button
          @click="handleReconnect"
          class="p-1.5 rounded text-neutral-400 hover:text-white hover:bg-neutral-800 transition-colors btn-interaction"
          title="重新连接"
        >
          <RotateCcw class="w-3.5 h-3.5" />
        </button>

        <!-- Collapse / Close -->
        <button
          @click="handleClose"
          class="p-1.5 rounded text-neutral-400 hover:text-white hover:bg-neutral-800 transition-colors btn-interaction ml-1"
          title="收起终端边栏"
        >
          <ChevronLeft class="w-4 h-4" />
        </button>
      </div>
    </div>

    <!-- Terminal Canvas Container -->
    <div 
      ref="terminalContainerRef" 
      class="flex-1 w-full h-full p-2.5 bg-[#0a0a0a] overflow-hidden"
    ></div>

    <!-- Sidebar Footer Ribbon -->
    <div class="h-10 px-3.5 bg-neutral-900/60 border-t border-neutral-850 text-[10px] font-mono text-neutral-400 flex items-center justify-between select-none flex-shrink-0">
      <span>bash · PTY</span>
      <span>快捷键: Ctrl+C · 拖拽选区</span>
    </div>
  </aside>
</template>

<style>
.xterm .xterm-viewport {
  overflow-y: auto !important;
}
</style>
