<script setup>
import { ref, onMounted, onUnmounted } from 'vue'
import { Terminal as TerminalIcon } from 'lucide-vue-next'
import Navbar from './components/Navbar.vue'
import Dashboard from './components/Dashboard.vue'
import ProcessNetworkView from './components/ProcessNetworkView.vue'
import DockerView from './components/DockerView.vue'
import TerminalSidebar from './components/TerminalSidebar.vue'
import LogDrawer from './components/LogDrawer.vue'
import ExecModal from './components/ExecModal.vue'
import Toast from './components/Toast.vue'
import { listenSystemStream, fetchOverview } from './api/client'

// Tabs: 3 core tabs
const currentTab = ref('dashboard')

// Left Sidebar Terminal State
const isTerminalOpen = ref(false)

function initTerminalState() {
  const saved = localStorage.getItem('finalpanel_terminal_open')
  if (saved !== null) {
    isTerminalOpen.value = saved === 'true'
  }
}

function toggleTerminal() {
  isTerminalOpen.value = !isTerminalOpen.value
  localStorage.setItem('finalpanel_terminal_open', String(isTerminalOpen.value))
}

// Dark Mode
const isDarkMode = ref(true)

function initTheme() {
  const saved = localStorage.getItem('finalpanel_theme')
  if (saved) {
    isDarkMode.value = saved === 'dark'
  } else {
    isDarkMode.value = window.matchMedia('(prefers-color-scheme: dark)').matches
  }
  applyTheme()
}

function toggleTheme() {
  isDarkMode.value = !isDarkMode.value
  localStorage.setItem('finalpanel_theme', isDarkMode.value ? 'dark' : 'light')
  applyTheme()
}

function applyTheme() {
  if (isDarkMode.value) {
    document.documentElement.classList.add('dark')
  } else {
    document.documentElement.classList.remove('dark')
  }
}

// System live streaming data
const systemData = ref(null)
const isConnected = ref(true)
let cleanupStream = null

// Toasts
const toasts = ref([])
let toastSeq = 0

function showNotification({ message, type = 'info' }) {
  const id = ++toastSeq
  toasts.value.push({ id, message, type })
  setTimeout(() => {
    removeToast(id)
  }, 3500)
}

function removeToast(id) {
  toasts.value = toasts.value.filter(t => t.id !== id)
}

// Logs Drawer
const isLogOpen = ref(false)
const selectedContainerForLogs = ref(null)

function openLogs(container) {
  selectedContainerForLogs.value = container
  isLogOpen.value = true
}

function closeLogs() {
  isLogOpen.value = false
}

// Exec Shell Modal
const isExecOpen = ref(false)
const selectedContainerForExec = ref(null)

function openExec(container) {
  selectedContainerForExec.value = container
  isExecOpen.value = true
}

function closeExec() {
  isExecOpen.value = false
}

// Global Hotkeys
function handleKeydown(e) {
  // If user is typing in an input or inside modal, ignore
  if (['INPUT', 'TEXTAREA'].includes(document.activeElement?.tagName) || isExecOpen.value) return

  if (e.key === '1') currentTab.value = 'dashboard'
  if (e.key === '2') currentTab.value = 'process-network'
  if (e.key === '3') currentTab.value = 'docker'
  if (e.key === '`' || e.key === '~') {
    e.preventDefault()
    toggleTerminal()
  }
}

onMounted(() => {
  initTheme()
  initTerminalState()
  window.addEventListener('keydown', handleKeydown)

  // Start live system stream
  cleanupStream = listenSystemStream(
    (data) => {
      systemData.value = data
      isConnected.value = true
    },
    (err) => {
      isConnected.value = false
    }
  )

  // Initial fetch fallback
  fetchOverview().then(data => {
    if (!systemData.value) systemData.value = data
  }).catch(() => {})
})

onUnmounted(() => {
  if (cleanupStream) cleanupStream()
  window.removeEventListener('keydown', handleKeydown)
})
</script>

