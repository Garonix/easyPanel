<script setup>
import { ref, computed, onMounted } from 'vue'
import { 
  Network, 
  ListTree, 
  Search, 
  RefreshCw, 
  Sparkles,
  Layers,
  Cpu,
  ShieldAlert
} from 'lucide-vue-next'
import { fetchPorts, fetchProcesses, killProcess } from '../api/client'
import PortFinder from './PortFinder.vue'

const emit = defineEmits(['notify'])

const currentSubTab = ref('ports') // 'ports' | 'processes'

// Ports Data
const ports = ref([])
const portsLoading = ref(false)

// Process Data
const processes = ref([])
const processLoading = ref(false)
const sortBy = ref('mem') // mem, cpu, pid

// Global Search
const searchQuery = ref('')
const isActionLoading = ref(false)

// Show Port Finder Tool Toggle
const showPortFinder = ref(false)

const filteredPorts = computed(() => {
  const q = searchQuery.value.trim().toLowerCase()
  if (!q) return ports.value

  return ports.value.filter(p => {
    return (
      String(p.port).includes(q) ||
      (p.processName && p.processName.toLowerCase().includes(q)) ||
      (p.pid && String(p.pid).includes(q)) ||
      (p.localIp && p.localIp.toLowerCase().includes(q)) ||
      (p.protocol && p.protocol.toLowerCase().includes(q))
    )
  })
})

const filteredProcesses = computed(() => {
  const q = searchQuery.value.trim().toLowerCase()
  if (!q) return processes.value

  return processes.value.filter(p => {
    return (
      (p.name && p.name.toLowerCase().includes(q)) ||
      (p.cmdline && p.cmdline.toLowerCase().includes(q)) ||
      (p.username && p.username.toLowerCase().includes(q)) ||
      String(p.pid).includes(q)
    )
  })
})

async function loadPorts() {
  portsLoading.value = true
  try {
    const res = await fetchPorts()
    ports.value = res.ports || []
  } catch (err) {
    emit('notify', { message: '获取端口列表失败: ' + err.message, type: 'error' })
  } finally {
    portsLoading.value = false
  }
}

async function loadProcesses() {
  processLoading.value = true
  try {
    const res = await fetchProcesses(sortBy.value, 80)
    processes.value = res.processes || []
  } catch (err) {
    emit('notify', { message: '获取进程列表失败: ' + err.message, type: 'error' })
  } finally {
    processLoading.value = false
  }
}

function refreshCurrent() {
  if (currentSubTab.value === 'ports') {
    loadPorts()
  } else {
    loadProcesses()
  }
}

async function handleKill(pid, force = false) {
  if (!pid) return
  isActionLoading.value = true
  try {
    await killProcess(pid, force)
    emit('notify', { 
      message: `成功${force ? '强制强杀' : '终止'}进程 (PID ${pid})`, 
      type: 'success' 
    })
    setTimeout(() => {
      loadPorts()
      loadProcesses()
    }, 400)
  } catch (err) {
    emit('notify', { message: `杀进程失败: ${err.message}`, type: 'error' })
  } finally {
    isActionLoading.value = false
  }
}

function handleSortChange(sort) {
  sortBy.value = sort
  loadProcesses()
}

onMounted(() => {
  loadPorts()
  loadProcesses()
})
</script>

