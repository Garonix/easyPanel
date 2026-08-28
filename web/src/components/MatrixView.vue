<script setup>
import { ref, computed, onMounted, onUnmounted } from 'vue'
import { 
  Server, 
  Plus, 
  RefreshCw, 
  ExternalLink, 
  Activity, 
  Cpu, 
  HardDrive, 
  Boxes, 
  Clock, 
  Trash2, 
  Edit3, 
  Copy, 
  Check, 
  AlertCircle, 
  ArrowUpRight, 
  UploadCloud, 
  DownloadCloud, 
  FileText, 
  Sparkles,
  ShieldCheck,
  Zap,
  Globe,
  Radio,
  X
} from 'lucide-vue-next'
import { formatBytes } from '../api/client'

const emit = defineEmits(['notify'])

const STORAGE_KEY = 'finalpanel_matrix_servers'

// Servers list in localStorage
const servers = ref([])
const metricsMap = ref({}) // key: server.id -> { online, latency, cpu, memory, disk, host, docker, version, loading, error, lastUpdated }
const isRefreshing = ref(false)
let refreshTimer = null

// Modals
const showAddModal = ref(false)
const showExportModal = ref(false)
const showUpgradeModal = ref(false)
const editingServer = ref(null)
const selectedUpgradeNode = ref(null)

// Form state
const serverForm = ref({
  id: '',
  name: '',
  url: '',
  remark: ''
})
const testState = ref({ loading: false, success: null, message: '' })

// Export/Import state
const importExportJson = ref('')
const copySuccess = ref(false)

function getDefaultServers() {
  const currentOrigin = window.location.origin || 'http://127.0.0.1:9999'
  return [
    {
      id: 'node-local',
      name: '本机节点 (当前实例)',
      url: currentOrigin,
      isLocal: true,
      remark: '本地运行控制台'
    }
  ]
}

function loadServers() {
  try {
    const raw = localStorage.getItem(STORAGE_KEY)
    if (raw) {
      const parsed = JSON.parse(raw)
      if (Array.isArray(parsed) && parsed.length > 0) {
        servers.value = parsed
        return
      }
    }
  } catch (e) {
    console.error('Failed to load matrix servers:', e)
  }
  servers.value = getDefaultServers()
  saveServers()
}

function saveServers() {
  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(servers.value))
    // Trigger global storage event so Navbar dropdown updates
    window.dispatchEvent(new Event('finalpanel_servers_updated'))
  } catch (e) {
    console.error('Failed to save matrix servers:', e)
  }
}

// Probing individual server
async function probeServer(server) {
  const targetUrl = (server.url || window.location.origin).replace(/\/+$/, '')
  const id = server.id

  if (!metricsMap.value[id]) {
    metricsMap.value[id] = { loading: true, online: false }
  } else {
    metricsMap.value[id].loading = true
  }

  const t0 = performance.now()
  const controller = new AbortController()
  const timeoutId = setTimeout(() => controller.abort(), 4000)

  try {
    const statsPromise = fetch(`${targetUrl}/api/system/stats`, { 
      signal: controller.signal,
      headers: { 'Accept': 'application/json' }
    }).then(r => {
      if (!r.ok) throw new Error(`HTTP ${r.status}`)
      return r.json()
    })

    const dockerPromise = fetch(`${targetUrl}/api/docker/overview`, { 
      signal: controller.signal,
      headers: { 'Accept': 'application/json' }
    }).then(r => r.ok ? r.json() : null).catch(() => null)

    const [stats, docker] = await Promise.all([statsPromise, dockerPromise])
    clearTimeout(timeoutId)

    const latency = Math.round(performance.now() - t0)

    metricsMap.value[id] = {
      online: true,
      latency,
      loading: false,
      error: null,
      cpuPercent: stats.cpuPercent || 0,
      memory: stats.memory || {},
      disk: stats.disk || {},
      host: stats.host || {},
      docker: docker || { totalCount: 0, runningCount: 0, available: false },
      version: 'v0.1.0',
      lastUpdated: new Date().toLocaleTimeString()
    }
  } catch (err) {
    clearTimeout(timeoutId)
    metricsMap.value[id] = {
      online: false,
      latency: 0,
      loading: false,
      error: err.name === 'AbortError' ? '请求超时 (4s)' : (err.message || '无法连接目标服务器'),
      cpuPercent: 0,
      memory: {},
      disk: {},
      host: {},
      docker: { totalCount: 0, runningCount: 0, available: false },
      version: 'v0.1.0',
      lastUpdated: new Date().toLocaleTimeString()
    }
  }
}

// Probe all servers concurrently
async function refreshAllServers() {
  if (isRefreshing.value) return
  isRefreshing.value = true
  
  try {
    await Promise.allSettled(servers.value.map(s => probeServer(s)))
  } finally {
    isRefreshing.value = false
  }
}

