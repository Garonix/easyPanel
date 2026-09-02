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
  ShieldAlert,
  ChevronDown,
  ChevronRight,
  ArrowUpDown,
  ArrowUp,
  ArrowDown,
  ExternalLink,
  Zap,
  Globe,
  Database,
  Radio,
  Info,
  FolderTree,
  X
} from 'lucide-vue-next'
import { fetchPorts, fetchProcesses, killProcess, formatBytes } from '../api/client'
import PortFinder from './PortFinder.vue'
import ProcessInspectDrawer from './ProcessInspectDrawer.vue'

const emit = defineEmits(['notify'])

function openPortUrl(port, serviceType = 'web') {
  if (!port) return
  const host = window.location.hostname || '127.0.0.1'
  const url = `http://${host}:${port}`
  if (serviceType === 'tcp' || serviceType === 'db' || serviceType === 'udp' || serviceType === 'proxy') {
    emit('notify', {
      message: `端口 ${port} 为后端通讯/数据端口 (${serviceType.toUpperCase()})，正在尝试在浏览器中打开 ${url}`,
      type: 'info'
    })
  }
  window.open(url, '_blank', 'noopener,noreferrer')
}

const currentSubTab = ref('ports') // 'ports' | 'processes'

// Ports Data
const ports = ref([])
const portsLoading = ref(false)

// Process Data
const processes = ref([])
const processLoading = ref(false)

// Grouping
const enableGrouping = ref(true)
const expandedPortGroups = ref({}) // key: processName -> true/false
const expandedProcGroups = ref({}) // key: processName -> true/false

// Global Search
const searchQuery = ref('')
const isActionLoading = ref(false)
const showPortFinder = ref(false)

// Process Inspect Drawer
const isInspectOpen = ref(false)
const inspectPid = ref(null)

// 3-State Sorting for Ports Table (Default: Resource/Memory descending)
const portSortKey = ref('memoryMb')
const portSortOrder = ref('desc') // 'asc' | 'desc' | null

// 3-State Sorting for Process Table (Default: Resource/Memory descending)
const procSortKey = ref('memoryMb')
const procSortOrder = ref('desc') // 'asc' | 'desc' | null

function togglePortSort(key, defaultOrder = 'desc') {
  if (portSortKey.value !== key) {
    portSortKey.value = key
    portSortOrder.value = defaultOrder
  } else if (portSortOrder.value === defaultOrder) {
    portSortOrder.value = defaultOrder === 'desc' ? 'asc' : 'desc'
  } else if (portSortOrder.value !== null) {
    portSortKey.value = null
    portSortOrder.value = null
  } else {
    portSortKey.value = key
    portSortOrder.value = defaultOrder
  }
}

function toggleProcSort(key, defaultOrder = 'desc') {
  if (procSortKey.value !== key) {
    procSortKey.value = key
    procSortOrder.value = defaultOrder
  } else if (procSortOrder.value === defaultOrder) {
    procSortOrder.value = defaultOrder === 'desc' ? 'asc' : 'desc'
  } else if (procSortOrder.value !== null) {
    procSortKey.value = null
    procSortOrder.value = null
  } else {
    procSortKey.value = key
    procSortOrder.value = defaultOrder
  }
}

// Filtered & Grouped & Sorted Ports
// Filtered & Grouped & Sorted Ports
const processedPorts = computed(() => {
  let list = [...ports.value]
  const q = searchQuery.value.trim().toLowerCase()

  if (q) {
    list = list.filter(p => (
      String(p.port).includes(q) ||
      (p.processName && p.processName.toLowerCase().includes(q)) ||
      (p.pid && String(p.pid).includes(q)) ||
      (p.localIp && p.localIp.toLowerCase().includes(q)) ||
      (p.protocol && p.protocol.toLowerCase().includes(q))
    ))
  }

  if (enableGrouping.value) {
    const groupMap = new Map()
    for (const p of list) {
      const gName = p.processName || (p.pid > 0 ? '未知服务' : '内核系统')
      if (!groupMap.has(gName)) {
        groupMap.set(gName, [])
      }
      groupMap.get(gName).push(p)
    }

    const result = []
    for (const [name, items] of groupMap.entries()) {
      if (items.length === 1) {
        result.push({ isGroup: false, count: 1, ...items[0] })
      } else {
        const totalMem = items.reduce((sum, item) => sum + (item.memoryMb || 0), 0)
        const totalCpu = items.reduce((sum, item) => sum + (item.cpuPercent || 0), 0)
        const pids = [...new Set(items.map(i => i.pid).filter(pid => pid > 0))]
        const allPorts = [...new Set(items.map(i => i.port))]
        const protocols = [...new Set(items.map(i => i.protocol))]
        const sortedItems = [...items].sort((a, b) => (b.memoryMb || 0) - (a.memoryMb || 0))
        
        result.push({
          isGroup: true,
          processName: name,
          count: items.length,
          totalMemoryMb: totalMem,
          totalCpuPercent: totalCpu,
          pids: pids,
          ports: allPorts,
          protocols: protocols,
          localIp: items[0].localIp,
          items: sortedItems
        })
      }
    }

    const key = portSortKey.value || 'memoryMb'
    const isAsc = portSortOrder.value === 'asc'

    result.sort((a, b) => {
      // 1. 主排序：同名多端口/服务组优先排在前面
      const isGroupA = a.isGroup ? 1 : 0
      const isGroupB = b.isGroup ? 1 : 0
      if (isGroupA !== isGroupB) {
        return isGroupB - isGroupA
      }

      // 2. 次排序：资源占用率或选定字段
      let valA, valB
      if (key === 'port') {
        valA = a.isGroup ? a.ports[0] : a.port
        valB = b.isGroup ? b.ports[0] : b.port
      } else if (key === 'memoryMb') {
        valA = a.isGroup ? a.totalMemoryMb : (a.memoryMb || 0)
        valB = b.isGroup ? b.totalMemoryMb : (b.memoryMb || 0)
      } else if (key === 'pid') {
        valA = a.isGroup ? (a.pids[0] || 0) : (a.pid || 0)
        valB = b.isGroup ? (b.pids[0] || 0) : (b.pid || 0)
      } else {
        valA = a[key] ?? ''
        valB = b[key] ?? ''
      }

      if (typeof valA === 'string') {
        return isAsc ? valA.localeCompare(valB) : valB.localeCompare(valA)
      }
      return isAsc ? valA - valB : valB - valA
    })

    return result
  }

  // Non-grouped
  const nameFreq = new Map()
  for (const p of list) {
    const name = p.processName || 'unknown'
    nameFreq.set(name, (nameFreq.get(name) || 0) + 1)
  }

  const key = portSortKey.value || 'memoryMb'
  const isAsc = portSortOrder.value === 'asc'

  list.sort((a, b) => {
    // 多端口同名服务优先
    const hasMultiA = (nameFreq.get(a.processName || 'unknown') || 0) > 1 ? 1 : 0
    const hasMultiB = (nameFreq.get(b.processName || 'unknown') || 0) > 1 ? 1 : 0
    if (hasMultiA !== hasMultiB) {
      return hasMultiB - hasMultiA
    }

    let valA = a[key] ?? ''
    let valB = b[key] ?? ''
    if (typeof valA === 'string') {
      return isAsc ? valA.localeCompare(valB) : valB.localeCompare(valA)
    }
    return isAsc ? valA - valB : valB - valA
  })

  return list.map(item => ({ isGroup: false, count: 1, ...item }))
})

