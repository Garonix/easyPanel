<script setup>
import { ref, computed, onMounted } from 'vue'
import { 
  Network, 
  Search, 
  RefreshCw, 
  Trash2, 
  AlertTriangle, 
  CheckCircle2, 
  Terminal,
  Layers,
  Cpu,
  X
} from 'lucide-vue-next'
import { fetchPorts, killProcess } from '../api/client'

const emit = defineEmits(['notify'])

const ports = ref([])
const loading = ref(false)
const searchQuery = ref('')
const selectedPortToKill = ref(null)
const isKilling = ref(false)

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

const stats = computed(() => {
  let tcp = 0
  let udp = 0
  ports.value.forEach(p => {
    if (p.protocol.startsWith('tcp')) tcp++
    if (p.protocol.startsWith('udp')) udp++
  })
  return { total: ports.value.length, tcp, udp }
})

async function loadPorts() {
  loading.value = true
  try {
    const res = await fetchPorts()
    ports.value = res.ports || []
  } catch (err) {
    emit('notify', { message: '获取端口列表失败: ' + err.message, type: 'error' })
  } finally {
    loading.value = false
  }
}

async function handleKill(pid, force = false) {
  if (!pid) return
  isKilling.value = true
  try {
    await killProcess(pid, force)
    emit('notify', { 
      message: `成功${force ? '强制强杀' : '终止'}进程 (PID ${pid})`, 
      type: 'success' 
    })
    selectedPortToKill.value = null
    // Refresh ports after 400ms to let OS release socket
    setTimeout(loadPorts, 400)
  } catch (err) {
    emit('notify', { message: `杀进程失败: ${err.message}`, type: 'error' })
  } finally {
    isKilling.value = false
  }
}

onMounted(() => {
  loadPorts()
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
          placeholder="搜索端口号、进程名、PID 或监听 IP..."
          class="w-full pl-9 pr-4 py-2 text-xs rounded-lg bg-neutral-100 dark:bg-neutral-950 border border-neutral-200 dark:border-neutral-800 focus:outline-none focus:ring-1 focus:ring-neutral-400 dark:focus:ring-neutral-600 text-neutral-900 dark:text-white placeholder-neutral-400 transition-all font-mono"
        />
        <button v-if="searchQuery" @click="searchQuery = ''" class="absolute right-3 top-1/2 -translate-y-1/2 text-neutral-400 hover:text-neutral-600 dark:hover:text-neutral-200 cursor-pointer">
          <X class="w-3.5 h-3.5" />
        </button>
      </div>

      <!-- Stats Badges & Refresh -->
      <div class="flex items-center gap-2">
        <div class="flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-neutral-100 dark:bg-neutral-950 text-xs font-mono text-neutral-600 dark:text-neutral-400 border border-neutral-200/60 dark:border-neutral-800/60">
          <span>总端口: <strong class="text-neutral-900 dark:text-white">{{ stats.total }}</strong></span>
          <span class="text-neutral-300 dark:text-neutral-700">|</span>
          <span>TCP: <strong class="text-blue-500">{{ stats.tcp }}</strong></span>
          <span class="text-neutral-300 dark:text-neutral-700">|</span>
          <span>UDP: <strong class="text-purple-500">{{ stats.udp }}</strong></span>
        </div>

        <button
          @click="loadPorts"
          :disabled="loading"
          class="flex items-center gap-1.5 px-3 py-2 rounded-lg text-xs font-medium bg-neutral-900 hover:bg-neutral-800 dark:bg-neutral-100 dark:hover:bg-neutral-200 text-white dark:text-neutral-900 transition-all btn-interaction disabled:opacity-60"
        >
          <RefreshCw class="w-3.5 h-3.5" :class="{ 'animate-spin': loading }" />
          <span>刷新</span>
        </button>
      </div>

    </div>

    <!-- Ports Table -->
    <div class="card-base overflow-hidden">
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
              <!-- Port -->
              <td class="py-3 px-4 font-bold text-sm text-neutral-900 dark:text-white">
                :{{ p.port }}
              </td>

              <!-- Protocol -->
              <td class="py-3 px-4">
                <span 
                  class="inline-block px-1.5 py-0.5 rounded text-[10px] font-semibold uppercase"
                  :class="p.protocol.startsWith('tcp') ? 'bg-blue-500/10 text-blue-600 dark:text-blue-400 border border-blue-500/20' : 'bg-purple-500/10 text-purple-600 dark:text-purple-400 border border-purple-500/20'"
                >
                  {{ p.protocol }}
                </span>
              </td>

              <!-- Local IP -->
              <td class="py-3 px-4 text-neutral-600 dark:text-neutral-300">
                {{ p.localIp || '*' }}
              </td>

              <!-- Process Name -->
              <td class="py-3 px-4 font-sans">
                <div class="font-semibold text-neutral-900 dark:text-white truncate max-w-[200px]" :title="p.cmdline">
                  {{ p.processName || (p.pid > 0 ? '未知服务' : '系统权限限制/内核') }}
                </div>
                <div v-if="p.cmdline" class="text-[10px] text-neutral-400 font-mono truncate max-w-[260px]">
                  {{ p.cmdline }}
                </div>
              </td>

              <!-- PID -->
              <td class="py-3 px-4">
                <span v-if="p.pid > 0" class="text-neutral-700 dark:text-neutral-300 font-bold">
                  {{ p.pid }}
                </span>
                <span v-else class="text-neutral-400">-</span>
              </td>

              <!-- User & Mem -->
              <td class="py-3 px-4 font-sans text-neutral-500 dark:text-neutral-400 text-[11px]">
                <div v-if="p.pid > 0">
                  <span>{{ p.username || 'root' }}</span>
                  <span v-if="p.memoryMb > 0" class="ml-1.5 font-mono text-[10px] text-neutral-400">
                    ({{ p.memoryMb.toFixed(1) }} MB)
                  </span>
                </div>
                <span v-else>-</span>
              </td>

              <!-- Actions -->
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

            <!-- Empty State -->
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

  </div>
</template>