// Summary Statistics
const summaryStats = computed(() => {
  const total = servers.value.length
  let onlineCount = 0
  let totalDockerRunning = 0
  let totalDockerCount = 0
  let cpuSum = 0
  let memUsedSum = 0
  let memTotalSum = 0

  for (const s of servers.value) {
    const m = metricsMap.value[s.id]
    if (m && m.online) {
      onlineCount++
      if (m.docker) {
        totalDockerRunning += (m.docker.runningCount || 0)
        totalDockerCount += (m.docker.totalCount || 0)
      }
      cpuSum += (m.cpuPercent || 0)
      if (m.memory?.used && m.memory?.total) {
        memUsedSum += m.memory.used
        memTotalSum += m.memory.total
      }
    }
  }

  const avgCpu = onlineCount > 0 ? (cpuSum / onlineCount).toFixed(1) : 0
  const avgMemPercent = memTotalSum > 0 ? ((memUsedSum / memTotalSum) * 100).toFixed(1) : 0

  return {
    total,
    onlineCount,
    offlineCount: total - onlineCount,
    totalDockerRunning,
    totalDockerCount,
    avgCpu,
    avgMemPercent
  }
})

// Modal Open Handlers
function openAddServerModal(serverToEdit = null) {
  testState.value = { loading: false, success: null, message: '' }
  if (serverToEdit) {
    editingServer.value = serverToEdit
    serverForm.value = {
      id: serverToEdit.id,
      name: serverToEdit.name,
      url: serverToEdit.url,
      remark: serverToEdit.remark || ''
    }
  } else {
    editingServer.value = null
    serverForm.value = {
      id: 'node-' + Date.now().toString(36),
      name: '',
      url: '',
      remark: ''
    }
  }
  showAddModal.value = true
}

function closeAddModal() {
  showAddModal.value = false
  editingServer.value = null
}

async function testConnection() {
  const url = serverForm.value.url?.trim().replace(/\/+$/, '')
  if (!url) {
    testState.value = { loading: false, success: false, message: '请输入服务器访问地址' }
    return
  }

  testState.value = { loading: true, success: null, message: '正在测试连接...' }
  const t0 = performance.now()
  const controller = new AbortController()
  const timeoutId = setTimeout(() => controller.abort(), 3500)

  try {
    const res = await fetch(`${url}/api/system/stats`, { 
      signal: controller.signal,
      headers: { 'Accept': 'application/json' }
    })
    clearTimeout(timeoutId)
    if (!res.ok) throw new Error(`HTTP ${res.status}`)
    const data = await res.json()
    const rtt = Math.round(performance.now() - t0)
    testState.value = {
      loading: false,
      success: true,
      message: `连接成功! 延迟: ${rtt}ms (${data.host?.hostname || 'FinalPanel 实例'})`
    }
  } catch (err) {
    clearTimeout(timeoutId)
    testState.value = {
      loading: false,
      success: false,
      message: err.name === 'AbortError' ? '连接超时，请检查 IP/端口/防火墙' : `连接失败: ${err.message}`
    }
  }
}

function handleSaveServer() {
  let url = serverForm.value.url.trim().replace(/\/+$/, '')
  if (!url.startsWith('http://') && !url.startsWith('https://')) {
    url = 'http://' + url
  }
  const name = serverForm.value.name.trim() || url

  if (editingServer.value) {
    // Update existing
    const idx = servers.value.findIndex(s => s.id === editingServer.value.id)
    if (idx !== -1) {
      servers.value[idx] = {
        ...servers.value[idx],
        name,
        url,
        remark: serverForm.value.remark.trim()
      }
    }
    emit('notify', { message: `已更新服务器「${name}」`, type: 'success' })
  } else {
    // Add new
    servers.value.push({
      id: serverForm.value.id || 'node-' + Date.now().toString(36),
      name,
      url,
      remark: serverForm.value.remark.trim(),
      isLocal: false
    })
    emit('notify', { message: `已添加服务器「${name}」`, type: 'success' })
  }

  saveServers()
  closeAddModal()
  refreshAllServers()
}

function deleteServer(server) {
  if (confirm(`确定要移除服务器「${server.name}」吗？`)) {
    servers.value = servers.value.filter(s => s.id !== server.id)
    delete metricsMap.value[server.id]
    saveServers()
    emit('notify', { message: `已移除服务器「${server.name}」`, type: 'info' })
  }
}

function jumpToServer(server) {
  const url = server.url || window.location.origin
  window.open(url, '_blank', 'noopener,noreferrer')
}

// Export / Import
function openExportModal() {
  importExportJson.value = JSON.stringify(servers.value, null, 2)
  copySuccess.value = false
  showExportModal.value = true
}

function copyExportJson() {
  navigator.clipboard.writeText(importExportJson.value).then(() => {
    copySuccess.value = true
    emit('notify', { message: '服务器矩阵配置已复制到剪贴板', type: 'success' })
    setTimeout(() => { copySuccess.value = false }, 2500)
  })
}

function handleImportJson() {
  try {
    const parsed = JSON.parse(importExportJson.value)
    if (Array.isArray(parsed) && parsed.length > 0) {
      servers.value = parsed
      saveServers()
      showExportModal.value = false
      emit('notify', { message: `成功导入 ${parsed.length} 个服务器配置`, type: 'success' })
      refreshAllServers()
    } else {
      alert('导入失败：格式必须为包含服务器对象的 JSON 数组')
    }
  } catch (e) {
    alert('JSON 解析错误：' + e.message)
  }
}