// Filtered & Grouped & Sorted Processes
const processedProcesses = computed(() => {
  let list = [...processes.value]
  const q = searchQuery.value.trim().toLowerCase()

  if (q) {
    list = list.filter(p => (
      (p.name && p.name.toLowerCase().includes(q)) ||
      (p.cmdline && p.cmdline.toLowerCase().includes(q)) ||
      (p.username && p.username.toLowerCase().includes(q)) ||
      String(p.pid).includes(q) ||
      (p.ports && p.ports.some(pt => String(pt).includes(q)))
    ))
  }

  if (enableGrouping.value) {
    const groupMap = new Map()
    for (const p of list) {
      const gName = p.name || 'unknown'
      if (!groupMap.has(gName)) {
        groupMap.set(gName, [])
      }
      groupMap.get(gName).push(p)
    }

    const result = []
    for (const [name, items] of groupMap.entries()) {
      if (items.length === 1) {
        result.push({ isGroup: false, count: 1, ...items[0] })
      } else {
        const totalMem = items.reduce((sum, item) => sum + (item.memoryMb || 0), 0)
        const totalCpu = items.reduce((sum, item) => sum + (item.cpuPercent || 0), 0)
        const pids = items.map(i => i.pid)
        const allPorts = [...new Set(items.flatMap(i => i.ports || []))]
        const sortedItems = [...items].sort((a, b) => (b.memoryMb || 0) - (a.memoryMb || 0))
        
        result.push({
          isGroup: true,
          name: name,
          count: items.length,
          totalMemoryMb: totalMem,
          totalCpuPercent: totalCpu,
          pids: pids,
          username: items[0].username,
          ports: allPorts,
          items: sortedItems
        })
      }
    }

    const key = procSortKey.value || 'memoryMb'
    const isAsc = procSortOrder.value === 'asc'

    result.sort((a, b) => {
      // 1. 【主排序】：同名多实例组 (isGroup: true / count > 1) 绝对优先排在单进程前面
      const isGroupA = a.isGroup ? 1 : 0
      const isGroupB = b.isGroup ? 1 : 0
      if (isGroupA !== isGroupB) {
        return isGroupB - isGroupA // 多实例同名进程组置顶
      }

      // 2. 【次排序】：资源占用率（内存/CPU）或用户选定的排序列
      let valA, valB
      if (key === 'memoryMb') {
        valA = a.isGroup ? a.totalMemoryMb : (a.memoryMb || 0)
        valB = b.isGroup ? b.totalMemoryMb : (b.memoryMb || 0)
      } else if (key === 'cpuPercent') {
        valA = a.isGroup ? a.totalCpuPercent : (a.cpuPercent || 0)
        valB = b.isGroup ? b.totalCpuPercent : (b.cpuPercent || 0)
      } else if (key === 'pid') {
        valA = a.isGroup ? a.pids[0] : a.pid
        valB = b.isGroup ? b.pids[0] : b.pid
      } else if (key === 'name') {
        valA = a.name || ''
        valB = b.name || ''
      } else if (key === 'username') {
        valA = a.username || ''
        valB = b.username || ''
      } else {
        valA = a[key] ?? ''
        valB = b[key] ?? ''
      }

      if (typeof valA === 'string') {
        return isAsc ? valA.localeCompare(valB) : valB.localeCompare(valA)
      }
      return isAsc ? valA - valB : valB - valA
    })

    return result
  }

  // Non-grouped
  const nameFreq = new Map()
  for (const p of list) {
    const name = p.name || 'unknown'
    nameFreq.set(name, (nameFreq.get(name) || 0) + 1)
  }

  const key = procSortKey.value || 'memoryMb'
  const isAsc = procSortOrder.value === 'asc'

  list.sort((a, b) => {
    // 同名进程（实例数量 > 1）优先排在前面
    const hasMultiA = (nameFreq.get(a.name || 'unknown') || 0) > 1 ? 1 : 0
    const hasMultiB = (nameFreq.get(b.name || 'unknown') || 0) > 1 ? 1 : 0
    if (hasMultiA !== hasMultiB) {
      return hasMultiB - hasMultiA
    }

    let valA = a[key] ?? ''
    let valB = b[key] ?? ''
    if (typeof valA === 'string') {
      return isAsc ? valA.localeCompare(valB) : valB.localeCompare(valA)
    }
    return isAsc ? valA - valB : valB - valA
  })

  return list.map(item => ({ isGroup: false, count: 1, ...item }))
})

function togglePortGroupExpand(groupName) {
  expandedPortGroups.value[groupName] = !expandedPortGroups.value[groupName]
}

function toggleProcGroupExpand(groupName) {
  expandedProcGroups.value[groupName] = !expandedProcGroups.value[groupName]
}

function openInspect(pid) {
  if (!pid) return
  inspectPid.value = pid
  isInspectOpen.value = true
}

function jumpToPort(port) {
  isInspectOpen.value = false
  currentSubTab.value = 'ports'
  searchQuery.value = String(port)
}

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
    const res = await fetchProcesses('mem', 300)
    processes.value = res.processes || []
  } catch (err) {
    emit('notify', { message: '获取进程列表失败: ' + err.message, type: 'error' })
  } finally {
    processLoading.value = false
  }
}

function refreshCurrent() {
  loadPorts()
  loadProcesses()
}

async function handleKill(pid, force = false) {
  if (!pid) return
  isActionLoading.value = true
  try {
    await killProcess(pid, force)
    emit('notify', { 
      message: `成功${force ? '强杀' : '终止'}进程 PID ${pid}`, 
      type: 'success' 
    })
    setTimeout(refreshCurrent, 400)
  } catch (err) {
    emit('notify', { message: `操作失败: ${err.message}`, type: 'error' })
  } finally {
    isActionLoading.value = false
  }
}