<template>
  <div class="space-y-4">
    
    <!-- Controls Header Bar -->
    <div class="flex flex-col md:flex-row items-stretch md:items-center justify-between gap-3 bg-white dark:bg-neutral-900 p-4 rounded-xl border border-neutral-200 dark:border-neutral-800/80">
      
      <!-- Segment Switcher -->
      <div class="flex items-center gap-1 bg-neutral-100 dark:bg-neutral-950 p-1 rounded-xl border border-neutral-200/60 dark:border-neutral-800/60">
        <button
          @click="currentSubTab = 'ports'"
          class="flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium transition-all duration-150 btn-interaction"
          :class="currentSubTab === 'ports' 
            ? 'bg-white dark:bg-neutral-800 text-neutral-900 dark:text-white shadow-sm font-semibold' 
            : 'text-neutral-500 hover:text-neutral-900 dark:text-neutral-400 dark:hover:text-white'"
        >
          <Network class="w-3.5 h-3.5" />
          <span>端口管理</span>
          <span class="font-mono text-[10px] px-1.5 py-0.2 rounded bg-neutral-200 dark:bg-neutral-700 text-neutral-700 dark:text-neutral-300">
            {{ ports.length }}
          </span>
        </button>

        <button
          @click="currentSubTab = 'processes'"
          class="flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium transition-all duration-150 btn-interaction"
          :class="currentSubTab === 'processes' 
            ? 'bg-white dark:bg-neutral-800 text-neutral-900 dark:text-white shadow-sm font-semibold' 
            : 'text-neutral-500 hover:text-neutral-900 dark:text-neutral-400 dark:hover:text-white'"
        >
          <ListTree class="w-3.5 h-3.5" />
          <span>进程管理</span>
          <span class="font-mono text-[10px] px-1.5 py-0.2 rounded bg-neutral-200 dark:bg-neutral-700 text-neutral-700 dark:text-neutral-300">
            {{ processes.length }}
          </span>
        </button>
      </div>

      <!-- Search Input -->
      <div class="relative flex-1 max-w-md">
        <Search class="w-4 h-4 absolute left-3 top-1/2 -translate-y-1/2 text-neutral-400" />
        <input
          v-model="searchQuery"
          type="text"
          :placeholder="currentSubTab === 'ports' ? '搜索端口、进程名、PID 或监听 IP...' : '搜索进程名、PID、用户或启动命令...'"
          class="w-full pl-9 pr-8 py-2 text-xs rounded-lg bg-neutral-100 dark:bg-neutral-950 border border-neutral-200 dark:border-neutral-800 focus:outline-none focus:ring-1 focus:ring-neutral-400 dark:focus:ring-neutral-600 text-neutral-900 dark:text-white placeholder-neutral-400 font-mono transition-all"
        />
        <span v-if="searchQuery" @click="searchQuery = ''" class="absolute right-3 top-1/2 -translate-y-1/2 text-xs text-neutral-400 hover:text-neutral-600 cursor-pointer">✕</span>
      </div>

      <!-- Action Tools -->
      <div class="flex items-center gap-2">
        
        <!-- Toggle Port Finder button (when in ports tab) -->
        <button
          v-if="currentSubTab === 'ports'"
          @click="showPortFinder = !showPortFinder"
          class="flex items-center gap-1.5 px-2.5 py-2 rounded-lg text-xs font-medium transition-colors btn-interaction"
          :class="showPortFinder ? 'bg-amber-500/10 text-amber-600 dark:text-amber-400 border border-amber-500/30' : 'bg-neutral-100 dark:bg-neutral-800 text-neutral-600 dark:text-neutral-300 border border-neutral-200 dark:border-neutral-700'"
          title="展开可用端口探测推荐工具"
        >
          <Sparkles class="w-3.5 h-3.5 text-amber-500" />
          <span>端口探测推荐</span>
        </button>

        <!-- Process Sort Buttons (when in process tab) -->
        <div v-if="currentSubTab === 'processes'" class="flex items-center bg-neutral-100 dark:bg-neutral-950 p-1 rounded-lg border border-neutral-200/60 dark:border-neutral-800/60 text-xs">
          <button
            @click="handleSortChange('mem')"
            class="px-2 py-0.5 rounded font-medium transition-colors"
            :class="sortBy === 'mem' ? 'bg-white dark:bg-neutral-800 text-neutral-900 dark:text-white shadow-sm' : 'text-neutral-500 hover:text-neutral-900 dark:text-neutral-400'"
          >
            内存
          </button>
          <button
            @click="handleSortChange('cpu')"
            class="px-2 py-0.5 rounded font-medium transition-colors"
            :class="sortBy === 'cpu' ? 'bg-white dark:bg-neutral-800 text-neutral-900 dark:text-white shadow-sm' : 'text-neutral-500 hover:text-neutral-900 dark:text-neutral-400'"
          >
            CPU
          </button>
          <button
            @click="handleSortChange('pid')"
            class="px-2 py-0.5 rounded font-medium transition-colors"
            :class="sortBy === 'pid' ? 'bg-white dark:bg-neutral-800 text-neutral-900 dark:text-white shadow-sm' : 'text-neutral-500 hover:text-neutral-900 dark:text-neutral-400'"
          >
            PID
          </button>
        </div>

        <!-- Refresh -->
        <button
          @click="refreshCurrent"
          :disabled="portsLoading || processLoading"
          class="flex items-center gap-1.5 px-3 py-2 rounded-lg text-xs font-medium bg-neutral-900 hover:bg-neutral-800 dark:bg-neutral-100 dark:hover:bg-neutral-200 text-white dark:text-neutral-900 transition-all btn-interaction disabled:opacity-60"
        >
          <RefreshCw class="w-3.5 h-3.5" :class="{ 'animate-spin': portsLoading || processLoading }" />
          <span>刷新</span>
        </button>
      </div>

    </div>

    <!-- Optional Port Finder Box -->
    <PortFinder 
      v-if="showPortFinder && currentSubTab === 'ports'" 
      @notify="(n) => emit('notify', n)"
    />

    <!-- VIEW 1: Ports Table -->
    <div v-if="currentSubTab === 'ports'" class="card-base overflow-hidden">
      <div class="overflow-x-auto">
        <table class="w-full text-left text-xs">
          <thead class="bg-neutral-50 dark:bg-neutral-950/80 border-b border-neutral-200 dark:border-neutral-800 text-neutral-500 dark:text-neutral-400 font-medium">
            <tr>
              <th class="py-3 px-4">端口 (Port)</th>
              <th class="py-3 px-4">协议</th>
              <th class="py-3 px-4">监听地址 (Bind IP)</th>
              <th class="py-3 px-4">关联进程 (Process)</th>
              <th class="py-3 px-4">PID</th>
              <th class="py-3 px-4">用户 / 内存</th>
              <th class="py-3 px-4 text-right">操作</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-neutral-100 dark:divide-neutral-800/60 font-mono">
            <tr 
              v-for="p in filteredPorts" 
              :key="`${p.protocol}-${p.localIp}-${p.port}`"
              class="hover:bg-neutral-50/80 dark:hover:bg-neutral-800/30 transition-colors group"
            >
              <td class="py-3 px-4 font-bold text-sm text-neutral-900 dark:text-white">
                :{{ p.port }}
              </td>

              <td class="py-3 px-4">
                <span 
                  class="inline-block px-1.5 py-0.5 rounded text-[10px] font-semibold uppercase"
                  :class="p.protocol.startsWith('tcp') ? 'bg-blue-500/10 text-blue-600 dark:text-blue-400 border border-blue-500/20' : 'bg-purple-500/10 text-purple-600 dark:text-purple-400 border border-purple-500/20'"
                >
                  {{ p.protocol }}
                </span>
              </td>

              <td class="py-3 px-4 text-neutral-600 dark:text-neutral-300">
                {{ p.localIp || '*' }}
              </td>

              <td class="py-3 px-4 font-sans">
                <div class="font-semibold text-neutral-900 dark:text-white truncate max-w-[200px]" :title="p.cmdline">
                  {{ p.processName || (p.pid > 0 ? '未知服务' : '系统权限限制/内核') }}
                </div>
                <div v-if="p.cmdline" class="text-[10px] text-neutral-400 font-mono truncate max-w-[260px]">
                  {{ p.cmdline }}
                </div>
              </td>

              <td class="py-3 px-4">
                <span v-if="p.pid > 0" class="text-neutral-700 dark:text-neutral-300 font-bold">
                  {{ p.pid }}
                </span>
                <span v-else class="text-neutral-400">-</span>
              </td>

              <td class="py-3 px-4 font-sans text-neutral-500 dark:text-neutral-400 text-[11px]">
                <div v-if="p.pid > 0">
                  <span>{{ p.username || 'root' }}</span>
                  <span v-if="p.memoryMb > 0" class="ml-1.5 font-mono text-[10px] text-neutral-400">
                    ({{ p.memoryMb.toFixed(1) }} MB)
                  </span>
                </div>
                <span v-else>-</span>
              </td>

              <td class="py-3 px-4 text-right font-sans">
                <div v-if="p.pid > 0" class="flex items-center justify-end gap-1.5">
                  <button
                    @click="handleKill(p.pid, false)"
                    class="px-2 py-1 rounded text-[11px] font-medium bg-neutral-100 hover:bg-rose-100 text-neutral-700 hover:text-rose-700 dark:bg-neutral-800 dark:hover:bg-rose-950 dark:text-neutral-300 dark:hover:text-rose-300 transition-colors btn-interaction"
                    title="发送 SIGTERM 优雅退出"
                  >
                    终止
                  </button>
                  <button
                    @click="handleKill(p.pid, true)"
                    class="px-2 py-1 rounded text-[11px] font-medium bg-rose-500/10 hover:bg-rose-500 text-rose-600 hover:text-white dark:bg-rose-500/20 dark:hover:bg-rose-600 dark:text-rose-400 dark:hover:text-white transition-colors btn-interaction"
                    title="发送 SIGKILL (kill -9) 强制强杀"
                  >
                    强杀 (-9)
                  </button>
                </div>
                <span v-else class="text-[11px] text-neutral-400 italic">不可控</span>
              </td>
            </tr>

            <tr v-if="filteredPorts.length === 0">
              <td colspan="7" class="py-12 text-center text-neutral-400">
                <div class="flex flex-col items-center justify-center gap-2">
                  <Network class="w-8 h-8 text-neutral-300 dark:text-neutral-700" />
                  <p>{{ searchQuery ? '未搜索到匹配的端口' : '暂无监听中的端口数据' }}</p>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <!-- VIEW 2: Process Table -->
    <div v-else-if="currentSubTab === 'processes'" class="card-base overflow-hidden">
      <div class="overflow-x-auto">
        <table class="w-full text-left text-xs">
          <thead class="bg-neutral-50 dark:bg-neutral-950/80 border-b border-neutral-200 dark:border-neutral-800 text-neutral-500 dark:text-neutral-400 font-medium">
            <tr>
              <th class="py-3 px-4">PID</th>
              <th class="py-3 px-4">进程名 (Name)</th>
              <th class="py-3 px-4">用户</th>
              <th class="py-3 px-4">CPU %</th>
              <th class="py-3 px-4">物理内存 (RSS)</th>
              <th class="py-3 px-4">启动命令 (Command)</th>
              <th class="py-3 px-4 text-right">操作</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-neutral-100 dark:divide-neutral-800/60 font-mono">
            <tr 
              v-for="p in filteredProcesses" 
              :key="p.pid"
              class="hover:bg-neutral-50/80 dark:hover:bg-neutral-800/30 transition-colors group"
            >
              <td class="py-3 px-4 font-bold text-neutral-700 dark:text-neutral-300">
                {{ p.pid }}
              </td>

              <td class="py-3 px-4 font-sans">
                <div class="font-semibold text-neutral-900 dark:text-white truncate max-w-[180px]">
                  {{ p.name }}
                </div>
              </td>

              <td class="py-3 px-4 text-neutral-500 dark:text-neutral-400 text-[11px] font-sans">
                {{ p.username || 'root' }}
              </td>

              <td class="py-3 px-4">
                <span 
                  class="font-semibold"
                  :class="p.cpuPercent > 50 ? 'text-rose-500' : p.cpuPercent > 10 ? 'text-amber-500' : 'text-neutral-700 dark:text-neutral-300'"
                >
                  {{ p.cpuPercent ? p.cpuPercent.toFixed(1) + '%' : '0.0%' }}
                </span>
              </td>

              <td class="py-3 px-4 text-neutral-700 dark:text-neutral-300 font-semibold">
                {{ p.memoryMb ? p.memoryMb.toFixed(1) + ' MB' : '-' }}
              </td>

              <td class="py-3 px-4 max-w-[280px]">
                <div class="truncate text-[11px] text-neutral-400 font-mono" :title="p.cmdline">
                  {{ p.cmdline || p.name }}
                </div>
              </td>

              <td class="py-3 px-4 text-right font-sans">
                <div class="flex items-center justify-end gap-1.5">
                  <button
                    @click="handleKill(p.pid, false)"
                    class="px-2 py-1 rounded text-[11px] font-medium bg-neutral-100 hover:bg-rose-100 text-neutral-700 hover:text-rose-700 dark:bg-neutral-800 dark:hover:bg-rose-950 dark:text-neutral-300 dark:hover:text-rose-300 transition-colors btn-interaction"
                  >
                    终止
                  </button>
                  <button
                    @click="handleKill(p.pid, true)"
                    class="px-2 py-1 rounded text-[11px] font-medium bg-rose-500/10 hover:bg-rose-500 text-rose-600 hover:text-white dark:bg-rose-500/20 dark:hover:bg-rose-600 dark:text-rose-400 dark:hover:text-white transition-colors btn-interaction"
                  >
                    -9
                  </button>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

  </div>
</template>