// Upgrade Modal
function openUpgrade(server) {
  selectedUpgradeNode.value = server
  showUpgradeModal.value = true
}

function formatUptime(seconds) {
  if (!seconds) return '-'
  const d = Math.floor(seconds / (3600 * 24))
  const h = Math.floor((seconds % (3600 * 24)) / 3600)
  const m = Math.floor((seconds % 3600) / 60)
  if (d > 0) return `${d}天 ${h}小时`
  if (h > 0) return `${h}小时 ${m}分`
  return `${m}分钟`
}

onMounted(() => {
  loadServers()
  refreshAllServers()
  // Auto probe every 6 seconds
  refreshTimer = setInterval(refreshAllServers, 6000)
})

onUnmounted(() => {
  if (refreshTimer) clearInterval(refreshTimer)
})
</script>

<template>
  <div class="space-y-6">
    <!-- Top Header & Actions -->
    <div class="flex flex-col sm:flex-row sm:items-center justify-between gap-4 pb-2 border-b border-neutral-200/80 dark:border-neutral-800/80">
      <div>
        <div class="flex items-center gap-2.5">
          <div class="w-8 h-8 rounded-lg bg-indigo-500/10 text-indigo-600 dark:text-indigo-400 flex items-center justify-center">
            <Server class="w-4 h-4" />
          </div>
          <div>
            <h1 class="text-lg font-bold text-neutral-900 dark:text-white tracking-tight">服务器矩阵</h1>
            <p class="text-xs text-neutral-500 dark:text-neutral-400">多节点探针大屏与全局运维矩阵调度</p>
          </div>
        </div>
      </div>

      <!-- Action Buttons -->
      <div class="flex items-center gap-2 flex-wrap">
        <!-- Import / Export Config -->
        <button
          @click="openExportModal"
          class="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium bg-neutral-100 dark:bg-neutral-900 text-neutral-700 dark:text-neutral-300 hover:bg-neutral-200 dark:hover:bg-neutral-800 border border-neutral-200/80 dark:border-neutral-800/80 transition-colors btn-interaction"
          title="导出或导入服务器矩阵配置"
        >
          <UploadCloud class="w-3.5 h-3.5" />
          <span>配置同步</span>
        </button>

        <!-- Refresh Button -->
        <button
          @click="refreshAllServers"
          :disabled="isRefreshing"
          class="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium bg-neutral-100 dark:bg-neutral-900 text-neutral-700 dark:text-neutral-300 hover:bg-neutral-200 dark:hover:bg-neutral-800 border border-neutral-200/80 dark:border-neutral-800/80 transition-colors btn-interaction"
        >
          <RefreshCw class="w-3.5 h-3.5" :class="{ 'animate-spin': isRefreshing }" />
          <span>{{ isRefreshing ? '探测中...' : '刷新状态' }}</span>
        </button>

        <!-- Add Server Button -->
        <button
          @click="openAddServerModal()"
          class="inline-flex items-center gap-1.5 px-3.5 py-1.5 rounded-lg text-xs font-medium bg-neutral-900 dark:bg-neutral-100 text-white dark:text-neutral-950 hover:bg-neutral-800 dark:hover:bg-white shadow-sm transition-colors btn-interaction"
        >
          <Plus class="w-3.5 h-3.5" />
          <span>添加服务器</span>
        </button>
      </div>
    </div>

    <!-- Cluster Overview Metric Capsules -->
    <div class="grid grid-cols-2 sm:grid-cols-4 gap-3">
      <!-- 1. Node Health -->
      <div class="card-base p-3.5 flex items-center gap-3">
        <div class="w-9 h-9 rounded-xl bg-blue-500/10 text-blue-600 dark:text-blue-400 flex items-center justify-center flex-shrink-0">
          <Server class="w-4 h-4" />
        </div>
        <div class="min-w-0">
          <div class="text-[11px] text-neutral-500 dark:text-neutral-400 font-medium">矩阵节点</div>
          <div class="flex items-baseline gap-1.5 mt-0.5 font-mono">
            <span class="text-base font-bold text-neutral-900 dark:text-white">{{ summaryStats.onlineCount }}</span>
            <span class="text-xs text-neutral-400">/ {{ summaryStats.total }} 在线</span>
          </div>
        </div>
      </div>

      <!-- 2. Cluster Docker Containers -->
      <div class="card-base p-3.5 flex items-center gap-3">
        <div class="w-9 h-9 rounded-xl bg-emerald-500/10 text-emerald-600 dark:text-emerald-400 flex items-center justify-center flex-shrink-0">
          <Boxes class="w-4 h-4" />
        </div>
        <div class="min-w-0">
          <div class="text-[11px] text-neutral-500 dark:text-neutral-400 font-medium">全网容器</div>
          <div class="flex items-baseline gap-1.5 mt-0.5 font-mono">
            <span class="text-base font-bold text-emerald-600 dark:text-emerald-400">{{ summaryStats.totalDockerRunning }}</span>
            <span class="text-xs text-neutral-400">/ {{ summaryStats.totalDockerCount }} 运行</span>
          </div>
        </div>
      </div>

      <!-- 3. Avg CPU Load -->
      <div class="card-base p-3.5 flex items-center gap-3">
        <div class="w-9 h-9 rounded-xl bg-purple-500/10 text-purple-600 dark:text-purple-400 flex items-center justify-center flex-shrink-0">
          <Cpu class="w-4 h-4" />
        </div>
        <div class="min-w-0">
          <div class="text-[11px] text-neutral-500 dark:text-neutral-400 font-medium">平均 CPU 负荷</div>
          <div class="flex items-baseline gap-1.5 mt-0.5 font-mono">
            <span class="text-base font-bold text-neutral-900 dark:text-white">{{ summaryStats.avgCpu }}%</span>
          </div>
        </div>
      </div>

      <!-- 4. Avg Memory Usage -->
      <div class="card-base p-3.5 flex items-center gap-3">
        <div class="w-9 h-9 rounded-xl bg-amber-500/10 text-amber-600 dark:text-amber-400 flex items-center justify-center flex-shrink-0">
          <Activity class="w-4 h-4" />
        </div>
        <div class="min-w-0">
          <div class="text-[11px] text-neutral-500 dark:text-neutral-400 font-medium">平均内存占用</div>
          <div class="flex items-baseline gap-1.5 mt-0.5 font-mono">
            <span class="text-base font-bold text-neutral-900 dark:text-white">{{ summaryStats.avgMemPercent }}%</span>
          </div>
        </div>
      </div>
    </div>

    <!-- Server Cards Matrix Grid -->
    <div class="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 gap-4">
      <div 
        v-for="server in servers" 
        :key="server.id"
        class="card-base p-4 flex flex-col justify-between transition-all duration-200 hover:shadow-md hover:border-neutral-300 dark:hover:border-neutral-700"
        :class="{ 'opacity-85 ring-1 ring-neutral-200 dark:ring-neutral-800': !metricsMap[server.id]?.online && !metricsMap[server.id]?.loading }"
      >
        <!-- Top Bar: Title, Local Badge, Status & Actions -->
        <div>
          <div class="flex items-start justify-between gap-2">
            <div class="min-w-0">
              <div class="flex items-center gap-2">
                <span class="font-bold text-sm text-neutral-900 dark:text-white truncate font-sans" :title="server.name">
                  {{ server.name }}
                </span>
                <span 
                  v-if="server.isLocal"
                  class="px-1.5 py-0.2 rounded text-[10px] font-mono font-semibold bg-neutral-100 dark:bg-neutral-800 text-neutral-600 dark:text-neutral-400 border border-neutral-200 dark:border-neutral-700/60"
                >
                  本机
                </span>
              </div>
              <p class="text-[11px] text-neutral-400 font-mono mt-0.5 truncate flex items-center gap-1" :title="server.url">
                <span>{{ server.url }}</span>
              </p>
            </div>

            <!-- Online / Offline Ping Status & Menu -->
            <div class="flex items-center gap-1.5 flex-shrink-0">
              <!-- Online State Indicator -->
              <span 
                v-if="metricsMap[server.id]?.online"
                class="inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-[10px] font-mono font-medium bg-emerald-500/10 text-emerald-600 dark:text-emerald-400 border border-emerald-500/20"
                :title="`网络往返延迟: ${metricsMap[server.id]?.latency}ms`"
              >
                <span class="w-1.5 h-1.5 rounded-full bg-emerald-500 animate-pulse"></span>
                <span>{{ metricsMap[server.id]?.latency }}ms</span>
              </span>

              <span 
                v-else-if="metricsMap[server.id]?.loading"
                class="inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-[10px] font-mono text-neutral-500 bg-neutral-100 dark:bg-neutral-800"
              >
                <RefreshCw class="w-2.5 h-2.5 animate-spin" />
                <span>探测中</span>
              </span>

              <span 
                v-else
                class="inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-[10px] font-mono font-medium bg-rose-500/10 text-rose-600 dark:text-rose-400 border border-rose-500/20"
                :title="metricsMap[server.id]?.error || '节点连接失败'"
              >
                <span class="w-1.5 h-1.5 rounded-full bg-rose-500"></span>
                <span>离线</span>
              </span>

              <!-- Edit & Delete Buttons -->
              <button
                @click="openAddServerModal(server)"
                class="p-1 rounded text-neutral-400 hover:text-neutral-700 dark:hover:text-neutral-200 hover:bg-neutral-100 dark:hover:bg-neutral-800 transition-colors"
                title="编辑节点配置"
              >
                <Edit3 class="w-3.5 h-3.5" />
              </button>
              <button
                v-if="!server.isLocal"
                @click="deleteServer(server)"
                class="p-1 rounded text-neutral-400 hover:text-rose-600 dark:hover:text-rose-400 hover:bg-rose-50 dark:hover:bg-rose-950 transition-colors"
                title="移除节点"
              >
                <Trash2 class="w-3.5 h-3.5" />
              </button>
            </div>
          </div>

          <!-- Remark Tag if any -->
          <div v-if="server.remark" class="text-[11px] text-neutral-500 dark:text-neutral-400 mt-1 italic">
            {{ server.remark }}
          </div>

          <!-- Metric Meters Section -->
          <div class="mt-4 space-y-2.5 pt-3 border-t border-neutral-100 dark:border-neutral-800/80">
            <!-- CPU Load Bar -->
            <div>
              <div class="flex items-center justify-between text-[11px] font-mono mb-1">
                <span class="text-neutral-500 dark:text-neutral-400 flex items-center gap-1">
                  <Cpu class="w-3 h-3 text-purple-500" />
                  <span>CPU 负载</span>
                </span>
                <span class="font-bold text-neutral-800 dark:text-neutral-200">
                  {{ metricsMap[server.id]?.online ? `${metricsMap[server.id]?.cpuPercent?.toFixed(1)}%` : '-' }}
                </span>
              </div>
              <div class="w-full bg-neutral-100 dark:bg-neutral-800 rounded-full h-1.5 overflow-hidden">
                <div 
                  class="h-full rounded-full transition-all duration-300"
                  :class="[
                    (metricsMap[server.id]?.cpuPercent || 0) > 85 ? 'bg-rose-500' : (metricsMap[server.id]?.cpuPercent || 0) > 60 ? 'bg-amber-500' : 'bg-purple-500'
                  ]"
                  :style="{ width: `${Math.min(100, metricsMap[server.id]?.cpuPercent || 0)}%` }"
                ></div>
              </div>
            </div>

            <!-- Memory Bar -->
            <div>
              <div class="flex items-center justify-between text-[11px] font-mono mb-1">
                <span class="text-neutral-500 dark:text-neutral-400 flex items-center gap-1">
                  <Activity class="w-3 h-3 text-blue-500" />
                  <span>内存用量</span>
                </span>
                <span class="font-bold text-neutral-800 dark:text-neutral-200">
                  <template v-if="metricsMap[server.id]?.online && metricsMap[server.id]?.memory?.total">
                    {{ formatBytes(metricsMap[server.id].memory.used) }} / {{ formatBytes(metricsMap[server.id].memory.total) }}
                    <span class="text-neutral-400 text-[10px]">({{ metricsMap[server.id].memory.usedPercent?.toFixed(0) }}%)</span>
                  </template>
                  <template v-else>-</template>
                </span>
              </div>
              <div class="w-full bg-neutral-100 dark:bg-neutral-800 rounded-full h-1.5 overflow-hidden">
                <div 
                  class="h-full rounded-full bg-blue-500 transition-all duration-300"
                  :style="{ width: `${Math.min(100, metricsMap[server.id]?.memory?.usedPercent || 0)}%` }"
                ></div>
              </div>
            </div>

            <!-- Disk Bar -->
            <div>
              <div class="flex items-center justify-between text-[11px] font-mono mb-1">
                <span class="text-neutral-500 dark:text-neutral-400 flex items-center gap-1">
                  <HardDrive class="w-3 h-3 text-emerald-500" />
                  <span>磁盘根目录</span>
                </span>
                <span class="font-bold text-neutral-800 dark:text-neutral-200">
                  <template v-if="metricsMap[server.id]?.online && metricsMap[server.id]?.disk?.total">
                    {{ formatBytes(metricsMap[server.id].disk.used) }} / {{ formatBytes(metricsMap[server.id].disk.total) }}
                    <span class="text-neutral-400 text-[10px]">({{ metricsMap[server.id].disk.usedPercent?.toFixed(0) }}%)</span>
                  </template>
                  <template v-else>-</template>
                </span>
              </div>
              <div class="w-full bg-neutral-100 dark:bg-neutral-800 rounded-full h-1.5 overflow-hidden">
                <div 
                  class="h-full rounded-full bg-emerald-500 transition-all duration-300"
                  :style="{ width: `${Math.min(100, metricsMap[server.id]?.disk?.usedPercent || 0)}%` }"
                ></div>
              </div>
            </div>
          </div>

          <!-- Docker & System Meta Badges -->
          <div class="flex items-center justify-between gap-2 mt-3 pt-2 text-[11px] font-mono text-neutral-500 dark:text-neutral-400">
            <!-- Docker status -->
            <div class="flex items-center gap-1">
              <Boxes class="w-3 h-3 text-neutral-400" />
              <template v-if="metricsMap[server.id]?.docker?.available">
                <span>Docker: </span>
                <span class="font-bold text-neutral-800 dark:text-neutral-200">
                  {{ metricsMap[server.id].docker.runningCount }}/{{ metricsMap[server.id].docker.totalCount }}
                </span>
              </template>
              <template v-else>
                <span>Docker: 未就绪</span>
              </template>
            </div>

            <!-- Host Uptime -->
            <div v-if="metricsMap[server.id]?.host?.uptime" class="flex items-center gap-1" :title="`系统启动时间: ${metricsMap[server.id].host.bootTime}`">
              <Clock class="w-3 h-3 text-neutral-400" />
              <span>{{ formatUptime(metricsMap[server.id].host.uptime) }}</span>
            </div>
          </div>
        </div>

        <!-- Card Bottom Footer: Version & Direct Jump Action -->
        <div class="mt-4 pt-3 border-t border-neutral-100 dark:border-neutral-800/80 flex items-center justify-between gap-2">
          <!-- Version Info & Upgrade Trigger (Reserved Style) -->
          <div class="flex items-center gap-1.5">
            <span class="text-[10px] font-mono font-semibold px-1.5 py-0.5 rounded bg-neutral-100 dark:bg-neutral-800 text-neutral-600 dark:text-neutral-400 border border-neutral-200 dark:border-neutral-700/60">
              {{ metricsMap[server.id]?.version || 'v0.1.0' }}
            </span>
            <button
              @click="openUpgrade(server)"
              class="text-[10px] font-medium text-indigo-600 dark:text-indigo-400 hover:underline inline-flex items-center gap-0.5"
              title="检查版本与一键同步升级 (预留)"
            >
              <Sparkles class="w-2.5 h-2.5" />
              <span>同步升级</span>
            </button>
          </div>

          <!-- Direct Access / Jump Button -->
          <button
            @click="jumpToServer(server)"
            class="inline-flex items-center gap-1 px-2.5 py-1 rounded-lg text-xs font-semibold bg-neutral-100 dark:bg-neutral-800 hover:bg-indigo-500 hover:text-white dark:hover:bg-indigo-600 dark:hover:text-white text-neutral-700 dark:text-neutral-300 transition-colors cursor-pointer group/btn shadow-sm"
            :title="`在新标签页打开 ${server.name} 的管理控制台`"
          >
            <span>直达管理</span>
            <ExternalLink class="w-3 h-3 opacity-60 group-hover/btn:opacity-100 transition-opacity" />
          </button>
        </div>
      </div>
    </div>

    <!-- Empty State -->
    <div v-if="servers.length === 0" class="card-base p-12 text-center">
      <Server class="w-12 h-12 text-neutral-400 mx-auto mb-3 opacity-60" />
      <h3 class="text-sm font-bold text-neutral-900 dark:text-white">暂无服务器节点</h3>
      <p class="text-xs text-neutral-500 dark:text-neutral-400 mt-1 max-w-sm mx-auto">
        点击右上角「添加服务器」将您的远程服务器、VPS 或家庭 NAS 纳入矩阵管理大屏。
      </p>
      <button
        @click="openAddServerModal()"
        class="mt-4 inline-flex items-center gap-1.5 px-4 py-2 rounded-lg text-xs font-semibold bg-neutral-900 dark:bg-neutral-100 text-white dark:text-neutral-950 hover:bg-neutral-800 dark:hover:bg-white transition-colors"
      >
        <Plus class="w-3.5 h-3.5" />
        <span>添加第一台服务器</span>
      </button>
    </div>

    <!-- Modal 1: Add / Edit Server Modal -->
    <Teleport to="body">
      <Transition
        enter-active-class="transition duration-200 ease-out"
        enter-from-class="opacity-0 scale-95"
        enter-to-class="opacity-100 scale-100"
        leave-active-class="transition duration-150 ease-in"
        leave-from-class="opacity-100 scale-100"
        leave-to-class="opacity-0 scale-95"
      >
        <div v-if="showAddModal" class="fixed inset-0 z-50 flex items-center justify-center p-4">
          <!-- Backdrop -->
          <div class="fixed inset-0 bg-black/60 backdrop-blur-sm" @click="closeAddModal"></div>

          <!-- Dialog Window -->
          <div class="relative w-full max-w-md card-base bg-white dark:bg-neutral-900 p-6 shadow-2xl border border-neutral-200 dark:border-neutral-800 rounded-2xl z-10 font-sans">
            <!-- Header -->
            <div class="flex items-center justify-between pb-3 border-b border-neutral-100 dark:border-neutral-800">
              <div class="flex items-center gap-2">
                <Server class="w-4 h-4 text-indigo-500" />
                <h3 class="font-bold text-sm text-neutral-900 dark:text-white">
                  {{ editingServer ? '编辑服务器节点' : '添加服务器节点' }}
                </h3>
              </div>
              <button 
                @click="closeAddModal"
                class="p-1 rounded-lg text-neutral-400 hover:text-neutral-700 dark:hover:text-neutral-200 hover:bg-neutral-100 dark:hover:bg-neutral-800 transition-colors"
              >
                <X class="w-4 h-4" />
              </button>
            </div>

            <!-- Form Body -->
            <form @submit.prevent="handleSaveServer" class="mt-4 space-y-4 text-xs">
              <div>
                <label class="block font-medium text-neutral-700 dark:text-neutral-300 mb-1">
                  服务器名称 / 标识 <span class="text-rose-500">*</span>
                </label>
                <input
                  v-model="serverForm.name"
                  type="text"
                  required
                  placeholder="例如: 🇭🇰 香港 VPS / 🏠 家用 NAS"
                  class="w-full px-3 py-2 rounded-lg bg-neutral-50 dark:bg-neutral-950 border border-neutral-200 dark:border-neutral-800 text-neutral-900 dark:text-white placeholder-neutral-400 focus:outline-none focus:ring-1 focus:ring-indigo-500 text-xs"
                />
              </div>

              <div>
                <label class="block font-medium text-neutral-700 dark:text-neutral-300 mb-1">
                  访问地址 (URL) <span class="text-rose-500">*</span>
                </label>
                <div class="flex items-center gap-2">
                  <input
                    v-model="serverForm.url"
                    type="text"
                    required
                    placeholder="http://192.168.1.100:9999 或 https://hk.domain.com"
                    class="w-full px-3 py-2 rounded-lg bg-neutral-50 dark:bg-neutral-950 border border-neutral-200 dark:border-neutral-800 text-neutral-900 dark:text-white placeholder-neutral-400 font-mono focus:outline-none focus:ring-1 focus:ring-indigo-500 text-xs"
                  />
                  <button
                    type="button"
                    @click="testConnection"
                    :disabled="testState.loading"
                    class="px-3 py-2 rounded-lg bg-neutral-100 dark:bg-neutral-800 hover:bg-neutral-200 dark:hover:bg-neutral-700 text-neutral-700 dark:text-neutral-300 font-medium whitespace-nowrap transition-colors flex-shrink-0"
                  >
                    <RefreshCw v-if="testState.loading" class="w-3.5 h-3.5 animate-spin" />
                    <span v-else>测试</span>
                  </button>
                </div>
                <!-- Test Result Feedback -->
                <div v-if="testState.message" class="mt-1.5 text-[11px] flex items-center gap-1 font-mono" :class="testState.success ? 'text-emerald-500' : 'text-rose-500'">
                  <Check v-if="testState.success" class="w-3 h-3" />
                  <AlertCircle v-else class="w-3 h-3" />
                  <span>{{ testState.message }}</span>
                </div>
              </div>

              <div>
                <label class="block font-medium text-neutral-700 dark:text-neutral-300 mb-1">
                  备注信息 (可选)
                </label>
                <input
                  v-model="serverForm.remark"
                  type="text"
                  placeholder="例如: 生产代理节点 / 每日备份"
                  class="w-full px-3 py-2 rounded-lg bg-neutral-50 dark:bg-neutral-950 border border-neutral-200 dark:border-neutral-800 text-neutral-900 dark:text-white placeholder-neutral-400 focus:outline-none focus:ring-1 focus:ring-indigo-500 text-xs"
                />
              </div>

              <!-- Action Footer -->
              <div class="flex items-center justify-end gap-2 pt-4 border-t border-neutral-100 dark:border-neutral-800">
                <button
                  type="button"
                  @click="closeAddModal"
                  class="px-3.5 py-1.5 rounded-lg text-neutral-600 dark:text-neutral-300 hover:bg-neutral-100 dark:hover:bg-neutral-800 transition-colors"
                >
                  取消
                </button>
                <button
                  type="submit"
                  class="px-4 py-1.5 rounded-lg bg-indigo-600 hover:bg-indigo-500 text-white font-semibold transition-colors shadow-sm"
                >
                  {{ editingServer ? '保存修改' : '确认添加' }}
                </button>
              </div>
            </form>
          </div>
        </div>
      </Transition>
    </Teleport>

    <!-- Modal 2: Sync / Export / Import Config Modal -->
    <Teleport to="body">
      <Transition
        enter-active-class="transition duration-200 ease-out"
        enter-from-class="opacity-0 scale-95"
        enter-to-class="opacity-100 scale-100"
        leave-active-class="transition duration-150 ease-in"
        leave-from-class="opacity-100 scale-100"
        leave-to-class="opacity-0 scale-95"
      >
        <div v-if="showExportModal" class="fixed inset-0 z-50 flex items-center justify-center p-4">
          <div class="fixed inset-0 bg-black/60 backdrop-blur-sm" @click="showExportModal = false"></div>

          <div class="relative w-full max-w-lg card-base bg-white dark:bg-neutral-900 p-6 shadow-2xl border border-neutral-200 dark:border-neutral-800 rounded-2xl z-10 font-sans">
            <div class="flex items-center justify-between pb-3 border-b border-neutral-100 dark:border-neutral-800">
              <div class="flex items-center gap-2">
                <UploadCloud class="w-4 h-4 text-blue-500" />
                <h3 class="font-bold text-sm text-neutral-900 dark:text-white">配置同步与备份</h3>
              </div>
              <button 
                @click="showExportModal = false"
                class="p-1 rounded-lg text-neutral-400 hover:text-neutral-700 dark:hover:text-neutral-200"
              >
                <X class="w-4 h-4" />
              </button>
            </div>

            <div class="mt-4 space-y-3 text-xs">
              <p class="text-neutral-500 dark:text-neutral-400 leading-relaxed">
                服务器矩阵配置保存在当前浏览器的 LocalStorage 中。您可一键复制配置，在其他设备或新浏览器中直接粘贴导入：
              </p>

              <textarea
                v-model="importExportJson"
                rows="7"
                class="w-full p-3 rounded-lg bg-neutral-50 dark:bg-neutral-950 border border-neutral-200 dark:border-neutral-800 text-neutral-900 dark:text-white font-mono text-[11px] focus:outline-none focus:ring-1 focus:ring-indigo-500 resize-none"
              ></textarea>

              <div class="flex items-center justify-between gap-2 pt-2">
                <button
                  type="button"
                  @click="copyExportJson"
                  class="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-neutral-100 dark:bg-neutral-800 hover:bg-neutral-200 dark:hover:bg-neutral-700 text-neutral-700 dark:text-neutral-300 font-medium transition-colors"
                >
                  <Check v-if="copySuccess" class="w-3.5 h-3.5 text-emerald-500" />
                  <Copy v-else class="w-3.5 h-3.5" />
                  <span>{{ copySuccess ? '已复制' : '复制 JSON 配置' }}</span>
                </button>

                <div class="flex items-center gap-2">
                  <button
                    type="button"
                    @click="showExportModal = false"
                    class="px-3 py-1.5 rounded-lg text-neutral-600 dark:text-neutral-300 hover:bg-neutral-100 dark:hover:bg-neutral-800"
                  >
                    关闭
                  </button>
                  <button
                    type="button"
                    @click="handleImportJson"
                    class="px-4 py-1.5 rounded-lg bg-blue-600 hover:bg-blue-500 text-white font-semibold shadow-sm transition-colors"
                  >
                    导入当前配置
                  </button>
                </div>
              </div>
            </div>
          </div>
        </div>
      </Transition>
    </Teleport>

    <!-- Modal 3: Version Upgrade Placeholder Modal (预留样式) -->
    <Teleport to="body">
      <Transition
        enter-active-class="transition duration-200 ease-out"
        enter-from-class="opacity-0 scale-95"
        enter-to-class="opacity-100 scale-100"
        leave-active-class="transition duration-150 ease-in"
        leave-from-class="opacity-100 scale-100"
        leave-to-class="opacity-0 scale-95"
      >
        <div v-if="showUpgradeModal" class="fixed inset-0 z-50 flex items-center justify-center p-4">
          <div class="fixed inset-0 bg-black/60 backdrop-blur-sm" @click="showUpgradeModal = false"></div>

          <div class="relative w-full max-w-md card-base bg-white dark:bg-neutral-900 p-6 shadow-2xl border border-neutral-200 dark:border-neutral-800 rounded-2xl z-10 font-sans">
            <div class="flex items-center justify-between pb-3 border-b border-neutral-100 dark:border-neutral-800">
              <div class="flex items-center gap-2">
                <Sparkles class="w-4 h-4 text-indigo-500" />
                <h3 class="font-bold text-sm text-neutral-900 dark:text-white">
                  版本同步与升级 · {{ selectedUpgradeNode?.name }}
                </h3>
              </div>
              <button 
                @click="showUpgradeModal = false"
                class="p-1 rounded-lg text-neutral-400 hover:text-neutral-700 dark:hover:text-neutral-200"
              >
                <X class="w-4 h-4" />
              </button>
            </div>

            <div class="mt-4 space-y-4 text-xs">
              <!-- Version comparison -->
              <div class="flex items-center justify-between p-3 rounded-xl bg-neutral-50 dark:bg-neutral-950 border border-neutral-200/60 dark:border-neutral-800/60 font-mono">
                <div>
                  <div class="text-[10px] text-neutral-400">当前运行版本</div>
                  <div class="text-sm font-bold text-neutral-800 dark:text-neutral-200">v0.1.0</div>
                </div>
                <div class="text-neutral-400">➔</div>
                <div>
                  <div class="text-[10px] text-neutral-400">最新发行版本</div>
                  <div class="text-sm font-bold text-emerald-500">v0.1.0 (已是最新)</div>
                </div>
              </div>

              <!-- Feature Highlights -->
              <div class="space-y-2 text-neutral-600 dark:text-neutral-300">
                <div class="font-semibold text-neutral-900 dark:text-white flex items-center gap-1.5">
                  <ShieldCheck class="w-4 h-4 text-emerald-500" />
                  <span>全网节点版本同步功能已就绪</span>
                </div>
                <p class="text-[11px] text-neutral-500 dark:text-neutral-400 leading-relaxed">
                  当前节点运行状态良好。后续版本将支持一键远程 OTA 二进制热替换与版本跨机自动批量同步更新。
                </p>
              </div>

              <!-- Action -->
              <div class="pt-3 border-t border-neutral-100 dark:border-neutral-800 flex justify-end gap-2">
                <button
                  type="button"
                  @click="showUpgradeModal = false"
                  class="px-4 py-1.5 rounded-lg bg-neutral-900 dark:bg-neutral-100 text-white dark:text-neutral-950 font-semibold transition-colors"
                >
                  我知道了
                </button>
              </div>
            </div>
          </div>
        </div>
      </Transition>
    </Teleport>
  </div>
</template>