async function handleKillGroupPids(pids, name, force = false) {
  if (!pids || pids.length === 0) return
  isActionLoading.value = true
  let success = 0
  for (const pid of pids) {
    try {
      await killProcess(pid, force)
      success++
    } catch (e) {}
  }
  emit('notify', { 
    message: `已批量${force ? '强杀' : '终止'} ${name} 组下的 ${success} 个进程`, 
    type: 'success' 
  })
  setTimeout(refreshCurrent, 500)
  isActionLoading.value = false
}

onMounted(() => {
  loadPorts()
  loadProcesses()
})
</script>

<template>
  <div class="space-y-4">
    
    <!-- Controls Header Bar -->
    <div class="flex flex-col lg:flex-row items-stretch lg:items-center justify-between gap-3 bg-white dark:bg-neutral-900 p-4 rounded-xl border border-neutral-200 dark:border-neutral-800/80">
      
      <!-- Segment Switcher -->
      <div class="flex items-center gap-1 bg-neutral-100 dark:bg-neutral-950 p-1 rounded-xl border border-neutral-200/60 dark:border-neutral-800/60 flex-shrink-0">
        <button
          @click="currentSubTab = 'ports'"
          class="flex items-center gap-1.5 px-3.5 py-1.5 rounded-lg text-xs font-medium transition-all duration-150 btn-interaction whitespace-nowrap"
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
          class="flex items-center gap-1.5 px-3.5 py-1.5 rounded-lg text-xs font-medium transition-all duration-150 btn-interaction whitespace-nowrap"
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
      <div class="relative flex-1 max-w-lg">
        <Search class="w-4 h-4 absolute left-3 top-1/2 -translate-y-1/2 text-neutral-400" />
        <input
          v-model="searchQuery"
          type="text"
          :placeholder="currentSubTab === 'ports' ? '搜索端口、进程名、PID 或监听地址...' : '搜索进程名、PID、用户、启动命令或端口...'"
          class="w-full pl-9 pr-8 py-2 text-xs rounded-lg bg-neutral-100 dark:bg-neutral-950 border border-neutral-200 dark:border-neutral-800 focus:outline-none focus:ring-1 focus:ring-neutral-400 dark:focus:ring-neutral-600 text-neutral-900 dark:text-white placeholder-neutral-400 font-mono transition-all"
        />
        <button v-if="searchQuery" @click="searchQuery = ''" class="absolute right-3 top-1/2 -translate-y-1/2 text-neutral-400 hover:text-neutral-600 dark:hover:text-neutral-200 cursor-pointer">
          <X class="w-3.5 h-3.5" />
        </button>
      </div>

      <!-- Action Tools -->
      <div class="flex items-center gap-2 flex-wrap">
        
        <!-- Toggle Port Finder button (in ports tab) -->
        <button
          v-if="currentSubTab === 'ports'"
          @click="showPortFinder = true"
          class="flex items-center gap-1.5 px-3 py-2 rounded-lg text-xs font-medium bg-neutral-100 dark:bg-neutral-800 text-neutral-600 dark:text-neutral-300 border border-neutral-200 dark:border-neutral-700 hover:text-neutral-900 dark:hover:text-white transition-colors btn-interaction whitespace-nowrap"
          title="打开可用端口探测推荐工具"
        >
          <Sparkles class="w-3.5 h-3.5 text-amber-500" />
          <span>可用端口探测</span>
        </button>

        <!-- Grouping Toggle (applicable to both tabs) -->
        <button
          @click="enableGrouping = !enableGrouping"
          class="flex items-center gap-1.5 px-3 py-2 rounded-lg text-xs font-medium transition-colors btn-interaction whitespace-nowrap"
          :class="enableGrouping ? 'bg-indigo-500/10 text-indigo-600 dark:text-indigo-400 border border-indigo-500/30 font-semibold' : 'bg-neutral-100 dark:bg-neutral-800 text-neutral-600 dark:text-neutral-300 border border-neutral-200 dark:border-neutral-700'"
          title="将同名服务进程聚合成折叠组"
        >
          <FolderTree class="w-3.5 h-3.5 text-indigo-500" />
          <span>同名进程折叠</span>
        </button>

        <!-- Refresh -->
        <button
          @click="refreshCurrent"
          :disabled="portsLoading || processLoading"
          class="flex items-center gap-1.5 px-3 py-2 rounded-lg text-xs font-medium bg-neutral-900 hover:bg-neutral-800 dark:bg-neutral-100 dark:hover:bg-neutral-200 text-white dark:text-neutral-900 transition-all btn-interaction disabled:opacity-60 whitespace-nowrap"
        >
          <RefreshCw class="w-3.5 h-3.5" :class="{ 'animate-spin': portsLoading || processLoading }" />
          <span>刷新</span>
        </button>
      </div>

    </div>

    <!-- Port Finder Modal -->
    <PortFinder 
      :visible="showPortFinder" 
      @close="showPortFinder = false"
      @notify="(n) => emit('notify', n)"
    />

    <!-- ========================================== -->
    <!-- VIEW 1: Ports Table (with 3-state sorting)  -->
    <!-- ========================================== -->
    <div v-if="currentSubTab === 'ports'" class="card-base overflow-hidden">
      <div class="overflow-x-auto">
        <table class="w-full text-left text-xs">
          <thead class="bg-neutral-50 dark:bg-neutral-950/80 border-b border-neutral-200 dark:border-neutral-800 text-neutral-500 dark:text-neutral-400 font-medium select-none whitespace-nowrap">
            <tr>
              <!-- Port Header -->
              <th @click="togglePortSort('port', 'asc')" class="py-3 px-4 cursor-pointer hover:text-neutral-900 dark:hover:text-white transition-colors group w-32">
                <div class="flex items-center gap-1">
                  <span>端口</span>
                  <ArrowUp v-if="portSortKey === 'port' && portSortOrder === 'asc'" class="w-3 h-3 text-emerald-500" />
                  <ArrowDown v-else-if="portSortKey === 'port' && portSortOrder === 'desc'" class="w-3 h-3 text-emerald-500" />
                  <ArrowUpDown v-else class="w-3 h-3 opacity-20 group-hover:opacity-60" />
                </div>
              </th>

              <!-- Protocol Header -->
              <th @click="togglePortSort('protocol', 'asc')" class="py-3 px-4 cursor-pointer hover:text-neutral-900 dark:hover:text-white transition-colors group w-24">
                <div class="flex items-center gap-1">
                  <span>协议</span>
                  <ArrowUp v-if="portSortKey === 'protocol' && portSortOrder === 'asc'" class="w-3 h-3 text-emerald-500" />
                  <ArrowDown v-else-if="portSortKey === 'protocol' && portSortOrder === 'desc'" class="w-3 h-3 text-emerald-500" />
                  <ArrowUpDown v-else class="w-3 h-3 opacity-20 group-hover:opacity-60" />
                </div>
              </th>

              <!-- Bind IP Header -->
              <th @click="togglePortSort('localIp', 'asc')" class="py-3 px-4 cursor-pointer hover:text-neutral-900 dark:hover:text-white transition-colors group w-36">
                <div class="flex items-center gap-1">
                  <span>监听地址</span>
                  <ArrowUp v-if="portSortKey === 'localIp' && portSortOrder === 'asc'" class="w-3 h-3 text-emerald-500" />
                  <ArrowDown v-else-if="portSortKey === 'localIp' && portSortOrder === 'desc'" class="w-3 h-3 text-emerald-500" />
                  <ArrowUpDown v-else class="w-3 h-3 opacity-20 group-hover:opacity-60" />
                </div>
              </th>

              <!-- Process Name Header -->
              <th @click="togglePortSort('processName', 'asc')" class="py-3 px-4 cursor-pointer hover:text-neutral-900 dark:hover:text-white transition-colors group">
                <div class="flex items-center gap-1">
                  <span>关联进程</span>
                  <ArrowUp v-if="portSortKey === 'processName' && portSortOrder === 'asc'" class="w-3 h-3 text-emerald-500" />
                  <ArrowDown v-else-if="portSortKey === 'processName' && portSortOrder === 'desc'" class="w-3 h-3 text-emerald-500" />
                  <ArrowUpDown v-else class="w-3 h-3 opacity-20 group-hover:opacity-60" />
                </div>
              </th>

              <!-- Resource Usage Header -->
              <th @click="togglePortSort('memoryMb', 'desc')" class="py-3 px-4 cursor-pointer hover:text-neutral-900 dark:hover:text-white transition-colors group w-44">
                <div class="flex items-center gap-1">
                  <span>资源占用</span>
                  <ArrowUp v-if="portSortKey === 'memoryMb' && portSortOrder === 'asc'" class="w-3 h-3 text-emerald-500" />
                  <ArrowDown v-else-if="portSortKey === 'memoryMb' && portSortOrder === 'desc'" class="w-3 h-3 text-emerald-500" />
                  <ArrowUpDown v-else class="w-3 h-3 opacity-20 group-hover:opacity-60" />
                </div>
              </th>

              <th class="py-3 px-4 text-right w-36">操作</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-neutral-100 dark:divide-neutral-800/60 font-mono">
            <template v-for="item in processedPorts" :key="item.isGroup ? item.processName : `${item.protocol}-${item.localIp}-${item.port}`">
              
              <!-- Case A: Grouped Ports Header Row -->
              <tr 
                v-if="item.isGroup"
                class="bg-neutral-50/70 dark:bg-neutral-900/50 hover:bg-neutral-100/70 dark:hover:bg-neutral-800/50 transition-colors"
              >
                <!-- Group Ports Count -->
                <td class="py-3 px-4 font-sans whitespace-nowrap">
                  <button 
                    @click="togglePortGroupExpand(item.processName)"
                    class="flex items-center gap-1.5 text-indigo-600 dark:text-indigo-400 font-bold"
                  >
                    <component :is="expandedPortGroups[item.processName] ? ChevronDown : ChevronRight" class="w-4 h-4 flex-shrink-0" />
                    <span>{{ item.count }} 端口</span>
                  </button>
                </td>

                <!-- Protocol summary -->
                <td class="py-3 px-4 whitespace-nowrap">
                  <span class="inline-block px-1.5 py-0.5 rounded text-[10px] font-semibold bg-indigo-500/10 text-indigo-600 dark:text-indigo-400 border border-indigo-500/20 uppercase">
                    {{ item.protocols.join(' / ') }}
                  </span>
                </td>

                <!-- IP summary -->
                <td class="py-3 px-4 text-neutral-600 dark:text-neutral-300 whitespace-nowrap">
                  {{ item.localIp || '*' }}
                </td>

                <!-- Process Name & Expand Trigger -->
                <td class="py-3 px-4 font-sans">
                  <div 
                    @click="togglePortGroupExpand(item.processName)"
                    class="cursor-pointer flex items-center gap-2 group/title select-none"
                  >
                    <span class="font-bold text-neutral-900 dark:text-white group-hover/title:underline truncate max-w-[200px]">{{ item.processName }}</span>
                  </div>
                </td>

                <!-- Resources -->
                <td class="py-3 px-4 font-sans text-neutral-500 dark:text-neutral-400 text-[11px] whitespace-nowrap">
                  <div v-if="item.totalMemoryMb > 0" class="flex items-center gap-1.5">
                    <span class="font-mono text-indigo-600 dark:text-indigo-400 font-semibold">
                      {{ item.totalMemoryMb.toFixed(1) }} MB
                    </span>
                    <span v-if="item.totalCpuPercent > 0" class="font-mono text-[10px] text-neutral-400">
                      {{ item.totalCpuPercent.toFixed(1) }}% CPU
                    </span>
                  </div>
                  <span v-else>-</span>
                </td>

                <!-- Group Actions -->
                <td class="py-3 px-4 text-right font-sans whitespace-nowrap">
                  <div v-if="item.pids.length > 0" class="flex items-center justify-end gap-1.5">
                    <button
                      @click="handleKillGroupPids(item.pids, item.processName, false)"
                      class="px-2 py-1 rounded text-[11px] font-medium bg-neutral-100 hover:bg-rose-100 text-neutral-700 hover:text-rose-700 dark:bg-neutral-800 dark:hover:bg-rose-950 dark:text-neutral-300 dark:hover:text-rose-300 transition-colors btn-interaction"
                    >
                      终止
                    </button>
                    <button
                      @click="handleKillGroupPids(item.pids, item.processName, true)"
                      class="px-2 py-1 rounded text-[11px] font-medium bg-rose-500/10 hover:bg-rose-500 text-rose-600 hover:text-white dark:bg-rose-500/20 dark:hover:bg-rose-600 dark:text-rose-400 dark:hover:text-white transition-colors btn-interaction"
                    >
                      强杀
                    </button>
                  </div>
                </td>
              </tr>

              <!-- Case A2: Sub-rows of Port Group -->
              <template v-if="item.isGroup && expandedPortGroups[item.processName]">
                <tr 
                  v-for="sub in item.items" 
                  :key="`${sub.protocol}-${sub.localIp}-${sub.port}`"
                  class="bg-neutral-50/40 dark:bg-neutral-950/30 hover:bg-neutral-100/50 dark:hover:bg-neutral-800/30 transition-colors"
                >
                  <!-- Sub Port -->
                  <td class="py-2.5 px-4 pl-8 whitespace-nowrap">
                    <div class="flex items-center gap-1.5">
                      <!-- WebUI Clickable -->
                      <button 
                        v-if="sub.serviceType === 'web'"
                        @click.stop="openPortUrl(sub.port)"
                        class="inline-flex items-center gap-1 font-mono font-bold text-xs text-blue-600 dark:text-blue-400 hover:underline cursor-pointer group/sp"
                        title="Web UI 网页服务 · 点击在新标签页打开"
                      >
                        <Globe class="w-3 h-3 text-blue-500 flex-shrink-0" />
                        <span>{{ sub.port }}</span>
                        <ExternalLink class="w-2.5 h-2.5 opacity-40 group-hover/sp:opacity-100 transition-opacity flex-shrink-0" />
                      </button>

                      <!-- API Clickable -->
                      <button 
                        v-else-if="sub.serviceType === 'api'"
                        @click.stop="openPortUrl(sub.port)"
                        class="inline-flex items-center gap-1 font-mono font-bold text-xs text-indigo-600 dark:text-indigo-400 hover:underline cursor-pointer group/sp"
                        :title="`HTTP API 接口 · 点击在浏览器打开 (${sub.port})`"
                      >
                        <Zap class="w-3 h-3 text-indigo-500 flex-shrink-0" />
                        <span>{{ sub.port }}</span>
                        <ExternalLink class="w-2.5 h-2.5 opacity-40 group-hover/sp:opacity-100 transition-opacity flex-shrink-0" />
                      </button>

                      <!-- DB Non-clickable -->
                      <span 
                        v-else-if="sub.serviceType === 'db'"
                        class="inline-flex items-center gap-1 font-mono font-medium text-xs text-amber-600 dark:text-amber-400 cursor-default select-none opacity-80"
                        :title="`数据库通讯端口 (${sub.port})`"
                      >
                        <Database class="w-2.5 h-2.5 text-amber-500 flex-shrink-0" />
                        <span>{{ sub.port }}</span>
                      </span>

                      <!-- TCP Non-clickable -->
                      <span 
                        v-else
                        class="inline-flex items-center gap-1 font-mono text-xs text-neutral-600 dark:text-neutral-400 cursor-default select-none opacity-75"
                        :title="`通讯端口 (${sub.port})`"
                      >
                        <Radio class="w-2.5 h-2.5 text-neutral-400 flex-shrink-0" />
                        <span>{{ sub.port }}</span>
                      </span>
                    </div>
                  </td>

                  <!-- Sub Protocol -->
                  <td class="py-2.5 px-4 whitespace-nowrap">
                    <span 
                      class="inline-block px-1.5 py-0.5 rounded text-[10px] font-semibold uppercase"
                      :class="sub.protocol.startsWith('tcp') ? 'bg-blue-500/10 text-blue-600 dark:text-blue-400 border border-blue-500/20' : 'bg-purple-500/10 text-purple-600 dark:text-purple-400 border border-purple-500/20'"
                    >
                      {{ sub.protocol }}
                    </span>
                  </td>

                  <!-- Sub IP -->
                  <td class="py-2.5 px-4 text-neutral-600 dark:text-neutral-300 whitespace-nowrap">
                    {{ sub.localIp || '*' }}
                  </td>

                  <!-- Sub Command -->
                  <td class="py-2.5 px-4 font-sans">
                    <div 
                      v-if="sub.pid > 0"
                      @click="openInspect(sub.pid)"
                      class="cursor-pointer group/proc inline-block"
                    >
                      <div class="text-[11px] text-neutral-700 dark:text-neutral-300 group-hover/proc:text-emerald-500 flex items-center gap-1">
                        <span class="truncate max-w-[240px]">{{ sub.cmdline || sub.processName }}</span>
                      </div>
                    </div>
                  </td>

                  <!-- Sub Memory -->
                  <td class="py-2.5 px-4 font-sans text-neutral-500 dark:text-neutral-400 text-[11px] whitespace-nowrap">
                    {{ sub.memoryMb ? sub.memoryMb.toFixed(1) + ' MB' : '-' }}
                  </td>

                  <!-- Sub Action -->
                  <td class="py-2.5 px-4 text-right font-sans whitespace-nowrap">
                    <div v-if="sub.pid > 0" class="flex items-center justify-end gap-1">
                      <button
                        @click="handleKill(sub.pid, false)"
                        class="px-2 py-0.5 rounded text-[10px] bg-neutral-200 dark:bg-neutral-800 hover:bg-rose-100 dark:hover:bg-rose-950 text-neutral-700 dark:text-neutral-300 hover:text-rose-700 transition-colors"
                      >
                        终止
                      </button>
                      <button
                        @click="handleKill(sub.pid, true)"
                        class="px-2 py-0.5 rounded text-[10px] bg-rose-500/10 hover:bg-rose-500 text-rose-600 hover:text-white transition-colors"
                      >
                        强杀
                      </button>
                    </div>
                  </td>
                </tr>
              </template>

              <!-- Case B: Standard Single Port Row -->
              <tr 
                v-if="!item.isGroup"
                class="hover:bg-neutral-50/80 dark:hover:bg-neutral-800/30 transition-colors group"
              >
                <!-- Port -->
                <td class="py-3 px-4 whitespace-nowrap">
                  <div class="flex items-center gap-1.5">
                    <!-- WebUI Clickable -->
                    <button 
                      v-if="item.serviceType === 'web'"
                      @click.stop="openPortUrl(item.port)"
                      class="inline-flex items-center gap-1.5 font-mono font-bold text-sm text-blue-600 dark:text-blue-400 hover:underline cursor-pointer group/p"
                      title="Web UI 网页服务 · 点击在新标签页打开"
                    >
                      <Globe class="w-3.5 h-3.5 text-blue-500 flex-shrink-0" />
                      <span>{{ item.port }}</span>
                      <ExternalLink class="w-3 h-3 opacity-40 group-hover/p:opacity-100 transition-opacity flex-shrink-0" />
                    </button>

                    <!-- API Clickable -->
                    <button 
                      v-else-if="item.serviceType === 'api'"
                      @click.stop="openPortUrl(item.port)"
                      class="inline-flex items-center gap-1.5 font-mono font-bold text-sm text-indigo-600 dark:text-indigo-400 hover:underline cursor-pointer group/p"
                      :title="`HTTP API 接口 · 点击在浏览器打开 (${item.port})`"
                    >
                      <Zap class="w-3.5 h-3.5 text-indigo-500 flex-shrink-0" />
                      <span>{{ item.port }}</span>
                      <ExternalLink class="w-3 h-3 opacity-40 group-hover/p:opacity-100 transition-opacity flex-shrink-0" />
                    </button>

                    <!-- DB Non-clickable -->
                    <span 
                      v-else-if="item.serviceType === 'db'"
                      class="inline-flex items-center gap-1.5 font-mono font-medium text-sm text-amber-600 dark:text-amber-400 cursor-default select-none opacity-80"
                      :title="`数据库通讯端口 (${item.port})`"
                    >
                      <Database class="w-3.5 h-3.5 text-amber-500 flex-shrink-0" />
                      <span>{{ item.port }}</span>
                    </span>

                    <!-- TCP Non-clickable -->
                    <span 
                      v-else
                      class="inline-flex items-center gap-1.5 font-mono text-sm text-neutral-700 dark:text-neutral-300 cursor-default select-none opacity-75"
                      :title="`后端通讯端口 (${item.port})`"
                    >
                      <Radio class="w-3 h-3 text-neutral-400 flex-shrink-0" />
                      <span>{{ item.port }}</span>
                    </span>
                  </div>
                </td>

                <!-- Protocol -->
                <td class="py-3 px-4 whitespace-nowrap">
                  <span 
                    class="inline-block px-1.5 py-0.5 rounded text-[10px] font-semibold uppercase"
                    :class="item.protocol.startsWith('tcp') ? 'bg-blue-500/10 text-blue-600 dark:text-blue-400 border border-blue-500/20' : 'bg-purple-500/10 text-purple-600 dark:text-purple-400 border border-purple-500/20'"
                  >
                    {{ item.protocol }}
                  </span>
                </td>

                <!-- Local IP -->
                <td class="py-3 px-4 text-neutral-600 dark:text-neutral-300 whitespace-nowrap">
                  {{ item.localIp || '*' }}
                </td>

                <!-- Process Name -->
                <td class="py-3 px-4 font-sans">
                  <div 
                    v-if="item.pid > 0"
                    @click="openInspect(item.pid)"
                    class="cursor-pointer group/proc inline-block"
                  >
                    <div class="font-semibold text-neutral-900 dark:text-white group-hover/proc:text-emerald-500 dark:group-hover/proc:text-emerald-400 flex items-center gap-1.5 transition-colors">
                      <span class="truncate max-w-[220px]" :title="item.cmdline">{{ item.processName || '未知服务' }}</span>
                      <ExternalLink class="w-3 h-3 opacity-0 group-hover/proc:opacity-100 transition-opacity" />
                    </div>
                    <div v-if="item.cmdline" class="text-[10px] text-neutral-400 font-mono truncate max-w-sm">
                      {{ item.cmdline }}
                    </div>
                  </div>
                  <span v-else class="text-neutral-400 italic">内核系统限制</span>
                </td>

                <!-- Resources -->
                <td class="py-3 px-4 font-sans text-neutral-500 dark:text-neutral-400 text-[11px] whitespace-nowrap">
                  <div v-if="item.pid > 0" class="flex items-center gap-2">
                    <span class="font-mono text-neutral-800 dark:text-neutral-200 font-medium">
                      {{ item.memoryMb ? item.memoryMb.toFixed(1) + ' MB' : '-' }}
                    </span>
                    <span v-if="item.cpuPercent > 0" class="font-mono text-[10px] text-neutral-400">
                      {{ item.cpuPercent.toFixed(1) }}% CPU
                    </span>
                  </div>
                  <span v-else>-</span>
                </td>

                <!-- Actions -->
                <td class="py-3 px-4 text-right font-sans whitespace-nowrap">
                  <div v-if="item.pid > 0" class="flex items-center justify-end gap-1.5">
                    <button
                      @click="handleKill(item.pid, false)"
                      class="px-2 py-1 rounded text-[11px] font-medium bg-neutral-100 hover:bg-rose-100 text-neutral-700 hover:text-rose-700 dark:bg-neutral-800 dark:hover:bg-rose-950 dark:text-neutral-300 dark:hover:text-rose-300 transition-colors btn-interaction"
                    >
                      终止
                    </button>
                    <button
                      @click="handleKill(item.pid, true)"
                      class="px-2 py-1 rounded text-[11px] font-medium bg-rose-500/10 hover:bg-rose-500 text-rose-600 hover:text-white dark:bg-rose-500/20 dark:hover:bg-rose-600 dark:text-rose-400 dark:hover:text-white transition-colors btn-interaction"
                    >
                      强杀
                    </button>
                  </div>
                  <span v-else class="text-[11px] text-neutral-400 italic">不可控</span>
                </td>
              </tr>
            </template>

            <tr v-if="processedPorts.length === 0">
              <td colspan="6" class="py-12 text-center text-neutral-400">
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

    <!-- ============================================== -->
    <!-- VIEW 2: Process Table (with Grouping & Sort)  -->
    <!-- ============================================== -->
    <div v-else-if="currentSubTab === 'processes'" class="card-base overflow-hidden">
      <div class="overflow-x-auto">
        <table class="w-full text-left text-xs">
          <thead class="bg-neutral-50 dark:bg-neutral-950/80 border-b border-neutral-200 dark:border-neutral-800 text-neutral-500 dark:text-neutral-400 font-medium select-none whitespace-nowrap">
            <tr>
              <!-- PID Header -->
              <th @click="toggleProcSort('pid', 'asc')" class="py-3 px-4 cursor-pointer hover:text-neutral-900 dark:hover:text-white transition-colors group w-28">
                <div class="flex items-center gap-1">
                  <span>PID</span>
                  <ArrowUp v-if="procSortKey === 'pid' && procSortOrder === 'asc'" class="w-3 h-3 text-indigo-500" />
                  <ArrowDown v-else-if="procSortKey === 'pid' && procSortOrder === 'desc'" class="w-3 h-3 text-indigo-500" />
                  <ArrowUpDown v-else class="w-3 h-3 opacity-20 group-hover:opacity-60" />
                </div>
              </th>

              <!-- Name Header -->
              <th @click="toggleProcSort('name', 'asc')" class="py-3 px-4 cursor-pointer hover:text-neutral-900 dark:hover:text-white transition-colors group w-44">
                <div class="flex items-center gap-1">
                  <span>进程名</span>
                  <ArrowUp v-if="procSortKey === 'name' && procSortOrder === 'asc'" class="w-3 h-3 text-indigo-500" />
                  <ArrowDown v-else-if="procSortKey === 'name' && procSortOrder === 'desc'" class="w-3 h-3 text-indigo-500" />
                  <ArrowUpDown v-else class="w-3 h-3 opacity-20 group-hover:opacity-60" />
                </div>
              </th>

              <!-- User Header -->
              <th @click="toggleProcSort('username', 'asc')" class="py-3 px-4 cursor-pointer hover:text-neutral-900 dark:hover:text-white transition-colors group w-24">
                <div class="flex items-center gap-1">
                  <span>用户</span>
                  <ArrowUp v-if="procSortKey === 'username' && procSortOrder === 'asc'" class="w-3 h-3 text-indigo-500" />
                  <ArrowDown v-else-if="procSortKey === 'username' && procSortOrder === 'desc'" class="w-3 h-3 text-indigo-500" />
                  <ArrowUpDown v-else class="w-3 h-3 opacity-20 group-hover:opacity-60" />
                </div>
              </th>

              <!-- CPU% Header -->
              <th @click="toggleProcSort('cpuPercent', 'desc')" class="py-3 px-4 cursor-pointer hover:text-neutral-900 dark:hover:text-white transition-colors group w-24">
                <div class="flex items-center gap-1">
                  <span>CPU %</span>
                  <ArrowUp v-if="procSortKey === 'cpuPercent' && procSortOrder === 'asc'" class="w-3 h-3 text-indigo-500" />
                  <ArrowDown v-else-if="procSortKey === 'cpuPercent' && procSortOrder === 'desc'" class="w-3 h-3 text-indigo-500" />
                  <ArrowUpDown v-else class="w-3 h-3 opacity-20 group-hover:opacity-60" />
                </div>
              </th>

              <!-- Memory Header -->
              <th @click="toggleProcSort('memoryMb', 'desc')" class="py-3 px-4 cursor-pointer hover:text-neutral-900 dark:hover:text-white transition-colors group w-32">
                <div class="flex items-center gap-1">
                  <span>物理内存</span>
                  <ArrowUp v-if="procSortKey === 'memoryMb' && procSortOrder === 'asc'" class="w-3 h-3 text-indigo-500" />
                  <ArrowDown v-else-if="procSortKey === 'memoryMb' && procSortOrder === 'desc'" class="w-3 h-3 text-indigo-500" />
                  <ArrowUpDown v-else class="w-3 h-3 opacity-20 group-hover:opacity-60" />
                </div>
              </th>

              <!-- Ports Header -->
              <th class="py-3 px-4 w-36">
                <span>绑定端口</span>
              </th>

              <th class="py-3 px-4 text-right w-36">操作</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-neutral-100 dark:divide-neutral-800/60 font-mono">
            <template v-for="item in processedProcesses" :key="item.isGroup ? item.name : item.pid">
              
              <!-- Case A: Group Header Row (Distinct Group Styling) -->
              <tr 
                v-if="item.isGroup"
                class="bg-neutral-50/70 dark:bg-neutral-900/50 hover:bg-neutral-100/70 dark:hover:bg-neutral-800/50 transition-colors"
              >
                <!-- PID: Group Count Badge -->
                <td class="py-3 px-4 font-sans whitespace-nowrap">
                  <button 
                    @click="toggleProcGroupExpand(item.name)"
                    class="flex items-center gap-1.5 text-indigo-600 dark:text-indigo-400 font-bold"
                  >
                    <component :is="expandedProcGroups[item.name] ? ChevronDown : ChevronRight" class="w-4 h-4 flex-shrink-0" />
                    <span>{{ item.count }} 实例</span>
                  </button>
                </td>

                <!-- Name & Expand Trigger -->
                <td class="py-3 px-4 font-sans whitespace-nowrap">
                  <div 
                    @click="toggleProcGroupExpand(item.name)"
                    class="font-bold text-neutral-900 dark:text-white cursor-pointer hover:underline flex items-center gap-2"
                  >
                    <span>{{ item.name }}</span>
                  </div>
                </td>

                <!-- User -->
                <td class="py-3 px-4 text-neutral-500 dark:text-neutral-400 text-[11px] font-sans whitespace-nowrap">
                  {{ item.username || 'root' }}
                </td>

                <!-- Total CPU -->
                <td class="py-3 px-4 font-semibold whitespace-nowrap" :class="item.totalCpuPercent > 50 ? 'text-rose-500' : 'text-indigo-600 dark:text-indigo-400'">
                  {{ item.totalCpuPercent ? item.totalCpuPercent.toFixed(1) + '%' : '0.0%' }}
                </td>

                <!-- Total Memory -->
                <td class="py-3 px-4 font-semibold text-indigo-600 dark:text-indigo-400 whitespace-nowrap">
                  {{ item.totalMemoryMb ? item.totalMemoryMb.toFixed(1) + ' MB' : '-' }}
                </td>

                <!-- Ports -->
                <td class="py-3 px-4 whitespace-nowrap">
                  <span v-if="item.ports && item.ports.length > 0" class="font-bold text-indigo-600 dark:text-indigo-400 text-xs">
                    {{ item.ports.length }} 端口
                  </span>
                  <span v-else class="text-neutral-400">-</span>
                </td>

                <!-- Batch Actions -->
                <td class="py-3 px-4 text-right font-sans whitespace-nowrap">
                  <div class="flex items-center justify-end gap-1.5">
                    <button
                      @click="handleKillGroupPids(item.pids, item.name, false)"
                      class="px-2 py-1 rounded text-[11px] font-medium bg-neutral-100 hover:bg-rose-100 text-neutral-700 hover:text-rose-700 dark:bg-neutral-800 dark:hover:bg-rose-950 dark:text-neutral-300 dark:hover:text-rose-300 transition-colors btn-interaction"
                    >
                      终止
                    </button>
                    <button
                      @click="handleKillGroupPids(item.pids, item.name, true)"
                      class="px-2 py-1 rounded text-[11px] font-medium bg-rose-500/10 hover:bg-rose-500 text-rose-600 hover:text-white dark:bg-rose-500/20 dark:hover:bg-rose-600 dark:text-rose-400 dark:hover:text-white transition-colors btn-interaction"
                    >
                      强杀
                    </button>
                  </div>
                </td>
              </tr>

              <!-- Case A2: Expanded Sub-Rows of Group -->
              <template v-if="item.isGroup && expandedProcGroups[item.name]">
                <tr 
                  v-for="sub in item.items" 
                  :key="sub.pid"
                  class="bg-neutral-50/40 dark:bg-neutral-950/30 hover:bg-neutral-100/50 dark:hover:bg-neutral-800/30 transition-colors"
                >
                  <!-- Sub PID -->
                  <td class="py-2 px-4 pl-8 font-bold text-neutral-700 dark:text-neutral-300 text-[11px] whitespace-nowrap">
                    <button
                      @click="openInspect(sub.pid)"
                      class="hover:text-emerald-500 hover:underline flex items-center gap-1"
                    >
                      <span>↳ {{ sub.pid }}</span>
                    </button>
                  </td>

                  <!-- Sub Name -->
                  <td class="py-2 px-4 text-neutral-600 dark:text-neutral-400 text-[11px] font-sans whitespace-nowrap">
                    <span 
                      @click="openInspect(sub.pid)"
                      class="truncate max-w-[180px] cursor-pointer hover:text-emerald-500 transition-colors" 
                      :title="sub.cmdline"
                    >
                      {{ sub.name }}
                    </span>
                  </td>

                  <!-- Sub User -->
                  <td class="py-2 px-4 text-neutral-400 text-[10px] font-sans whitespace-nowrap">
                    {{ sub.username || 'root' }}
                  </td>

                  <!-- Sub CPU -->
                  <td class="py-2 px-4 text-[11px] whitespace-nowrap">
                    {{ sub.cpuPercent ? sub.cpuPercent.toFixed(1) + '%' : '0.0%' }}
                  </td>

                  <!-- Sub Memory -->
                  <td class="py-2 px-4 text-[11px] whitespace-nowrap">
                    {{ sub.memoryMb ? sub.memoryMb.toFixed(1) + ' MB' : '-' }}
                  </td>

                  <!-- Sub Ports -->
                  <td class="py-2 px-4 whitespace-nowrap">
                    <div v-if="sub.ports && sub.ports.length > 0" class="flex items-center gap-1 flex-wrap">
                      <button
                        v-for="pt in sub.ports"
                        :key="pt"
                        @click="jumpToPort(pt)"
                        class="px-1.5 py-0.5 rounded bg-blue-500/10 hover:bg-blue-500/20 text-blue-600 dark:text-blue-400 border border-blue-500/30 text-[10px] font-bold"
                        title="点击在端口管理中定位"
                      >
                        {{ pt }}
                      </button>
                    </div>
                    <span v-else class="text-neutral-400 text-[11px]">-</span>
                  </td>

                  <!-- Sub Action -->
                  <td class="py-2 px-4 text-right font-sans whitespace-nowrap">
                    <div class="flex items-center justify-end gap-1">
                      <button
                        @click="handleKill(sub.pid, false)"
                        class="px-2 py-0.5 rounded text-[10px] bg-neutral-200 dark:bg-neutral-800 hover:bg-rose-100 dark:hover:bg-rose-950 text-neutral-700 dark:text-neutral-300 hover:text-rose-700 transition-colors"
                      >
                        终止
                      </button>
                      <button
                        @click="handleKill(sub.pid, true)"
                        class="px-2 py-0.5 rounded text-[10px] bg-rose-500/10 hover:bg-rose-500 text-rose-600 hover:text-white transition-colors"
                      >
                        强杀
                      </button>
                    </div>
                  </td>
                </tr>
              </template>

              <!-- Case B: Standard Single Process Row -->
              <tr 
                v-if="!item.isGroup"
                class="hover:bg-neutral-50/80 dark:hover:bg-neutral-800/30 transition-colors group"
              >
                <!-- PID -->
                <td class="py-3 px-4 font-bold text-neutral-700 dark:text-neutral-300 whitespace-nowrap">
                  <button 
                    @click="openInspect(item.pid)"
                    class="hover:text-emerald-500 hover:underline"
                    title="查看进程详情"
                  >
                    {{ item.pid }}
                  </button>
                </td>

                <!-- Name -->
                <td class="py-3 px-4 font-sans whitespace-nowrap">
                  <div 
                    @click="openInspect(item.pid)"
                    class="font-semibold text-neutral-900 dark:text-white truncate max-w-[200px] cursor-pointer hover:text-emerald-500 transition-colors"
                    :title="item.cmdline"
                  >
                    {{ item.name }}
                  </div>
                </td>

                <!-- User -->
                <td class="py-3 px-4 text-neutral-500 dark:text-neutral-400 text-[11px] font-sans whitespace-nowrap">
                  {{ item.username || 'root' }}
                </td>

                <!-- CPU% -->
                <td class="py-3 px-4 whitespace-nowrap">
                  <span 
                    class="font-semibold"
                    :class="item.cpuPercent > 50 ? 'text-rose-500' : item.cpuPercent > 10 ? 'text-amber-500' : 'text-neutral-700 dark:text-neutral-300'"
                  >
                    {{ item.cpuPercent ? item.cpuPercent.toFixed(1) + '%' : '0.0%' }}
                  </span>
                </td>

                <!-- Memory -->
                <td class="py-3 px-4 text-neutral-700 dark:text-neutral-300 font-semibold whitespace-nowrap">
                  {{ item.memoryMb ? item.memoryMb.toFixed(1) + ' MB' : '-' }}
                </td>

                <!-- Bound Ports -->
                <td class="py-3 px-4 whitespace-nowrap">
                  <div v-if="item.ports && item.ports.length > 0" class="flex items-center gap-1.5 flex-wrap">
                    <button
                      v-for="pt in item.ports"
                      :key="pt"
                      @click="jumpToPort(pt)"
                      class="px-1.5 py-0.5 rounded bg-blue-500/10 hover:bg-blue-500/20 text-blue-600 dark:text-blue-400 border border-blue-500/30 text-[10px] font-bold font-mono transition-colors"
                      title="点击在端口管理中定位"
                    >
                      {{ pt }}
                    </button>
                  </div>
                  <span v-else class="text-neutral-400">-</span>
                </td>

                <!-- Actions -->
                <td class="py-3 px-4 text-right font-sans whitespace-nowrap">
                  <div class="flex items-center justify-end gap-1.5">
                    <button
                      @click="handleKill(item.pid, false)"
                      class="px-2 py-1 rounded text-[11px] font-medium bg-neutral-100 hover:bg-rose-100 text-neutral-700 hover:text-rose-700 dark:bg-neutral-800 dark:hover:bg-rose-950 dark:text-neutral-300 dark:hover:text-rose-300 transition-colors btn-interaction"
                    >
                      终止
                    </button>
                    <button
                      @click="handleKill(item.pid, true)"
                      class="px-2 py-1 rounded text-[11px] font-medium bg-rose-500/10 hover:bg-rose-500 text-rose-600 hover:text-white dark:bg-rose-500/20 dark:hover:bg-rose-600 dark:text-rose-400 dark:hover:text-white transition-colors btn-interaction"
                    >
                      强杀
                    </button>
                  </div>
                </td>
              </tr>
            </template>
          </tbody>
        </table>
      </div>
    </div>

    <!-- Process Detail Inspector Drawer -->
    <ProcessInspectDrawer 
      :isOpen="isInspectOpen"
      :pid="inspectPid"
      @close="isInspectOpen = false"
      @notify="(n) => emit('notify', n)"
      @killed="refreshCurrent"
      @jumpToPort="jumpToPort"
    />

  </div>
</template>