<template>
  <!-- Full Screen Left-Right Split Container -->
  <div class="h-screen w-screen overflow-hidden flex flex-row bg-neutral-50 dark:bg-neutral-950 text-neutral-900 dark:text-neutral-100 font-sans transition-colors duration-200">
    
    <!-- LEFT PANE: Full-Height Terminal Sidebar -->
    <Transition
      enter-active-class="transition-all duration-300 ease-out transform"
      enter-from-class="-translate-x-full opacity-0"
      enter-to-class="translate-x-0 opacity-100"
      leave-active-class="transition-all duration-200 ease-in transform"
      leave-from-class="translate-x-0 opacity-100"
      leave-to-class="-translate-x-full opacity-0"
    >
      <TerminalSidebar 
        v-if="isTerminalOpen"
        v-model:isOpen="isTerminalOpen"
        @notify="showNotification"
      />
    </Transition>

    <!-- Floating Dock Button to open Terminal when closed -->
    <Transition
      enter-active-class="transition-all duration-200 ease-out transform"
      enter-from-class="-translate-x-full opacity-0"
      enter-to-class="translate-x-0 opacity-100"
      leave-active-class="transition-all duration-150 ease-in transform"
      leave-from-class="translate-x-0 opacity-100"
      leave-to-class="-translate-x-full opacity-0"
    >
      <button 
        v-if="!isTerminalOpen"
        @click="toggleTerminal"
        class="fixed left-0 top-1/2 -translate-y-1/2 z-40 flex items-center justify-center p-2.5 bg-neutral-900/90 hover:bg-neutral-900 text-white dark:bg-neutral-100/90 dark:hover:bg-neutral-100 dark:text-neutral-950 rounded-r-xl shadow-lg border border-l-0 border-neutral-700/50 dark:border-neutral-300/50 transition-all hover:pl-3.5 group"
        title="展开网页终端 · 快捷键: ` 或 ~"
      >
        <TerminalIcon class="w-4 h-4 text-emerald-400 dark:text-emerald-600 transition-transform group-hover:scale-115" />
      </button>
    </Transition>

    <!-- RIGHT PANE: Entire Panel Interface (Navbar + Scrollable Main Content + Footer) -->
    <div class="flex-1 flex flex-col h-full overflow-hidden min-w-0">
      
      <!-- Navbar at the top of the right pane -->
      <Navbar 
        v-model:currentTab="currentTab"
        :systemData="systemData"
        :isDarkMode="isDarkMode"
        :isConnected="isConnected"
        @toggleTheme="toggleTheme"
      />

      <!-- Scrollable Main Content Area -->
      <main class="flex-1 overflow-y-auto px-4 sm:px-6 lg:px-8 py-6">
        <div class="max-w-7xl mx-auto w-full">
          <!-- Tab Content Transition -->
          <Transition
            mode="out-in"
            enter-active-class="transition-opacity duration-150 ease-out"
            enter-from-class="opacity-0"
            enter-to-class="opacity-100"
            leave-active-class="transition-opacity duration-100 ease-in"
            leave-from-class="opacity-100"
            leave-to-class="opacity-0"
          >
            <Dashboard 
              v-if="currentTab === 'dashboard'" 
              :data="systemData"
              @notify="showNotification"
            />

            <ProcessNetworkView 
              v-else-if="currentTab === 'process-network'" 
              @notify="showNotification"
            />

            <DockerView 
              v-else-if="currentTab === 'docker'" 
              @notify="showNotification"
              @viewLogs="openLogs"
              @viewExec="openExec"
            />
          </Transition>
        </div>
      </main>

      <!-- Footer at the bottom of the right pane -->
      <footer class="border-t border-neutral-200 dark:border-neutral-800/80 py-3.5 text-center text-xs text-neutral-400 font-mono flex-shrink-0 bg-white/50 dark:bg-neutral-950/50">
        <div class="max-w-7xl mx-auto px-4 flex flex-col sm:flex-row items-center justify-between gap-2">
          <span>FinalPanel · 极简轻量本地运维面板</span>
          <span class="text-[11px] text-neutral-400">快捷键: 1 概览 · 2 进程与端口 · 3 Docker · ` 展开收起终端</span>
        </div>
      </footer>

    </div>

    <!-- Global Floating Drawers & Modals -->
    <LogDrawer 
      :isOpen="isLogOpen"
      :container="selectedContainerForLogs"
      @close="closeLogs"
      @notify="showNotification"
    />

    <ExecModal 
      :isOpen="isExecOpen"
      :container="selectedContainerForExec"
      @close="closeExec"
      @notify="showNotification"
    />

    <Toast :toasts="toasts" @close="removeToast" />

  </div>
</template>
