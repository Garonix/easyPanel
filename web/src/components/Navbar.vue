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
  ShieldCheck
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
  }
})

const emit = defineEmits(['update:currentTab', 'toggleTheme', 'notify', 'logout'])
const isSettingsOpen = ref(false)

const tabs = [
  { id: 'dashboard', label: '硬件概览', icon: Activity },
  { id: 'process-network', label: '进程与端口', icon: ListTree },
  { id: 'docker', label: 'Docker 栈', icon: Boxes },
  { id: 'devenv', label: '环境与包体', icon: Package },
  { id: 'files', label: '文件管理', icon: Folder },
  { id: 'matrix', label: '服务器矩阵', icon: LayoutGrid },
]

const hostDisplay = computed(() => {
  if (!props.systemData?.host) return '连接中...'
  return props.systemData.host.hostname || 'localhost'
})

// Matrix Servers list for dropdown
const STORAGE_KEY = 'easypanel_matrix_servers'
const OLD_STORAGE_KEY = 'finalpanel_matrix_servers'
const matrixServers = ref([])
const isDropdownOpen = ref(false)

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

function toggleDropdown() {
  loadMatrixServers()
  if (matrixServers.value.length > 1) {
    isDropdownOpen.value = !isDropdownOpen.value
  } else {
    // If only 1 server or none, jump to matrix tab
    emit('update:currentTab', 'matrix')
  }
}

function handleSelectServer(server) {
  isDropdownOpen.value = false
  if (server.url) {
    window.open(server.url, '_blank', 'noopener,noreferrer')
  }
}

function handleGoMatrix() {
  isDropdownOpen.value = false
  emit('update:currentTab', 'matrix')
}

function handleClickOutside(e) {
  if (!e.target.closest('#server-dropdown-container')) {
    isDropdownOpen.value = false
  }
}

onMounted(() => {
  loadMatrixServers()
  window.addEventListener('easypanel_servers_updated', loadMatrixServers)
  window.addEventListener('finalpanel_servers_updated', loadMatrixServers)
  window.addEventListener('storage', loadMatrixServers)
  window.addEventListener('click', handleClickOutside)
})

onUnmounted(() => {
  window.removeEventListener('easypanel_servers_updated', loadMatrixServers)
  window.removeEventListener('finalpanel_servers_updated', loadMatrixServers)
  window.removeEventListener('storage', loadMatrixServers)
  window.removeEventListener('click', handleClickOutside)
})
</script>

