<script setup>
import { ref, computed, onMounted, onUnmounted } from 'vue'
import { 
  Activity, 
  Cpu, 
  Network, 
  ListTree, 
  Boxes, 
  Sun, 
  Moon, 
  Radio, 
  Server,
  LayoutGrid,
  ChevronDown,
  ExternalLink,
  Plus,
  Settings,
  Folder,
  Package,
  LogOut,
  ShieldCheck,
  Terminal,
  Check
} from 'lucide-vue-next'
import SettingsModal from './SettingsModal.vue'

const props = defineProps({
  currentTab: {
    type: String,
    default: 'dashboard'
  },
  systemData: {
    type: Object,
    default: null
  },
  isDarkMode: {
    type: Boolean,
    default: true
  },
  isConnected: {
    type: Boolean,
    default: true
  },
  authStatus: {
    type: Object,
    default: () => ({ enabled: false, authenticated: true, username: 'admin' })
  },
  isTerminalOpen: {
    type: Boolean,
    default: false
  }
})

const emit = defineEmits(['update:currentTab', 'toggleTheme', 'notify', 'logout', 'toggleTerminal'])
const isSettingsOpen = ref(false)

const tabs = [
  { id: 'dashboard', label: '硬件概览', icon: Activity },
  { id: 'process-network', label: '进程与端口', icon: ListTree },
  { id: 'docker', label: 'Docker 栈', icon: Boxes },
  { id: 'devenv', label: '环境与包体', icon: Package },
  { id: 'files', label: '文件管理', icon: Folder },
  { id: 'matrix', label: '服务器矩阵', icon: LayoutGrid },
]

const activeTab = computed(() => {
  return tabs.find(t => t.id === props.currentTab) || tabs[0]
})

const hostDisplay = computed(() => {
  if (!props.systemData?.host) return '连接中...'
  return props.systemData.host.hostname || 'localhost'
})

// Responsive Tab Collapsing logic
const navbarRef = ref(null)
const containerWidth = ref(typeof window !== 'undefined' ? window.innerWidth : 1200)
const windowWidth = ref(typeof window !== 'undefined' ? window.innerWidth : 1200)
const isTabDropdownOpen = ref(false)
let resizeObserver = null

const isTabsCollapsed = computed(() => {
  if (props.isTerminalOpen) return true
  return containerWidth.value < 1080 || windowWidth.value < 1080
})

function handleSelectTab(tabId) {
  isTabDropdownOpen.value = false
  emit('update:currentTab', tabId)
}

function handleResize() {
  windowWidth.value = window.innerWidth
  if (navbarRef.value) {
    containerWidth.value = navbarRef.value.clientWidth || window.innerWidth
  }
}

// Matrix Servers list for dropdown
const STORAGE_KEY = 'easypanel_matrix_servers'
const OLD_STORAGE_KEY = 'finalpanel_matrix_servers'
const matrixServers = ref([])
const isDropdownOpen = ref(false)
let dropdownTimer = null

function loadMatrixServers() {
  try {
    const raw = localStorage.getItem(STORAGE_KEY) || localStorage.getItem(OLD_STORAGE_KEY)
    if (raw) {
      const parsed = JSON.parse(raw)
      if (Array.isArray(parsed)) {
        matrixServers.value = parsed
        return
      }
    }
  } catch (e) {}
  matrixServers.value = []
}

function handleMouseEnter() {
  if (dropdownTimer) {
    clearTimeout(dropdownTimer)
    dropdownTimer = null
  }
  loadMatrixServers()
  if (matrixServers.value.length > 1) {
    isDropdownOpen.value = true
  }
}

function handleMouseLeave() {
  dropdownTimer = setTimeout(() => {
    isDropdownOpen.value = false
  }, 150)
}

function toggleDropdown() {
  loadMatrixServers()
  if (matrixServers.value.length > 1) {
    isDropdownOpen.value = !isDropdownOpen.value
  }
}

