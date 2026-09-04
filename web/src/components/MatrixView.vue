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
  Trash2, 
  Edit3, 
  Copy, 
  Check, 
  AlertCircle, 
  UploadCloud, 
  Radio,
  X
} from 'lucide-vue-next'
import { formatBytes, getAuthToken } from '../api/client'

const emit = defineEmits(['notify'])

const STORAGE_KEY = 'easypanel_matrix_servers'
const OLD_STORAGE_KEY = 'finalpanel_matrix_servers'

// Servers list in localStorage
const servers = ref([])
const metricsMap = ref({}) // key: server.id -> { online, latency, cpu, memory, disk, host, docker, loading, error, lastUpdated }
const isRefreshing = ref(false)
let refreshTimer = null

// Modals
const showAddModal = ref(false)
const showExportModal = ref(false)
const editingServer = ref(null)

// Form state
const serverForm = ref({
  id: '',
  name: '',
  url: '',
  token: '',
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
    const raw = localStorage.getItem(STORAGE_KEY) || localStorage.getItem(OLD_STORAGE_KEY)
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
    window.dispatchEvent(new Event('easypanel_servers_updated'))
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

  const headers = { 'Accept': 'application/json' }
  const token = server.isLocal ? getAuthToken() : (server.token || '')
  if (token) {
    headers['Authorization'] = `Bearer ${token}`
  }

  try {
    // 1. Fetch system overview (CPU, Memory, Disks, Host, Load)
    const statsPromise = fetch(`${targetUrl}/api/system/overview`, { 
      signal: controller.signal,
      headers
    }).then(r => {
      if (!r.ok) throw new Error(`HTTP ${r.status}`)
      return r.json()
    })

    // 2. Fetch Docker overview
    const dockerPromise = fetch(`${targetUrl}/api/docker/overview`, { 
      signal: controller.signal,
      headers
    }).then(r => r.ok ? r.json() : null).catch(() => null)

    const [stats, docker] = await Promise.all([statsPromise, dockerPromise])
    clearTimeout(timeoutId)

    const latency = Math.round(performance.now() - t0)

    // CPU Percent calculation
    let cpuPct = 0
    if (stats.cpu && typeof stats.cpu.totalPercent === 'number') {
      cpuPct = stats.cpu.totalPercent
    } else if (typeof stats.cpuPercent === 'number') {
      cpuPct = stats.cpuPercent
    }

    // Disk calculation
    let primaryDisk = { used: 0, total: 0, usedPercent: 0 }
    if (stats.disks && Array.isArray(stats.disks) && stats.disks.length > 0) {
      primaryDisk = stats.disks[0]
    } else if (stats.disk) {
      primaryDisk = stats.disk
    }

    metricsMap.value[id] = {
      online: true,
      latency,
      loading: false,
      error: null,
      cpuPercent: cpuPct,
      memory: stats.memory || {},
      disk: primaryDisk,
      host: stats.host || {},
      docker: docker || { totalCount: 0, runningCount: 0, available: false },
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
      token: serverToEdit.token || '',
      remark: serverToEdit.remark || ''
    }
  } else {
    editingServer.value = null
    serverForm.value = {
      id: 'node-' + Date.now().toString(36),
      name: '',
      url: '',
      token: '',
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

  const headers = { 'Accept': 'application/json' }
  if (serverForm.value.token) {
    headers['Authorization'] = `Bearer ${serverForm.value.token}`
  }

  try {
    const res = await fetch(`${url}/api/system/overview`, { 
      signal: controller.signal,
      headers
    })
    clearTimeout(timeoutId)
    if (!res.ok) throw new Error(`HTTP ${res.status}`)
    const data = await res.json()
    const rtt = Math.round(performance.now() - t0)
    testState.value = {
      loading: false,
      success: true,
      message: `连接成功! 延迟: ${rtt}ms (${data.host?.hostname || 'easyPanel 节点'})`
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
  const token = serverForm.value.token?.trim() || ''

  if (editingServer.value) {
    // Update existing
    const idx = servers.value.findIndex(s => s.id === editingServer.value.id)
    if (idx !== -1) {
      servers.value[idx] = {
        ...servers.value[idx],
        name,
        url,
        token,
        remark: serverForm.value.remark.trim()
      }
    }
    emit('notify', { message: `已更新服务器「${name}」`, type: 'success' })
  } else {
    // Create new
    const newServer = {
      id: serverForm.value.id || ('node-' + Date.now().toString(36)),
      name,
      url,
      token,
      isLocal: false,
      remark: serverForm.value.remark.trim()
    }
    servers.value.push(newServer)
    emit('notify', { message: `已添加服务器「${name}」`, type: 'success' })
  }

  saveServers()
  closeAddModal()
  refreshAllServers()
}

// Delete confirmation modal state
const showDeleteModal = ref(false)
const serverToDelete = ref(null)

function promptDeleteServer(server) {
  serverToDelete.value = server
  showDeleteModal.value = true
}

function confirmDeleteServer() {
  if (!serverToDelete.value) return
  const s = serverToDelete.value
  servers.value = servers.value.filter(item => item.id !== s.id)
  delete metricsMap.value[s.id]
  saveServers()
  showDeleteModal.value = false
  emit('notify', { message: `已移除服务器「${s.name}」`, type: 'info' })
  serverToDelete.value = null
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
  <div class="space-y-6 font-sans">
    <!-- Top Header & Actions -->
    <div class="flex flex-col sm:flex-row sm:items-center justify-between gap-4 pb-2 border-b border-neutral-200/80 dark:border-neutral-800/80">
      <div>
        <div class="flex items-center gap-2.5">
          <div class="w-8 h-8 rounded-lg bg-indigo-500/10 text-indigo-600 dark:text-indigo-400 flex items-center justify-center">
            <Server class="w-4 h-4" />
          </div>
          <div>
            <h1 class="text-lg font-bold text-neutral-900 dark:text-white tracking-tight">服务器矩阵</h1>
            <p class="text-xs text-neutral-500 dark:text-neutral-400">多节点探针监控与统一运维矩阵</p>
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

    <!-- Server Matrix Large List Table -->
    <div class="card-base overflow-hidden">
      <div class="overflow-x-auto">
        <table class="w-full text-left text-xs border-collapse">
          <!-- Table Header -->
          <thead class="bg-neutral-50/80 dark:bg-neutral-950/80 text-neutral-400 font-medium border-b border-neutral-200 dark:border-neutral-800 whitespace-nowrap">
            <tr>
              <th class="py-3 px-4 min-w-[220px]">
                <div class="flex items-center gap-1.5">
                  <Server class="w-3.5 h-3.5 text-neutral-400" />
                  <span>服务器节点</span>
                </div>
              </th>
              <th class="py-3 px-4 w-28">
                <div class="flex items-center gap-1.5">
                  <Radio class="w-3.5 h-3.5 text-neutral-400" />
                  <span>网络状态</span>
                </div>
              </th>
              <th class="py-3 px-4 w-44">
                <div class="flex items-center gap-1.5">
                  <Cpu class="w-3.5 h-3.5 text-purple-500" />
                  <span>CPU 负载</span>
                </div>
              </th>
              <th class="py-3 px-4 w-52">
                <div class="flex items-center gap-1.5">
                  <Activity class="w-3.5 h-3.5 text-blue-500" />
                  <span>内存用量</span>
                </div>
              </th>
              <th class="py-3 px-4 w-48">
                <div class="flex items-center gap-1.5">
                  <HardDrive class="w-3.5 h-3.5 text-emerald-500" />
                  <span>磁盘占用</span>
                </div>
              </th>
              <th class="py-3 px-4 w-36">
                <div class="flex items-center gap-1.5">
                  <Boxes class="w-3.5 h-3.5 text-amber-500" />
                  <span>Docker 容器</span>
                </div>
              </th>
              <th class="py-3 px-4 text-right w-24">操作</th>
            </tr>
          </thead>

          <!-- Table Body -->
          <tbody class="divide-y divide-neutral-100 dark:divide-neutral-800/60 font-mono">
            <tr 
              v-for="server in servers" 
              :key="server.id"
              class="hover:bg-neutral-50/80 dark:hover:bg-neutral-800/30 transition-colors group"
              :class="{ 'opacity-70 bg-neutral-50/30 dark:bg-neutral-900/30': !metricsMap[server.id]?.online && !metricsMap[server.id]?.loading }"
            >
              <!-- 1. Server Node Name & Clickable Link -->
              <td class="py-3 px-4 font-sans">
                <div class="flex items-center gap-2.5">
                  <div 
                    @click="jumpToServer(server)"
                    class="w-8 h-8 rounded-lg flex items-center justify-center flex-shrink-0 transition-colors cursor-pointer"
                    :class="metricsMap[server.id]?.online ? 'bg-indigo-500/10 text-indigo-600 dark:text-indigo-400 hover:bg-indigo-500/20' : 'bg-neutral-200 dark:bg-neutral-800 text-neutral-400'"
                    :title="`在新标签页打开 ${server.name}`"
                  >
                    <Server class="w-4 h-4" />
                  </div>
                  <div class="min-w-0">
                    <div class="flex items-center gap-1.5 flex-wrap">
                      <!-- Clickable Node Name with hover effect -->
                      <button 
                        @click="jumpToServer(server)"
                        class="font-bold text-neutral-900 dark:text-white truncate hover:text-indigo-600 dark:hover:text-indigo-400 transition-colors flex items-center gap-1 group/name cursor-pointer text-left" 
                        :title="`点击在新标签页直达「${server.name}」`"
                      >
                        <span class="hover:underline">{{ server.name }}</span>
                        <ExternalLink class="w-3 h-3 text-neutral-400 opacity-40 group-hover/name:opacity-100 transition-opacity flex-shrink-0" />
                      </button>
                      <span 
                        v-if="server.isLocal"
                        class="px-1.5 py-0.2 rounded text-[10px] font-mono font-semibold bg-neutral-200 dark:bg-neutral-800 text-neutral-600 dark:text-neutral-400 border border-neutral-300/40 dark:border-neutral-700/40"
                      >
                        本机
                      </span>
                      <span v-if="metricsMap[server.id]?.host?.hostname && metricsMap[server.id]?.host?.hostname !== server.name" class="text-[10px] text-neutral-400 font-mono">
                        ({{ metricsMap[server.id]?.host?.hostname }})
                      </span>
                    </div>
                    <div class="text-[11px] text-neutral-400 font-mono truncate mt-0.5 flex items-center gap-1.5" :title="server.url">
                      <span>{{ server.url }}</span>
                      <span v-if="server.remark" class="text-neutral-500 italic">· {{ server.remark }}</span>
                    </div>
                  </div>
                </div>
              </td>

              <!-- 2. Status & Latency -->
              <td class="py-3 px-4 whitespace-nowrap">
                <span 
                  v-if="metricsMap[server.id]?.online"
                  class="inline-flex items-center gap-1.5 px-2 py-0.5 rounded-full text-[11px] font-mono font-medium bg-emerald-500/10 text-emerald-600 dark:text-emerald-400 border border-emerald-500/20"
                >
                  <span class="w-1.5 h-1.5 rounded-full bg-emerald-500 animate-pulse"></span>
                  <span>{{ metricsMap[server.id]?.latency }}ms</span>
                </span>

                <span 
                  v-else-if="metricsMap[server.id]?.loading"
                  class="inline-flex items-center gap-1.5 px-2 py-0.5 rounded-full text-[11px] font-mono text-neutral-500 bg-neutral-100 dark:bg-neutral-800"
                >
                  <RefreshCw class="w-3 h-3 animate-spin" />
                  <span>探测中</span>
                </span>

                <span 
                  v-else
                  class="inline-flex items-center gap-1.5 px-2 py-0.5 rounded-full text-[11px] font-mono font-medium bg-rose-500/10 text-rose-600 dark:text-rose-400 border border-rose-500/20"
                  :title="metricsMap[server.id]?.error || '节点连接失败'"
                >
                  <span class="w-1.5 h-1.5 rounded-full bg-rose-500"></span>
                  <span>离线</span>
                </span>
              </td>

              <!-- 3. CPU Load -->
              <td class="py-3 px-4 whitespace-nowrap">
                <div v-if="metricsMap[server.id]?.online" class="space-y-1">
                  <div class="flex items-center justify-between text-[11px]">
                    <span class="font-bold text-neutral-800 dark:text-neutral-200">
                      {{ metricsMap[server.id]?.cpuPercent?.toFixed(1) }}%
                    </span>
                    <span class="text-[10px] text-neutral-400">
                      {{ metricsMap[server.id]?.host?.cpuCores ? `${metricsMap[server.id].host.cpuCores}核` : '' }}
                    </span>
                  </div>
                  <div class="w-28 bg-neutral-200/80 dark:bg-neutral-800 rounded-full h-1.5 overflow-hidden">
                    <div 
                      class="h-full rounded-full transition-all duration-300"
                      :class="[
                        (metricsMap[server.id]?.cpuPercent || 0) > 85 ? 'bg-rose-500' : (metricsMap[server.id]?.cpuPercent || 0) > 60 ? 'bg-amber-500' : 'bg-purple-500'
                      ]"
                      :style="{ width: `${Math.min(100, metricsMap[server.id]?.cpuPercent || 0)}%` }"
                    ></div>
                  </div>
                </div>
                <span v-else class="text-neutral-400">-</span>
              </td>

              <!-- 4. Memory Usage -->
              <td class="py-3 px-4 whitespace-nowrap">
                <div v-if="metricsMap[server.id]?.online && metricsMap[server.id]?.memory?.total" class="space-y-1">
                  <div class="flex items-center justify-between text-[11px]">
                    <span class="font-bold text-neutral-800 dark:text-neutral-200">
                      {{ formatBytes(metricsMap[server.id].memory.used) }} / {{ formatBytes(metricsMap[server.id].memory.total) }}
                    </span>
                    <span class="text-[10px] text-neutral-400">
                      {{ metricsMap[server.id].memory.usedPercent?.toFixed(0) }}%
                    </span>
                  </div>
                  <div class="w-36 bg-neutral-200/80 dark:bg-neutral-800 rounded-full h-1.5 overflow-hidden">
                    <div 
                      class="h-full rounded-full bg-blue-500 transition-all duration-300"
                      :style="{ width: `${Math.min(100, metricsMap[server.id]?.memory?.usedPercent || 0)}%` }"
                    ></div>
                  </div>
                </div>
                <span v-else class="text-neutral-400">-</span>
              </td>

              <!-- 5. Disk Usage -->
              <td class="py-3 px-4 whitespace-nowrap">
                <div v-if="metricsMap[server.id]?.online && metricsMap[server.id]?.disk?.total" class="space-y-1">
                  <div class="flex items-center justify-between text-[11px]">
                    <span class="font-bold text-neutral-800 dark:text-neutral-200">
                      {{ formatBytes(metricsMap[server.id].disk.used) }} / {{ formatBytes(metricsMap[server.id].disk.total) }}
                    </span>
                    <span class="text-[10px] text-neutral-400">
                      {{ metricsMap[server.id].disk.usedPercent?.toFixed(0) }}%
                    </span>
                  </div>
                  <div class="w-32 bg-neutral-200/80 dark:bg-neutral-800 rounded-full h-1.5 overflow-hidden">
                    <div 
                      class="h-full rounded-full bg-emerald-500 transition-all duration-300"
                      :style="{ width: `${Math.min(100, metricsMap[server.id]?.disk?.usedPercent || 0)}%` }"
                    ></div>
                  </div>
                </div>
                <span v-else class="text-neutral-400">-</span>
              </td>

              <!-- 6. Docker Containers -->
              <td class="py-3 px-4 whitespace-nowrap">
                <template v-if="metricsMap[server.id]?.online && metricsMap[server.id]?.docker?.available">
                  <span class="inline-flex items-center gap-1.5 px-2 py-0.5 rounded text-[11px] font-mono bg-blue-500/10 text-blue-600 dark:text-blue-400 border border-blue-500/20">
                    <Boxes class="w-3 h-3 text-blue-500" />
                    <span>{{ metricsMap[server.id].docker.runningCount }}/{{ metricsMap[server.id].docker.totalCount }} 运行</span>
                  </span>
                </template>
                <template v-else-if="metricsMap[server.id]?.online">
                  <span class="text-neutral-400 text-[11px]">未就绪</span>
                </template>
                <span v-else class="text-neutral-400">-</span>
              </td>

              <!-- 7. Actions (Edit & Delete with Confirmation) -->
              <td class="py-3 px-4 text-right font-sans whitespace-nowrap">
                <div class="flex items-center justify-end gap-1">
                  <!-- Edit Button -->
                  <button
                    @click="openAddServerModal(server)"
                    class="p-1.5 rounded-lg text-neutral-500 hover:text-neutral-800 dark:text-neutral-400 dark:hover:text-neutral-100 hover:bg-neutral-100 dark:hover:bg-neutral-800 transition-colors"
                    title="编辑节点配置"
                  >
                    <Edit3 class="w-3.5 h-3.5" />
                  </button>

                  <!-- Delete Button -->
                  <button
                    @click="promptDeleteServer(server)"
                    class="p-1.5 rounded-lg text-neutral-400 hover:text-rose-600 dark:hover:text-rose-400 hover:bg-rose-50 dark:hover:bg-rose-950 transition-colors"
                    title="移除此服务器节点"
                  >
                    <Trash2 class="w-3.5 h-3.5" />
                  </button>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <!-- Modal 3: Delete Server Confirmation Modal -->
    <Teleport to="body">
      <Transition
        enter-active-class="transition duration-200 ease-out"
        enter-from-class="opacity-0 scale-95"
        enter-to-class="opacity-100 scale-100"
        leave-active-class="transition duration-150 ease-in"
        leave-from-class="opacity-100 scale-100"
        leave-to-class="opacity-0 scale-95"
      >
        <div v-if="showDeleteModal" class="fixed inset-0 z-50 flex items-center justify-center p-4">
          <div class="fixed inset-0 bg-black/15 dark:bg-black/35 backdrop-blur-md transition-all" @click="showDeleteModal = false"></div>

          <div class="relative w-full max-w-sm card-base bg-white dark:bg-neutral-900 p-6 shadow-2xl border border-neutral-200 dark:border-neutral-800 rounded-2xl z-10 font-sans">
            <div class="flex items-center gap-3 text-rose-600 dark:text-rose-400 mb-3">
              <div class="w-10 h-10 rounded-full bg-rose-500/10 flex items-center justify-center flex-shrink-0">
                <Trash2 class="w-5 h-5" />
              </div>
              <div>
                <h3 class="font-bold text-sm text-neutral-900 dark:text-white">移除服务器节点</h3>
                <p class="text-xs text-neutral-500 dark:text-neutral-400 font-mono mt-0.5 truncate max-w-[200px]">{{ serverToDelete?.name }}</p>
              </div>
            </div>

            <p class="text-xs text-neutral-600 dark:text-neutral-300 leading-relaxed">
              确定要从服务器矩阵中移除该节点吗？移除后将不再在大屏中监测该节点，但不会影响服务器本身的正常运行。
            </p>

            <div class="flex items-center justify-end gap-2 mt-5 pt-3 border-t border-neutral-100 dark:border-neutral-800">
              <button
                type="button"
                @click="showDeleteModal = false"
                class="px-3.5 py-1.5 rounded-lg text-xs text-neutral-600 dark:text-neutral-300 hover:bg-neutral-100 dark:hover:bg-neutral-800 transition-colors"
              >
                取消
              </button>
              <button
                type="button"
                @click="confirmDeleteServer"
                class="px-4 py-1.5 rounded-lg text-xs bg-rose-600 hover:bg-rose-500 text-white font-semibold shadow-sm transition-colors"
              >
                确认移除
              </button>
            </div>
          </div>
        </div>
      </Transition>
    </Teleport>

    <!-- Empty State -->
    <div v-if="servers.length === 0" class="card-base p-12 text-center">
      <Server class="w-12 h-12 text-neutral-400 mx-auto mb-3 opacity-60" />
      <h3 class="text-sm font-bold text-neutral-900 dark:text-white">暂无服务器节点</h3>
      <p class="text-xs text-neutral-500 dark:text-neutral-400 mt-1 max-w-sm mx-auto">
        点击右上角「添加服务器」将您的远程服务器、VPS 或家庭 NAS 纳入矩阵管理列表。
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
          <div class="fixed inset-0 bg-black/15 dark:bg-black/35 backdrop-blur-md transition-all" @click="closeAddModal"></div>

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
                  placeholder="例如: 香港 VPS / 家用 NAS"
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
                  访问凭据 / Token (可选)
                </label>
                <input
                  v-model="serverForm.token"
                  type="password"
                  placeholder="若目标节点开启了安全保护，请填入访问 Token"
                  class="w-full px-3 py-2 rounded-lg bg-neutral-50 dark:bg-neutral-950 border border-neutral-200 dark:border-neutral-800 text-neutral-900 dark:text-white placeholder-neutral-400 font-mono focus:outline-none focus:ring-1 focus:ring-indigo-500 text-xs"
                />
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
          <div class="fixed inset-0 bg-black/15 dark:bg-black/35 backdrop-blur-md transition-all" @click="showExportModal = false"></div>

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
  </div>
</template>
