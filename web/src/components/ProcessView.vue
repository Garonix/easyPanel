<script setup>
import { ref, computed, onMounted } from 'vue'
import { 
  ListTree, 
  Search, 
  RefreshCw, 
  SlidersHorizontal,
  Zap,
  Layers,
  Cpu,
  X
} from 'lucide-vue-next'
import { fetchProcesses, killProcess, formatBytes } from '../api/client'

const emit = defineEmits(['notify'])

const processes = ref([])
const loading = ref(false)
const searchQuery = ref('')
const sortBy = ref('mem') // mem, cpu, pid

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

async function loadProcesses() {
  loading.value = true
  try {
    const res = await fetchProcesses(sortBy.value, 60)
    processes.value = res.processes || []
  } catch (err) {
    emit('notify', { message: '获取进程列表失败: ' + err.message, type: 'error' })
  } finally {
    loading.value = false
  }
}

function handleSortChange(sort) {
  sortBy.value = sort
  loadProcesses()
}

async function handleKill(pid, force = false) {
  try {
    await killProcess(pid, force)
    emit('notify', { 
      message: `已${force ? '强杀' : '终止'}进程 (PID ${pid})`, 
      type: 'success' 
    })
    setTimeout(loadProcesses, 300)
  } catch (err) {
    emit('notify', { message: `杀进程失败: ${err.message}`, type: 'error' })
  }
}

onMounted(() => {
  loadProcesses()
})
</script>

<template>
  <div class="space-y-4">
    
    <!-- Controls Header -->
    <div class="flex flex-col sm:flex-row items-stretch sm:items-center justify-between gap-3 bg-white dark:bg-neutral-900 p-4 rounded-xl border border-neutral-200 dark:border-neutral-800/80">
      
      <!-- Search Input -->
      <div class="relative flex-1 max-w-md">
        <Search class="w-4 h-4 absolute left-3 top-1/2 -translate-y-1/2 text-neutral-400" />
        <input
          v-model="searchQuery"
          type="text"
          placeholder="搜索进程名、PID、用户或启动命令..."
          class="w-full pl-9 pr-4 py-2 text-xs rounded-lg bg-neutral-100 dark:bg-neutral-950 border border-neutral-200 dark:border-neutral-800 focus:outline-none focus:ring-1 focus:ring-neutral-400 dark:focus:ring-neutral-600 text-neutral-900 dark:text-white placeholder-neutral-400 font-mono transition-all"
        />
        <button v-if="searchQuery" @click="searchQuery = ''" class="absolute right-3 top-1/2 -translate-y-1/2 text-neutral-400 hover:text-neutral-600 dark:hover:text-neutral-200 cursor-pointer">
          <X class="w-3.5 h-3.5" />
        </button>
      </div>

      <!-- Sorting & Actions -->
      <div class="flex items-center gap-2">
        <div class="flex items-center bg-neutral-100 dark:bg-neutral-950 p-1 rounded-lg border border-neutral-200/60 dark:border-neutral-800/60 text-xs">
          <button
            @click="handleSortChange('mem')"
            class="px-2.5 py-1 rounded font-medium transition-colors"
            :class="sortBy === 'mem' ? 'bg-white dark:bg-neutral-800 text-neutral-900 dark:text-white shadow-sm' : 'text-neutral-500 hover:text-neutral-900 dark:text-neutral-400 dark:hover:text-white'"
          >
            按内存
          </button>
          <button
            @click="handleSortChange('cpu')"
            class="px-2.5 py-1 rounded font-medium transition-colors"
            :class="sortBy === 'cpu' ? 'bg-white dark:bg-neutral-800 text-neutral-900 dark:text-white shadow-sm' : 'text-neutral-500 hover:text-neutral-900 dark:text-neutral-400 dark:hover:text-white'"
          >
            按 CPU
          </button>
          <button
            @click="handleSortChange('pid')"
            class="px-2.5 py-1 rounded font-medium transition-colors"
            :class="sortBy === 'pid' ? 'bg-white dark:bg-neutral-800 text-neutral-900 dark:text-white shadow-sm' : 'text-neutral-500 hover:text-neutral-900 dark:text-neutral-400 dark:hover:text-white'"
          >
            按 PID
          </button>
        </div>

        <button
          @click="loadProcesses"
          :disabled="loading"
          class="flex items-center gap-1.5 px-3 py-2 rounded-lg text-xs font-medium bg-neutral-900 hover:bg-neutral-800 dark:bg-neutral-100 dark:hover:bg-neutral-200 text-white dark:text-neutral-900 transition-all btn-interaction disabled:opacity-60"
        >
          <RefreshCw class="w-3.5 h-3.5" :class="{ 'animate-spin': loading }" />
          <span>刷新</span>
        </button>
      </div>

    </div>

    <!-- Process Table -->
    <div class="card-base overflow-hidden">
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
              <!-- PID -->
              <td class="py-3 px-4 font-bold text-neutral-700 dark:text-neutral-300">
                {{ p.pid }}
              </td>

              <!-- Name -->
              <td class="py-3 px-4 font-sans">
                <div class="font-semibold text-neutral-900 dark:text-white truncate max-w-[180px]">
                  {{ p.name }}
                </div>
              </td>

              <!-- User -->
              <td class="py-3 px-4 text-neutral-500 dark:text-neutral-400 text-[11px] font-sans">
                {{ p.username || 'root' }}
              </td>

              <!-- CPU% -->
              <td class="py-3 px-4">
                <span 
                  class="font-semibold"
                  :class="p.cpuPercent > 50 ? 'text-rose-500' : p.cpuPercent > 10 ? 'text-amber-500' : 'text-neutral-700 dark:text-neutral-300'"
                >
                  {{ p.cpuPercent ? p.cpuPercent.toFixed(1) + '%' : '0.0%' }}
                </span>
              </td>

              <!-- Memory -->
              <td class="py-3 px-4 text-neutral-700 dark:text-neutral-300 font-semibold">
                {{ p.memoryMb ? p.memoryMb.toFixed(1) + ' MB' : '-' }}
              </td>

              <!-- Command -->
              <td class="py-3 px-4 max-w-[280px]">
                <div class="truncate text-[11px] text-neutral-400 font-mono" :title="p.cmdline">
                  {{ p.cmdline || p.name }}
                </div>
              </td>

              <!-- Actions -->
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