function handleSelectServer(server) {
  isDropdownOpen.value = false
  if (server.url) {
    window.open(server.url, '_blank', 'noopener,noreferrer')
  }
}

function handleClickOutside(e) {
  if (!e.target.closest('#server-dropdown-container')) {
    isDropdownOpen.value = false
  }
  if (!e.target.closest('#tab-dropdown-container')) {
    isTabDropdownOpen.value = false
  }
}

onMounted(() => {
  loadMatrixServers()
  handleResize()
  if (navbarRef.value && typeof ResizeObserver !== 'undefined') {
    resizeObserver = new ResizeObserver((entries) => {
      for (const entry of entries) {
        containerWidth.value = entry.contentRect.width
      }
    })
    resizeObserver.observe(navbarRef.value)
  }
  window.addEventListener('resize', handleResize)
  window.addEventListener('easypanel_servers_updated', loadMatrixServers)
  window.addEventListener('finalpanel_servers_updated', loadMatrixServers)
  window.addEventListener('storage', loadMatrixServers)
  window.addEventListener('click', handleClickOutside)
})

onUnmounted(() => {
  if (dropdownTimer) clearTimeout(dropdownTimer)
  if (resizeObserver) {
    resizeObserver.disconnect()
    resizeObserver = null
  }
  window.removeEventListener('resize', handleResize)
  window.removeEventListener('easypanel_servers_updated', loadMatrixServers)
  window.removeEventListener('finalpanel_servers_updated', loadMatrixServers)
  window.removeEventListener('storage', loadMatrixServers)
  window.removeEventListener('click', handleClickOutside)
})
</script>

