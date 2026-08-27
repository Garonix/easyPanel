<script setup>
import { ref, onMounted, onUnmounted, nextTick } from 'vue'
import { Terminal } from '@xterm/xterm'
import { FitAddon } from '@xterm/addon-fit'
import '@xterm/xterm/css/xterm.css'
import { 
  Terminal as TerminalIcon, 
  RotateCcw, 
  Maximize2, 
  Minimize2, 
  Trash2,
  Copy,
  Check
} from 'lucide-vue-next'
import { getTerminalWsUrl } from '../api/client'

const emit = defineEmits(['notify'])

const terminalContainerRef = ref(null)
const isConnected = ref(false)
const isFullscreen = ref(false)

let term = null
let fitAddon = null
let socket = null

function initTerminal() {
  if (!terminalContainerRef.value) return

  // Destroy previous if any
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
  })

  // Keyboard data -> WS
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
      const buffer = new Uint8Array(event.data)
      term.write(buffer)
    } else {
      term.write(event.data)
    }
  }

  socket.onclose = () => {
    isConnected.value = false
    term.writeln('\r\n\x1b[33m[Session disconnected]\x1b[0m\r\n')
  }

  socket.onerror = (err) => {
    isConnected.value = false
    console.error('Terminal WebSocket Error:', err)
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

function toggleFullscreen() {
  isFullscreen.value = !isFullscreen.value
  nextTick(() => {
    handleResize()
  })
}

onMounted(() => {
  initTerminal()
  window.addEventListener('resize', handleResize)
})

onUnmounted(() => {
  window.removeEventListener('resize', handleResize)
  if (socket) socket.close()
  if (term) term.dispose()
})
</script>

<template>
  <div 
    class="flex flex-col bg-neutral-950 rounded-xl border border-neutral-800/90 shadow-xl overflow-hidden transition-all duration-200"
    :class="isFullscreen ? 'fixed inset-4 z-50 rounded-2xl' : 'h-[calc(100vh-140px)] min-h-[500px]'"
  >
    <!-- Terminal Header Bar -->
    <div class="px-4 py-2.5 bg-neutral-900 border-b border-neutral-800 flex items-center justify-between select-none">
      
      <!-- Status & Title -->
      <div class="flex items-center gap-3">
        <div class="flex items-center gap-1.5">
          <span class="w-3 h-3 rounded-full bg-rose-500/80"></span>
          <span class="w-3 h-3 rounded-full bg-amber-500/80"></span>
          <span class="w-3 h-3 rounded-full bg-emerald-500/80"></span>
        </div>
        <div class="flex items-center gap-2 font-mono text-xs text-neutral-300">
          <TerminalIcon class="w-3.5 h-3.5 text-emerald-400" />
          <span class="font-bold">宿主机终端 (Host Shell)</span>
          <span 
            class="px-1.5 py-0.2 rounded text-[10px]"
            :class="isConnected ? 'bg-emerald-500/10 text-emerald-400 border border-emerald-500/20' : 'bg-rose-500/10 text-rose-400 border border-rose-500/20'"
          >
            {{ isConnected ? 'CONNECTED' : 'DISCONNECTED' }}
          </span>
        </div>
      </div>

      <!-- Action Tools -->
      <div class="flex items-center gap-1">
        <button
          @click="handleReconnect"
          class="flex items-center gap-1 px-2.5 py-1 rounded text-xs font-mono text-neutral-400 hover:text-white hover:bg-neutral-800 transition-colors btn-interaction"
          title="重新连接终端"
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
          @click="toggleFullscreen"
          class="p-1.5 rounded text-neutral-400 hover:text-white hover:bg-neutral-800 transition-colors btn-interaction"
          :title="isFullscreen ? '退出全屏' : '全屏显示'"
        >
          <Minimize2 v-if="isFullscreen" class="w-3.5 h-3.5" />
          <Maximize2 v-else class="w-3.5 h-3.5" />
        </button>
      </div>
    </div>

    <!-- Terminal Canvas Container -->
    <div 
      ref="terminalContainerRef" 
      class="flex-1 p-3 bg-neutral-950 overflow-hidden"
    ></div>

  </div>
</template>