<template>
  <header class="sticky top-0 z-40 w-full border-b border-neutral-200/80 dark:border-neutral-800/80 bg-white/80 dark:bg-neutral-950/80 backdrop-blur-md transition-colors duration-200 font-sans">
    <div class="max-w-7xl mx-auto px-4 sm:px-6 lg:px-8 h-16 flex items-center justify-between">
      
      <!-- Brand & Status -->
      <div class="flex items-center gap-6">
        <div class="flex items-center gap-2.5">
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

        <!-- Navigation Tabs -->
        <nav class="hidden md:flex items-center gap-1 bg-neutral-100 dark:bg-neutral-900 p-1 rounded-xl border border-neutral-200/60 dark:border-neutral-800/60">
          <button
            v-for="tab in tabs"
            :key="tab.id"
            @click="emit('update:currentTab', tab.id)"
            class="flex items-center gap-1.5 px-3.5 py-1.5 rounded-lg text-xs font-medium transition-all duration-150 btn-interaction"
            :class="currentTab === tab.id 
              ? 'bg-white dark:bg-neutral-800 text-neutral-900 dark:text-white shadow-sm font-semibold' 
              : 'text-neutral-500 hover:text-neutral-900 dark:text-neutral-400 dark:hover:text-white'"
          >
            <component :is="tab.icon" class="w-3.5 h-3.5" />
            <span>{{ tab.label }}</span>
          </button>
        </nav>
      </div>

      <!-- Right actions: Host pill with Dropdown & Theme toggle -->
      <div class="flex items-center gap-3">
        <!-- Host pill & Dropdown -->
        <div id="server-dropdown-container" class="relative hidden lg:block">
          <button 
            @click.stop="toggleDropdown"
            class="flex items-center gap-2 px-3 py-1.5 rounded-lg text-xs font-mono bg-neutral-100 dark:bg-neutral-900/90 text-neutral-700 dark:text-neutral-300 border border-neutral-200 dark:border-neutral-800 hover:border-neutral-300 dark:hover:border-neutral-700 transition-colors cursor-pointer group"
            :title="matrixServers.length > 1 ? '点击切换或选择其他服务器' : '当前主机名 (点击进入服务器矩阵)'"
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
              v-if="isDropdownOpen" 
              class="absolute right-0 mt-1.5 w-64 card-base bg-white dark:bg-neutral-900 p-1.5 shadow-xl border border-neutral-200 dark:border-neutral-800 rounded-xl z-50 font-sans text-xs"
            >
              <div class="px-2.5 py-1.5 text-[11px] font-semibold text-neutral-400 uppercase tracking-wider border-b border-neutral-100 dark:border-neutral-800/80 mb-1 flex items-center justify-between">
                <span>切换服务器</span>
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

              <!-- Bottom Action -->
              <div class="mt-1 pt-1 border-t border-neutral-100 dark:border-neutral-800/80">
                <button
                  @click="handleGoMatrix"
                  class="w-full flex items-center justify-center gap-1.5 py-1.5 px-2 rounded-lg text-indigo-600 dark:text-indigo-400 hover:bg-indigo-50 dark:hover:bg-indigo-950/50 font-medium transition-colors"
                >
                  <LayoutGrid class="w-3.5 h-3.5" />
                  <span>打开服务器矩阵大屏</span>
                </button>
              </div>
            </div>
          </Transition>
        </div>

        <!-- Theme toggle -->
        <button
          @click="emit('toggleTheme')"
          class="p-2 rounded-lg text-neutral-500 hover:text-neutral-900 dark:text-neutral-400 dark:hover:text-white hover:bg-neutral-100 dark:hover:bg-neutral-900 border border-neutral-200/60 dark:border-neutral-800/60 transition-all duration-150 btn-interaction"
          :title="isDarkMode ? '切换到浅色模式' : '切换到深色模式'"
        >
          <Sun v-if="isDarkMode" class="w-4 h-4 text-amber-400 transition-transform duration-200 rotate-0 hover:rotate-45" />
          <Moon v-else class="w-4 h-4 text-neutral-700 transition-transform duration-200 rotate-0 hover:-rotate-12" />
        </button>

        <!-- Settings toggle -->
        <button
          @click="isSettingsOpen = true"
          class="p-2 rounded-lg text-neutral-500 hover:text-neutral-900 dark:text-neutral-400 dark:hover:text-white hover:bg-neutral-100 dark:hover:bg-neutral-900 border border-neutral-200/60 dark:border-neutral-800/60 transition-all duration-150 btn-interaction cursor-pointer"
          title="面板设置 (网络端口 / 安全访问)"
        >
          <Settings class="w-4 h-4" />
        </button>

        <!-- Logout button -->
        <button
          v-if="authStatus?.enabled && authStatus?.authenticated"
          @click="emit('logout')"
          class="p-2 rounded-lg text-neutral-500 hover:text-rose-600 dark:text-neutral-400 dark:hover:text-rose-400 hover:bg-rose-50 dark:hover:bg-rose-950/40 border border-neutral-200/60 dark:border-neutral-800/60 transition-all duration-150 btn-interaction cursor-pointer"
          title="退出登录"
        >
          <LogOut class="w-4 h-4" />
        </button>
      </div>
    </div>

    <!-- Settings Modal -->
    <SettingsModal 
      :isOpen="isSettingsOpen" 
      @close="isSettingsOpen = false" 
      @notify="(n) => emit('notify', n)" 
    />

    <!-- Mobile Subnav -->
    <div class="md:hidden flex items-center justify-around px-2 py-2 border-t border-neutral-200 dark:border-neutral-800 bg-neutral-50/90 dark:bg-neutral-900/90">
      <button
        v-for="tab in tabs"
        :key="tab.id"
        @click="emit('update:currentTab', tab.id)"
        class="flex flex-col items-center gap-1 py-1 px-3 rounded-lg text-[11px] font-medium transition-colors"
        :class="currentTab === tab.id 
          ? 'text-neutral-900 dark:text-white font-semibold' 
          : 'text-neutral-500 dark:text-neutral-400'"
      >
        <component :is="tab.icon" class="w-4 h-4" />
        <span>{{ tab.label }}</span>
      </button>
    </div>
  </header>
</template>