<template>
  <header ref="navbarRef" class="sticky top-0 z-40 w-full border-b border-neutral-200/80 dark:border-neutral-800/80 bg-white/80 dark:bg-neutral-950/80 backdrop-blur-md transition-colors duration-200 font-sans">
    <div class="max-w-7xl mx-auto px-4 sm:px-6 lg:px-8 h-16 flex items-center justify-between gap-4">
      
      <!-- Brand & Status & Tabs -->
      <div class="flex items-center gap-3 sm:gap-5 min-w-0">
        <!-- Brand & Status (Desktop only, hidden on mobile) -->
        <div class="hidden md:flex items-center gap-2.5 flex-shrink-0">
          <div class="w-8 h-8 rounded-lg bg-neutral-900 dark:bg-neutral-100 flex items-center justify-center text-white dark:text-neutral-950 shadow-sm transition-transform active:scale-95">
            <Server class="w-4 h-4" />
          </div>
          <div>
            <div class="flex items-center gap-2">
              <span class="font-bold text-base tracking-tight text-neutral-900 dark:text-white">EasyPanel</span>
              <span 
                class="inline-flex items-center px-1.5 py-0.5 rounded text-[10px] font-mono font-semibold"
                :class="isConnected ? 'bg-emerald-500/10 text-emerald-600 dark:text-emerald-400 border border-emerald-500/20' : 'bg-rose-500/10 text-rose-600 dark:text-rose-400 border border-rose-500/20'"
              >
                <span class="w-1.5 h-1.5 rounded-full mr-1" :class="isConnected ? 'bg-emerald-500 animate-pulse' : 'bg-rose-500'"></span>
                {{ isConnected ? 'LIVE' : 'OFFLINE' }}
              </span>
            </div>
          </div>
        </div>

        <!-- Navigation Tabs: Animated Collapse / Expand Transition -->
        <Transition
          mode="out-in"
          enter-active-class="transition-all duration-200 ease-out origin-left"
          enter-from-class="opacity-0 scale-95 -translate-x-1"
          enter-to-class="opacity-100 scale-100 translate-x-0"
          leave-active-class="transition-all duration-150 ease-in origin-left"
          leave-from-class="opacity-100 scale-100 translate-x-0"
          leave-to-class="opacity-0 scale-95 -translate-x-1"
        >
          <!-- Collapsed Tab Selector -->
          <div 
            v-if="isTabsCollapsed" 
            key="collapsed"
            id="tab-dropdown-container" 
            class="relative flex items-center flex-shrink-0"
          >
            <button
              @click.stop="isTabDropdownOpen = !isTabDropdownOpen"
              class="flex items-center gap-2 px-3 py-1.5 rounded-xl bg-neutral-100 dark:bg-neutral-900 text-neutral-800 dark:text-neutral-200 border border-neutral-200/80 dark:border-neutral-800/80 hover:border-neutral-300 dark:hover:border-neutral-700 hover:text-neutral-900 dark:hover:text-white transition-all cursor-pointer select-none text-xs font-medium shadow-sm active:scale-95"
              title="切换功能模块"
            >
              <component :is="activeTab.icon" class="w-3.5 h-3.5 text-indigo-500 flex-shrink-0" />
              <span class="font-semibold">{{ activeTab.label }}</span>
              <ChevronDown 
                class="w-3 h-3 text-neutral-400 transition-transform duration-200" 
                :class="{ 'rotate-180': isTabDropdownOpen }" 
              />
            </button>

            <!-- Dropdown Popover -->
            <Transition
              enter-active-class="transition duration-150 ease-out origin-top-left"
              enter-from-class="opacity-0 scale-95 -translate-y-1.5"
              enter-to-class="opacity-100 scale-100 translate-y-0"
              leave-active-class="transition duration-100 ease-in origin-top-left"
              leave-from-class="opacity-100 scale-100 translate-y-0"
              leave-to-class="opacity-0 scale-95 -translate-y-1.5"
            >
              <div 
                v-if="isTabDropdownOpen" 
                class="absolute left-0 top-full mt-1.5 w-44 card-base bg-white dark:bg-neutral-900 p-1.5 shadow-xl border border-neutral-200 dark:border-neutral-800 rounded-xl z-50 font-sans text-xs space-y-0.5"
              >
                <button
                  v-for="tab in tabs"
                  :key="tab.id"
                  @click="handleSelectTab(tab.id)"
                  class="w-full flex items-center justify-between px-2.5 py-1.5 rounded-lg transition-colors text-left cursor-pointer group"
                  :class="currentTab === tab.id 
                    ? 'bg-neutral-100 dark:bg-neutral-800 text-neutral-900 dark:text-white font-semibold' 
                    : 'text-neutral-600 dark:text-neutral-400 hover:bg-neutral-50 dark:hover:bg-neutral-800/60 hover:text-neutral-900 dark:hover:text-white'"
                >
                  <div class="flex items-center gap-2 truncate">
                    <component 
                      :is="tab.icon" 
                      class="w-3.5 h-3.5 flex-shrink-0" 
                      :class="currentTab === tab.id ? 'text-indigo-500' : 'text-neutral-400 group-hover:text-neutral-600 dark:group-hover:text-neutral-300'" 
                    />
                    <span class="truncate">{{ tab.label }}</span>
                  </div>
                  <Check v-if="currentTab === tab.id" class="w-3.5 h-3.5 text-indigo-500 flex-shrink-0" />
                </button>
              </div>
            </Transition>
          </div>

          <!-- Expanded Tab Bar -->
          <nav 
            v-else 
            key="expanded"
            class="flex items-center gap-1 bg-neutral-100 dark:bg-neutral-900 p-1 rounded-xl border border-neutral-200/60 dark:border-neutral-800/60 flex-shrink-0"
          >
            <button
              v-for="tab in tabs"
              :key="tab.id"
              @click="emit('update:currentTab', tab.id)"
              class="flex items-center gap-1.5 px-3.5 py-1.5 rounded-lg text-xs font-medium transition-all duration-150 btn-interaction whitespace-nowrap cursor-pointer"
              :class="currentTab === tab.id 
                ? 'bg-white dark:bg-neutral-800 text-neutral-900 dark:text-white shadow-sm font-semibold' 
                : 'text-neutral-500 hover:text-neutral-900 dark:text-neutral-400 dark:hover:text-white'"
            >
              <component :is="tab.icon" class="w-3.5 h-3.5" />
              <span>{{ tab.label }}</span>
            </button>
          </nav>
        </Transition>
      </div>

      <!-- Right actions: Host pill with Dropdown & Theme toggle -->
      <div class="flex items-center gap-2.5 flex-shrink-0">
        <!-- Terminal Entry Button (Desktop only) -->
        <button
          @click="emit('toggleTerminal')"
          class="hidden md:flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-mono bg-neutral-100 dark:bg-neutral-900/90 text-neutral-700 dark:text-neutral-300 border border-neutral-200 dark:border-neutral-800 hover:border-neutral-300 dark:hover:border-neutral-700 transition-colors cursor-pointer group"
          :class="{ 'border-emerald-500/40 dark:border-emerald-500/40 text-emerald-600 dark:text-emerald-400 bg-emerald-500/5 dark:bg-emerald-500/10': isTerminalOpen }"
          title="网页终端 · 快捷键: ` 或 ~"
        >
          <Terminal class="w-3.5 h-3.5 text-emerald-500 flex-shrink-0 transition-transform group-hover:scale-110" />
          <span class="font-medium">终端</span>
        </button>

        <!-- Host pill & Hover Dropdown (Large screens only) -->
        <div 
          id="server-dropdown-container" 
          class="relative hidden lg:block"
          @mouseenter="handleMouseEnter"
          @mouseleave="handleMouseLeave"
        >
          <button 
            @click.stop="toggleDropdown"
            class="flex items-center gap-2 px-3 py-1.5 rounded-lg text-xs font-mono bg-neutral-100 dark:bg-neutral-900/90 text-neutral-700 dark:text-neutral-300 border border-neutral-200 dark:border-neutral-800 hover:border-neutral-300 dark:hover:border-neutral-700 transition-colors cursor-pointer group"
            :title="matrixServers.length > 1 ? '快捷跳转其他服务器' : '当前主机名'"
          >
            <Radio class="w-3 h-3 text-emerald-500 flex-shrink-0" />
            <span class="font-bold">{{ hostDisplay }}</span>
            <span v-if="matrixServers.length > 1" class="text-[10px] px-1.5 py-0.2 rounded bg-neutral-200 dark:bg-neutral-800 text-neutral-500 dark:text-neutral-400 font-sans">
              {{ matrixServers.length }}台
            </span>
            <ChevronDown v-if="matrixServers.length > 1" class="w-3 h-3 text-neutral-400 group-hover:text-neutral-700 dark:group-hover:text-neutral-200 transition-transform" :class="{ 'rotate-180': isDropdownOpen }" />
          </button>

          <!-- Dropdown Popover -->
          <Transition
            enter-active-class="transition duration-150 ease-out"
            enter-from-class="opacity-0 scale-95 -translate-y-1"
            enter-to-class="opacity-100 scale-100 translate-y-0"
            leave-active-class="transition duration-100 ease-in"
            leave-from-class="opacity-100 scale-100 translate-y-0"
            leave-to-class="opacity-0 scale-95 -translate-y-1"
          >
            <div 
              v-if="isDropdownOpen && matrixServers.length > 1" 
              class="absolute right-0 mt-1.5 w-64 card-base bg-white dark:bg-neutral-900 p-1.5 shadow-xl border border-neutral-200 dark:border-neutral-800 rounded-xl z-50 font-sans text-xs"
            >
              <div class="px-2.5 py-1.5 text-[11px] font-semibold text-neutral-400 uppercase tracking-wider border-b border-neutral-100 dark:border-neutral-800/80 mb-1 flex items-center justify-between">
                <span>快捷跳转服务器</span>
                <span class="text-[10px] lowercase font-mono">{{ matrixServers.length }} nodes</span>
              </div>

              <div class="max-h-60 overflow-y-auto space-y-0.5">
                <button
                  v-for="s in matrixServers"
                  :key="s.id"
                  @click="handleSelectServer(s)"
                  class="w-full flex items-center justify-between p-2 rounded-lg hover:bg-neutral-100 dark:hover:bg-neutral-800 transition-colors text-left group/item cursor-pointer"
                >
                  <div class="min-w-0 pr-2">
                    <div class="font-bold text-neutral-800 dark:text-neutral-200 truncate flex items-center gap-1.5">
                      <span class="w-1.5 h-1.5 rounded-full bg-emerald-500 flex-shrink-0"></span>
                      <span class="truncate">{{ s.name }}</span>
                      <span v-if="s.isLocal" class="text-[9px] px-1 py-0.2 rounded bg-neutral-200 dark:bg-neutral-800 text-neutral-500">本机</span>
                    </div>
                    <div class="text-[10px] text-neutral-400 font-mono truncate mt-0.5">{{ s.url }}</div>
                  </div>
                  <ExternalLink class="w-3 h-3 text-neutral-400 opacity-0 group-hover/item:opacity-100 transition-opacity flex-shrink-0" />
                </button>
              </div>
            </div>
          </Transition>
        </div>

        <!-- Theme toggle (Desktop only) -->
        <button
          @click="emit('toggleTheme')"
          class="hidden md:flex p-2 rounded-lg text-neutral-500 hover:text-neutral-900 dark:text-neutral-400 dark:hover:text-white hover:bg-neutral-100 dark:hover:bg-neutral-900 border border-neutral-200/60 dark:border-neutral-800/60 transition-all duration-150 btn-interaction cursor-pointer"
          :title="isDarkMode ? '切换到浅色模式' : '切换到深色模式'"
        >
          <Sun v-if="isDarkMode" class="w-4 h-4 text-amber-400 transition-transform duration-200 rotate-0 hover:rotate-45" />
          <Moon v-else class="w-4 h-4 text-neutral-700 transition-transform duration-200 rotate-0 hover:-rotate-12" />
        </button>

        <!-- Settings toggle (Visible on both mobile & desktop) -->
        <button
          @click="isSettingsOpen = true"
          class="p-2 rounded-lg text-neutral-500 hover:text-neutral-900 dark:text-neutral-400 dark:hover:text-white hover:bg-neutral-100 dark:hover:bg-neutral-900 border border-neutral-200/60 dark:border-neutral-800/60 transition-all duration-150 btn-interaction cursor-pointer"
          title="面板设置 (网络端口 / 安全访问)"
        >
          <Settings class="w-4 h-4" />
        </button>

        <!-- Logout button (Desktop only) -->
        <button
          v-if="authStatus?.enabled && authStatus?.authenticated"
          @click="emit('logout')"
          class="hidden md:flex p-2 rounded-lg text-neutral-500 hover:text-rose-600 dark:text-neutral-400 dark:hover:text-rose-400 hover:bg-rose-50 dark:hover:bg-rose-950/40 border border-neutral-200/60 dark:border-neutral-800/60 transition-all duration-150 btn-interaction cursor-pointer"
          title="退出登录"
        >
          <LogOut class="w-4 h-4" />
        </button>
      </div>
    </div>

    <!-- Settings Modal -->
    <SettingsModal 
      :isOpen="isSettingsOpen" 
      :isDarkMode="isDarkMode"
      :authStatus="authStatus"
      @close="isSettingsOpen = false" 
      @toggleTheme="emit('toggleTheme')"
      @logout="emit('logout')"
      @notify="(n) => emit('notify', n)" 
    />
  </header>
</template>
