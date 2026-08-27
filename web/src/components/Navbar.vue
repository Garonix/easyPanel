<script setup>
import { computed } from 'vue'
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
  Terminal
} from 'lucide-vue-next'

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
  isTerminalOpen: {
    type: Boolean,
    default: false
  }
})

const emit = defineEmits(['update:currentTab', 'toggleTheme', 'toggleTerminal'])

const tabs = [
  { id: 'dashboard', label: '硬件概览', icon: Activity },
  { id: 'process-network', label: '进程与端口', icon: ListTree },
  { id: 'docker', label: 'Docker 栈', icon: Boxes },
]

const hostDisplay = computed(() => {
  if (!props.systemData?.host) return '连接中...'
  const h = props.systemData.host
  return `${h.hostname} · ${h.os} · ${h.cpuCores} 核心`
})
</script>

<template>
  <header class="sticky top-0 z-40 w-full border-b border-neutral-200/80 dark:border-neutral-800/80 bg-white/80 dark:bg-neutral-950/80 backdrop-blur-md transition-colors duration-200">
    <div class="max-w-7xl mx-auto px-4 sm:px-6 lg:px-8 h-16 flex items-center justify-between">
      
      <!-- Brand & Status -->
      <div class="flex items-center gap-6">
        <div class="flex items-center gap-2.5">
          <div class="w-8 h-8 rounded-lg bg-neutral-900 dark:bg-neutral-100 flex items-center justify-center text-white dark:text-neutral-950 shadow-sm transition-transform active:scale-95">
            <Server class="w-4 h-4" />
          </div>
          <div>
            <div class="flex items-center gap-2">
              <span class="font-bold text-base tracking-tight text-neutral-900 dark:text-white">FinalPanel</span>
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

      <!-- Right actions: Terminal Toggle, Host pill & Theme toggle -->
      <div class="flex items-center gap-2.5">
        
        <!-- Terminal Sidebar Toggle Button -->
        <button
          @click="emit('toggleTerminal')"
          class="flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium border transition-all duration-150 btn-interaction"
          :class="isTerminalOpen 
            ? 'bg-emerald-500/10 text-emerald-600 dark:text-emerald-400 border-emerald-500/30 font-semibold' 
            : 'bg-neutral-100 dark:bg-neutral-900 text-neutral-600 dark:text-neutral-300 border-neutral-200/60 dark:border-neutral-800/60 hover:text-neutral-900 dark:hover:text-white'"
          title="展开/收起左侧边栏网页终端"
        >
          <Terminal class="w-3.5 h-3.5" />
          <span>终端</span>
          <span 
            class="w-1.5 h-1.5 rounded-full"
            :class="isTerminalOpen ? 'bg-emerald-500 animate-pulse' : 'bg-neutral-400'"
          ></span>
        </button>

        <!-- Host pill -->
        <div class="hidden lg:flex items-center gap-2 px-3 py-1.5 rounded-lg text-xs font-mono bg-neutral-100 dark:bg-neutral-900/90 text-neutral-600 dark:text-neutral-400 border border-neutral-200 dark:border-neutral-800">
          <Radio class="w-3 h-3 text-emerald-500" />
          <span>{{ hostDisplay }}</span>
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
      </div>
    </div>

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
