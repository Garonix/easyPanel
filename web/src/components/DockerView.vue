<script setup>
import { ref, computed, onMounted, onUnmounted } from 'vue'
import { 
  Boxes, 
  Box, 
  Play, 
  Square, 
  RotateCcw, 
  Terminal, 
  RefreshCw, 
  AlertCircle, 
  ChevronDown, 
  ChevronRight,
  ExternalLink,
  Layers,
  Sparkles,
  FileText,
  ArrowUpCircle,
  ArrowDownCircle,
  MoreVertical,
  Trash2,
  FolderCog,
  Folder,
  Plus,
  Globe,
  Zap,
  Database,
  Radio,
  X,
  Terminal as TerminalIcon,
  HardDrive
} from 'lucide-vue-next'
import { fetchDockerOverview, containerAction, stackAction, fetchScanPaths, saveScanPaths } from '../api/client'
import PortFinder from './PortFinder.vue'
import DockerImagesView from './DockerImagesView.vue'
import DockerVolumesView from './DockerVolumesView.vue'
import DockerNetworksView from './DockerNetworksView.vue'
import DockerPruneView from './DockerPruneView.vue'

const emit = defineEmits(['notify', 'viewLogs', 'viewExec'])

const currentSubTab = ref('stacks') // 'stacks' | 'images' | 'volumes' | 'networks' | 'prune'
const overview = ref(null)
const loading = ref(false)
const collapsedStacks = ref({})
const actionLoading = ref({}) // key: id -> true
const showPortFinder = ref(false)
const activeMenuStack = ref(null)

const clearModal = ref({
  visible: false,
  stack: null,
  loading: false
})

const scanPathsModal = ref({
  visible: false,
  paths: [],
  newPath: '',
  loading: false,
  saving: false
})

async function openScanPathsModal() {
  scanPathsModal.value.loading = true
  scanPathsModal.value.visible = true
  try {
    const res = await fetchScanPaths()
    scanPathsModal.value.paths = res.paths || []
  } catch (err) {
    emit('notify', { message: '获取扫描目录失败: ' + err.message, type: 'error' })
  } finally {
    scanPathsModal.value.loading = false
  }
}

function addScanPath(pathToAdd) {
  const p = (pathToAdd || scanPathsModal.value.newPath || '').trim()
  if (!p) return
  if (scanPathsModal.value.paths.includes(p)) {
    emit('notify', { message: '该路径已在列表中', type: 'warning' })
    return
  }
  scanPathsModal.value.paths.push(p)
  scanPathsModal.value.newPath = ''
}

function removeScanPath(index) {
  scanPathsModal.value.paths.splice(index, 1)
}

async function handleSaveScanPaths() {
  if (scanPathsModal.value.paths.length === 0) {
    emit('notify', { message: '请至少保留一个扫描路径', type: 'warning' })
    return
  }
  scanPathsModal.value.saving = true
  try {
    await saveScanPaths(scanPathsModal.value.paths)
    emit('notify', { message: '扫描目录设置成功，正在重新扫描...', type: 'success' })
    scanPathsModal.value.visible = false
    await loadDocker()
  } catch (err) {
    emit('notify', { message: '保存失败: ' + err.message, type: 'error' })
  } finally {
    scanPathsModal.value.saving = false
  }
}

const sortedStacks = computed(() => {
  if (!overview.value?.stacks) return []
  return [...overview.value.stacks].sort((a, b) => {
    const aRunning = a.running > 0
    const bRunning = b.running > 0
    if (aRunning && !bRunning) return -1
    if (!aRunning && bRunning) return 1
    return a.name.localeCompare(b.name)
  })
})

const offlineStacksCount = computed(() => {
  if (!overview.value?.stacks) return 0
  return overview.value.stacks.filter(s => !s.running || s.running === 0).length
})

function openPortUrl(port) {
  if (!port) return
  const host = window.location.hostname || '127.0.0.1'
  const url = `http://${host}:${port}`
  window.open(url, '_blank', 'noopener,noreferrer')
}

async function loadDocker() {
  loading.value = true
  try {
    const res = await fetchDockerOverview()
    overview.value = res
  } catch (err) {
    emit('notify', { message: '获取 Docker 信息失败: ' + err.message, type: 'error' })
  } finally {
    loading.value = false
  }
}

function isCollapsed(stackName) {
  // Default to true (collapsed) if not explicitly set to false
  return collapsedStacks.value[stackName] !== false
}

function toggleCollapse(stackName) {
  collapsedStacks.value[stackName] = !isCollapsed(stackName)
}

function toggleMenu(stackName) {
  activeMenuStack.value = activeMenuStack.value === stackName ? null : stackName
}

function closeMenu() {
  activeMenuStack.value = null
}

function handleDocumentClick(e) {
  if (!e.target.closest('.stack-menu-container')) {
    closeMenu()
  }
}

function getStackPortDetails(stack) {
  if (!stack || !stack.containers) return []
  const isStackOffline = !stack.running || stack.running === 0
  const map = new Map()

  for (const c of stack.containers) {
    if (c.ports && Array.isArray(c.ports)) {
      for (const p of c.ports) {
        if (p.publicPort) {
          const prev = map.get(p.publicPort)
          const isWeb = isStackOffline ? false : Boolean(p.isWeb)
          const sType = isStackOffline ? 'offline' : (p.serviceType || (isWeb ? 'web' : 'tcp'))
          if (!prev || (!prev.isWeb && isWeb)) {
            map.set(p.publicPort, {
              port: p.publicPort,
              isWeb: isWeb,
              serviceType: sType,
              offline: isStackOffline
            })
          }
        }
      }
    }
  }

  // Priority: Web (1) > DB (2) > TCP/Proxy (3) > UDP (4) > Offline (5)
  const priority = { web: 1, api: 1, db: 2, proxy: 3, tcp: 3, udp: 4, offline: 5, unprobed: 5 }
  return Array.from(map.values()).sort((a, b) => {
    const pa = priority[a.serviceType] || 3
    const pb = priority[b.serviceType] || 3
    if (pa !== pb) return pa - pb
    return a.port - b.port
  })
}

function getContainerPortDetails(c, isStackOffline = false) {
  if (!c || !c.ports || !Array.isArray(c.ports)) return []
  const isOffline = isStackOffline || (!c.state || c.state !== 'running')
  const map = new Map()
  for (const p of c.ports) {
    if (p.publicPort) {
      if (!map.has(p.publicPort)) {
        map.set(p.publicPort, {
          port: p.publicPort,
          isWeb: isOffline ? false : Boolean(p.isWeb),
          serviceType: isOffline ? 'offline' : (p.serviceType || (p.isWeb ? 'web' : 'tcp')),
          offline: isOffline
        })
      }
    }
  }
  const priority = { web: 1, api: 1, db: 2, proxy: 3, tcp: 3, udp: 4, offline: 5, unprobed: 5 }
  return Array.from(map.values()).sort((a, b) => {
    const pa = priority[a.serviceType] || 3
    const pb = priority[b.serviceType] || 3
    if (pa !== pb) return pa - pb
    return a.port - b.port
  })
}

async function handleContainerAction(container, action) {
  const key = container.id
  actionLoading.value[key] = true
  try {
    await containerAction(container.id, action)
    emit('notify', { 
      message: `容器 ${container.displayName} 已${action === 'start' ? '启动' : action === 'stop' ? '停止' : '重启'}`, 
      type: 'success' 
    })
    setTimeout(loadDocker, 500)
  } catch (err) {
    emit('notify', { message: `操作失败: ${err.message}`, type: 'error' })
  } finally {
    actionLoading.value[key] = false
  }
}

async function executeStackMenuAction(stackName, action) {
  closeMenu()
  await handleStackAction(stackName, action)
}

async function handleStackAction(stackName, action) {
  actionLoading.value[stackName] = true
  const actionNames = {
    up: '上线',
    restart: '重启',
    down: '下线',
    upgrade: '升级',
    clear: '清除'
  }
  try {
    await stackAction(stackName, action)
    emit('notify', { 
      message: `Compose 栈 ${stackName} ${actionNames[action] || action}成功`, 
      type: 'success' 
    })
    setTimeout(loadDocker, 1000)
  } catch (err) {
    emit('notify', { message: `栈操作失败: ${err.message}`, type: 'error' })
  } finally {
    actionLoading.value[stackName] = false
  }
}

function promptClearStack(stack) {
  closeMenu()
  clearModal.value = {
    visible: true,
    stack: stack,
    loading: false
  }
}

async function confirmClearStack() {
  const stack = clearModal.value.stack
  if (!stack) return

  clearModal.value.loading = true
  try {
    await stackAction(stack.name, 'clear')
    emit('notify', {
      message: `Compose 栈 ${stack.name} 容器、虚拟卷及目录已彻底清除`,
      type: 'success'
    })
    clearModal.value.visible = false
    setTimeout(loadDocker, 800)
  } catch (err) {
    emit('notify', {
      message: `清除失败: ${err.message}`,
      type: 'error'
    })
  } finally {
    clearModal.value.loading = false
  }
}

function isRunning(state) {
  return state === 'running'
}

onMounted(() => {
  loadDocker()
  document.addEventListener('click', handleDocumentClick)
})

onUnmounted(() => {
  document.removeEventListener('click', handleDocumentClick)
})
</script>

<template>
  <div class="space-y-4">
    
    <!-- Docker Not Available Warning -->
    <div 
      v-if="overview && !overview.available" 
      class="p-4 rounded-xl bg-amber-50 dark:bg-amber-950/40 border border-amber-200 dark:border-amber-900/60 text-amber-900 dark:text-amber-200 flex items-start gap-3"
    >
      <AlertCircle class="w-5 h-5 text-amber-600 dark:text-amber-400 mt-0.5 flex-shrink-0" />
      <div>
        <h4 class="font-semibold text-sm">Docker 服务未连接</h4>
        <p class="text-xs text-amber-700 dark:text-amber-300 mt-1">
          {{ overview.error || '无法连接宿主机 /var/run/docker.sock，请确保 Docker 已启动且当前运行用户具有访问权限。' }}
        </p>
      </div>
    </div>

    <!-- Controls & Segment Switcher Bar -->
    <div class="flex flex-col lg:flex-row items-stretch lg:items-center justify-between gap-3 bg-white dark:bg-neutral-900 p-4 rounded-xl border border-neutral-200 dark:border-neutral-800/80">
      
      <!-- Sub-Tab Segment Switcher -->
      <div class="flex items-center gap-1 bg-neutral-100 dark:bg-neutral-950 p-1 rounded-xl border border-neutral-200/60 dark:border-neutral-800/60 flex-shrink-0 flex-wrap">
        <button
          @click="currentSubTab = 'stacks'"
          class="flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium transition-all duration-150 btn-interaction whitespace-nowrap"
          :class="currentSubTab === 'stacks' 
            ? 'bg-white dark:bg-neutral-800 text-neutral-900 dark:text-white shadow-sm font-semibold' 
            : 'text-neutral-500 hover:text-neutral-900 dark:text-neutral-400 dark:hover:text-white'"
        >
          <Boxes class="w-3.5 h-3.5" />
          <span>栈与容器</span>
          <span v-if="overview?.totalCount" class="font-mono text-[10px] px-1.5 py-0.2 rounded bg-neutral-200 dark:bg-neutral-700 text-neutral-700 dark:text-neutral-300">
            {{ overview.totalCount }}
          </span>
        </button>

        <button
          @click="currentSubTab = 'images'"
          class="flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium transition-all duration-150 btn-interaction whitespace-nowrap"
          :class="currentSubTab === 'images' 
            ? 'bg-white dark:bg-neutral-800 text-neutral-900 dark:text-white shadow-sm font-semibold' 
            : 'text-neutral-500 hover:text-neutral-900 dark:text-neutral-400 dark:hover:text-white'"
        >
          <Layers class="w-3.5 h-3.5" />
          <span>镜像仓库</span>
        </button>

        <button
          @click="currentSubTab = 'volumes'"
          class="flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium transition-all duration-150 btn-interaction whitespace-nowrap"
          :class="currentSubTab === 'volumes' 
            ? 'bg-white dark:bg-neutral-800 text-neutral-900 dark:text-white shadow-sm font-semibold' 
            : 'text-neutral-500 hover:text-neutral-900 dark:text-neutral-400 dark:hover:text-white'"
        >
          <Database class="w-3.5 h-3.5" />
          <span>数据卷</span>
        </button>

        <button
          @click="currentSubTab = 'networks'"
          class="flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium transition-all duration-150 btn-interaction whitespace-nowrap"
          :class="currentSubTab === 'networks' 
            ? 'bg-white dark:bg-neutral-800 text-neutral-900 dark:text-white shadow-sm font-semibold' 
            : 'text-neutral-500 hover:text-neutral-900 dark:text-neutral-400 dark:hover:text-white'"
        >
          <Radio class="w-3.5 h-3.5" />
          <span>网络透视</span>
        </button>

        <button
          @click="currentSubTab = 'prune'"
          class="flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium transition-all duration-150 btn-interaction whitespace-nowrap"
          :class="currentSubTab === 'prune' 
            ? 'bg-white dark:bg-neutral-800 text-emerald-600 dark:text-emerald-400 shadow-sm font-semibold' 
            : 'text-neutral-500 hover:text-neutral-900 dark:text-neutral-400 dark:hover:text-white'"
        >
          <Sparkles class="w-3.5 h-3.5 text-emerald-500" />
          <span>存储瘦身</span>
        </button>
      </div>

      <!-- Action Buttons -->
      <div class="flex items-center gap-2 flex-wrap">
        <!-- Scan Paths Settings Button -->
        <button
          v-if="currentSubTab === 'stacks'"
          @click="openScanPathsModal"
          class="flex items-center gap-1.5 px-3 py-2 rounded-lg text-xs font-medium bg-neutral-100 dark:bg-neutral-800 text-neutral-600 dark:text-neutral-300 border border-neutral-200 dark:border-neutral-700 hover:text-neutral-900 dark:hover:text-white transition-colors btn-interaction whitespace-nowrap"
          title="配置 Docker Compose 项目自动扫描根目录"
        >
          <FolderCog class="w-3.5 h-3.5 text-blue-500" />
          <span>扫描目录设置</span>
        </button>

        <!-- Port Finder Toggle -->
        <button
          v-if="currentSubTab === 'stacks'"
          @click="showPortFinder = true"
          class="flex items-center gap-1.5 px-3 py-2 rounded-lg text-xs font-medium bg-neutral-100 dark:bg-neutral-800 text-neutral-600 dark:text-neutral-300 border border-neutral-200 dark:border-neutral-700 hover:text-neutral-900 dark:hover:text-white transition-colors btn-interaction whitespace-nowrap"
          title="打开可用端口探测推荐工具，查找可用的最小空闲端口"
        >
          <Sparkles class="w-3.5 h-3.5 text-amber-500" />
          <span>可用端口探测</span>
        </button>

        <!-- Refresh Button -->
        <button
          @click="loadDocker"
          :disabled="loading"
          class="flex items-center justify-center gap-1.5 px-3 py-2 rounded-lg text-xs font-medium bg-neutral-900 hover:bg-neutral-800 dark:bg-neutral-100 dark:hover:bg-neutral-200 text-white dark:text-neutral-900 transition-all btn-interaction disabled:opacity-60 whitespace-nowrap"
        >
          <RefreshCw class="w-3.5 h-3.5" :class="{ 'animate-spin': loading }" />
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

    <!-- ============================================== -->
    <!-- TAB 1: Compose Stacks & Containers Section     -->
    <!-- ============================================== -->
    <div v-if="currentSubTab === 'stacks'" class="space-y-4">
      
      <!-- Stats summary for Stacks -->
      <div v-if="overview?.available" class="flex items-center justify-between p-3.5 rounded-xl bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 text-xs font-mono">
        <div class="flex items-center gap-2">
          <Boxes class="w-4 h-4 text-neutral-400" />
          <span class="text-neutral-600 dark:text-neutral-400">容器总计: <strong class="text-neutral-900 dark:text-white">{{ overview.totalCount }}</strong></span>
          <span class="text-neutral-300 dark:text-neutral-700">·</span>
          <span>运行中: <strong class="text-emerald-500">{{ overview.runningCount }}</strong></span>
          <span class="text-neutral-300 dark:text-neutral-700">·</span>
          <span>已停止: <strong class="text-neutral-400">{{ overview.stoppedCount }}</strong></span>
          <span class="text-neutral-300 dark:text-neutral-700">·</span>
          <span>未上线项目: <strong class="text-rose-500">{{ offlineStacksCount }}</strong></span>
        </div>
      </div>

    <!-- Compose Stacks Section -->
    <div v-if="overview?.stacks && overview.stacks.length > 0" class="space-y-4">
      <div class="text-xs font-semibold uppercase tracking-wider text-neutral-400">
        Docker Compose 项目栈 · {{ overview.stacks.length }} 项目
      </div>

      <div 
        v-for="stack in sortedStacks" 
        :key="stack.name"
        class="card-base relative transition-all duration-150"
        :class="[
          activeMenuStack === stack.name ? 'z-30 ring-1 ring-neutral-300 dark:ring-neutral-700' : 'z-10',
          (!stack.running || stack.running === 0) ? 'opacity-65 dark:opacity-50 hover:opacity-100' : ''
        ]"
      >
        <!-- Stack Header: 3-column aligned layout so ports line up vertically across all stacks -->
        <div 
          class="p-4 bg-neutral-50/80 dark:bg-neutral-950/60 grid grid-cols-1 md:grid-cols-[260px_1fr_auto] lg:grid-cols-[300px_1fr_auto] items-center gap-4 transition-colors"
          :class="isCollapsed(stack.name) ? 'rounded-xl' : 'rounded-t-xl border-b border-neutral-200 dark:border-neutral-800'"
        >
          
          <!-- Column 1: Stack Title & Running status (Left fixed width) -->
          <div 
            @click="toggleCollapse(stack.name)"
            class="flex items-center gap-2.5 cursor-pointer select-none group min-w-0"
          >
            <component 
              :is="isCollapsed(stack.name) ? ChevronRight : ChevronDown" 
              class="w-4 h-4 text-neutral-400 group-hover:text-neutral-700 dark:group-hover:text-neutral-200 transition-colors flex-shrink-0"
            />
            <div class="min-w-0">
              <div class="flex items-center gap-2">
                <span class="font-bold text-sm text-neutral-900 dark:text-white font-mono truncate" :title="stack.name">{{ stack.name }}</span>
                <span 
                  class="px-2 py-0.5 rounded-full text-[10px] font-mono font-medium whitespace-nowrap transition-colors" 
                  :class="[
                    stack.running > 0 && stack.running === stack.total 
                      ? 'bg-emerald-500/10 text-emerald-600 dark:text-emerald-400 border border-emerald-500/20' 
                      : stack.running > 0 
                        ? 'bg-amber-500/10 text-amber-600 dark:text-amber-400 border border-amber-500/20' 
                        : 'bg-neutral-200 dark:bg-neutral-800 text-neutral-500 dark:text-neutral-400 border border-neutral-300/40 dark:border-neutral-700/40'
                  ]"
                >
                  <template v-if="!stack.running || stack.running === 0">未上线</template>
                  <template v-else>{{ stack.running }}/{{ stack.total }} 运行中</template>
                </span>
              </div>
              <p v-if="stack.workingDir" class="text-[11px] text-neutral-400 font-mono mt-0.5 truncate max-w-[240px]" :title="stack.workingDir">
                {{ stack.workingDir }}
              </p>
            </div>
          </div>

          <!-- Column 2: Host Ports (Differentiated WebUI vs API vs Communication vs Offline) -->
          <div class="flex items-center gap-1.5 flex-wrap min-w-0">
            <template v-if="getStackPortDetails(stack).length > 0">
              <template v-for="pt in getStackPortDetails(stack)" :key="pt.port">
                <!-- Offline Stack Port: Neutral unprobed badge -->
                <span 
                  v-if="pt.offline || pt.serviceType === 'unprobed'"
                  class="inline-flex items-center px-1.5 py-0.5 rounded bg-neutral-100 dark:bg-neutral-800 text-neutral-500 dark:text-neutral-400 border border-neutral-200/60 dark:border-neutral-700/60 font-mono text-[11px] cursor-default select-none"
                  :title="`栈未上线 · 待映射端口 ${pt.port}`"
                >
                  <span>{{ pt.port }}</span>
                </span>

                <!-- Online Web UI: Clickable -->
                <button 
                  v-else-if="pt.serviceType === 'web'"
                  @click.stop="openPortUrl(pt.port)"
                  class="group/pt inline-flex items-center gap-1 px-1.5 py-0.5 rounded bg-blue-500/15 text-blue-600 dark:text-blue-400 border border-blue-500/30 font-mono text-[11px] font-bold whitespace-nowrap hover:bg-blue-500/25 shadow-sm shadow-blue-500/10 transition-all cursor-pointer"
                  title="Web UI 网页服务 · 点击在新标签页打开"
                >
                  <Globe class="w-3 h-3 text-blue-500 flex-shrink-0" />
                  <span>{{ pt.port }}</span>
                  <ExternalLink class="w-2.5 h-2.5 opacity-40 group-hover/pt:opacity-100 transition-opacity flex-shrink-0" />
                </button>

                <!-- Online HTTP API: Clickable -->
                <button 
                  v-else-if="pt.serviceType === 'api'"
                  @click.stop="openPortUrl(pt.port)"
                  class="group/pt inline-flex items-center gap-1 px-1.5 py-0.5 rounded bg-indigo-500/15 text-indigo-600 dark:text-indigo-400 border border-indigo-500/30 font-mono text-[11px] font-bold whitespace-nowrap hover:bg-indigo-500/25 shadow-sm shadow-indigo-500/10 transition-all cursor-pointer"
                  :title="`HTTP API 接口 · 点击在浏览器打开 (${pt.port})`"
                >
                  <Zap class="w-3 h-3 text-indigo-500 flex-shrink-0" />
                  <span>{{ pt.port }}</span>
                  <ExternalLink class="w-2.5 h-2.5 opacity-40 group-hover/pt:opacity-100 transition-opacity flex-shrink-0" />
                </button>

                <!-- Database: Non-clickable -->
                <span 
                  v-else-if="pt.serviceType === 'db'"
                  class="inline-flex items-center gap-1 px-1.5 py-0.5 rounded bg-amber-500/10 dark:bg-amber-500/15 text-amber-600 dark:text-amber-400 border border-amber-500/25 font-mono text-[11px] font-medium whitespace-nowrap cursor-default select-none opacity-80"
                  :title="`数据库通讯端口 (${pt.port})`"
                >
                  <Database class="w-2.5 h-2.5 text-amber-500 flex-shrink-0" />
                  <span>{{ pt.port }}</span>
                </span>

                <!-- TCP/Proxy/UDP: Non-clickable -->
                <span 
                  v-else
                  class="inline-flex items-center gap-1 px-1.5 py-0.5 rounded bg-neutral-100 dark:bg-neutral-800 text-neutral-500 dark:text-neutral-400 border border-neutral-200 dark:border-neutral-700/60 font-mono text-[11px] whitespace-nowrap cursor-default select-none opacity-75"
                  :title="`后端通讯端口 (${pt.port})`"
                >
                  <Radio class="w-2.5 h-2.5 text-neutral-400 flex-shrink-0" />
                  <span>{{ pt.port }}</span>
                </span>
              </template>
            </template>
            <span v-else class="text-[11px] text-neutral-400 font-mono italic">
              无端口占用
            </span>
          </div>

          <!-- Column 3: Stack Actions (3-dots Dropdown Menu) -->
          <div class="relative stack-menu-container flex items-center justify-end flex-shrink-0">
            <button
              @click.stop="toggleMenu(stack.name)"
              :disabled="actionLoading[stack.name]"
              class="p-1.5 rounded-lg text-neutral-500 hover:text-neutral-900 dark:hover:text-white hover:bg-neutral-200/70 dark:hover:bg-neutral-800 transition-colors btn-interaction disabled:opacity-50"
              title="操作菜单"
            >
              <RefreshCw v-if="actionLoading[stack.name]" class="w-4 h-4 animate-spin text-neutral-600 dark:text-neutral-400" />
              <MoreVertical v-else class="w-4 h-4" />
            </button>

            <!-- Dropdown Popover Menu -->
            <div 
              v-if="activeMenuStack === stack.name"
              class="absolute right-0 top-full mt-1.5 z-50 w-36 py-1.5 rounded-xl bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 shadow-2xl text-xs animate-in fade-in zoom-in-95 duration-100 font-sans"
            >
              <button
                @click.stop="executeStackMenuAction(stack.name, 'up')"
                class="w-full flex items-center gap-2 px-3 py-2 text-left text-neutral-700 dark:text-neutral-300 hover:bg-neutral-100 dark:hover:bg-neutral-800/80 transition-colors"
              >
                <Play class="w-3.5 h-3.5 text-emerald-500 flex-shrink-0" />
                <span>上线</span>
              </button>
              <button
                @click.stop="executeStackMenuAction(stack.name, 'restart')"
                class="w-full flex items-center gap-2 px-3 py-2 text-left text-neutral-700 dark:text-neutral-300 hover:bg-neutral-100 dark:hover:bg-neutral-800/80 transition-colors"
              >
                <RotateCcw class="w-3.5 h-3.5 text-blue-500 flex-shrink-0" />
                <span>重启</span>
              </button>
              <button
                @click.stop="executeStackMenuAction(stack.name, 'down')"
                class="w-full flex items-center gap-2 px-3 py-2 text-left text-neutral-700 dark:text-neutral-300 hover:bg-neutral-100 dark:hover:bg-neutral-800/80 transition-colors"
              >
                <ArrowDownCircle class="w-3.5 h-3.5 text-rose-500 flex-shrink-0" />
                <span>下线</span>
              </button>
              <button
                @click.stop="executeStackMenuAction(stack.name, 'upgrade')"
                class="w-full flex items-center gap-2 px-3 py-2 text-left text-neutral-700 dark:text-neutral-300 hover:bg-neutral-100 dark:hover:bg-neutral-800/80 transition-colors"
              >
                <ArrowUpCircle class="w-3.5 h-3.5 text-purple-500 flex-shrink-0" />
                <span>升级</span>
              </button>
              
              <div class="border-t border-neutral-100 dark:border-neutral-800 my-1"></div>

              <button
                @click.stop="promptClearStack(stack)"
                class="w-full flex items-center gap-2 px-3 py-2 text-left text-rose-600 dark:text-rose-400 hover:bg-rose-50 dark:hover:bg-rose-950/40 transition-colors font-medium"
              >
                <Trash2 class="w-3.5 h-3.5 text-rose-500 flex-shrink-0" />
                <span>清除栈</span>
              </button>
            </div>
          </div>
        </div>

        <!-- Stack Container Table -->
        <div v-show="!isCollapsed(stack.name)" class="overflow-x-auto overflow-hidden rounded-b-xl">
          <table class="w-full text-left text-xs">
            <thead class="bg-neutral-50/50 dark:bg-neutral-900/50 text-neutral-400 font-medium border-b border-neutral-200/50 dark:border-neutral-800/50 whitespace-nowrap">
              <tr>
                <th class="py-2.5 px-4">容器名 · 服务</th>
                <th class="py-2.5 px-4">镜像</th>
                <th class="py-2.5 px-4">状态</th>
                <th class="py-2.5 px-4">占用端口</th>
                <th class="py-2.5 px-4 text-right">操作</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-neutral-100 dark:divide-neutral-800/40 font-mono">
              <tr 
                v-for="c in stack.containers" 
                :key="c.id"
                class="hover:bg-neutral-50/80 dark:hover:bg-neutral-800/30 transition-colors"
              >
                <!-- Container Name -->
                <td class="py-3 px-4 font-sans">
                  <div class="flex items-center gap-2">
                    <span 
                      class="w-2 h-2 rounded-full flex-shrink-0"
                      :class="isRunning(c.state) ? 'bg-emerald-500 shadow-sm shadow-emerald-500/50' : 'bg-neutral-400'"
                    ></span>
                    <div>
                      <div class="font-bold text-neutral-900 dark:text-white">{{ c.displayName }}</div>
                      <div v-if="c.service" class="text-[10px] text-neutral-400 font-mono">service: {{ c.service }}</div>
                    </div>
                  </div>
                </td>

                <!-- Image -->
                <td class="py-3 px-4 text-neutral-600 dark:text-neutral-300 truncate max-w-[200px]" :title="c.image">
                  {{ c.image }}
                </td>

                <!-- Status -->
                <td class="py-3 px-4">
                  <span 
                    class="inline-block px-1.5 py-0.5 rounded text-[10px] font-semibold uppercase"
                    :class="isRunning(c.state) ? 'bg-emerald-500/10 text-emerald-600 dark:text-emerald-400' : 'bg-neutral-200 dark:bg-neutral-800 text-neutral-500 dark:text-neutral-400'"
                  >
                    {{ c.status }}
                  </span>
                </td>

                <!-- Ports -->
                <td class="py-3 px-4 text-[11px] whitespace-nowrap">
                  <div v-if="getContainerPortDetails(c, (!stack.running || stack.running === 0)).length > 0" class="flex flex-wrap gap-1">
                    <template v-for="pt in getContainerPortDetails(c, (!stack.running || stack.running === 0))" :key="pt.port">
                      <!-- Offline Port -->
                      <span 
                        v-if="pt.offline || pt.serviceType === 'unprobed'"
                        class="inline-flex items-center px-1.5 py-0.5 rounded bg-neutral-100 dark:bg-neutral-800 text-neutral-500 dark:text-neutral-400 border border-neutral-200/60 dark:border-neutral-700/60 font-mono text-[10px] cursor-default select-none"
                        :title="`未运行 · 端口 ${pt.port}`"
                      >
                        <span>{{ pt.port }}</span>
                      </span>

                      <!-- Online WebUI -->
                      <button 
                        v-else-if="pt.serviceType === 'web'"
                        @click.stop="openPortUrl(pt.port)"
                        class="group/cpt inline-flex items-center gap-1 px-1.5 py-0.5 rounded bg-blue-500/15 text-blue-600 dark:text-blue-400 border border-blue-500/30 font-mono text-[10px] font-bold hover:bg-blue-500/25 transition-all cursor-pointer"
                        title="Web UI 网页服务 · 点击在新标签页打开"
                      >
                        <Globe class="w-2.5 h-2.5 text-blue-500 flex-shrink-0" />
                        <span>{{ pt.port }}</span>
                        <ExternalLink class="w-2 h-2 opacity-40 group-hover/cpt:opacity-100 transition-opacity flex-shrink-0" />
                      </button>

                      <!-- Online API -->
                      <button 
                        v-else-if="pt.serviceType === 'api'"
                        @click.stop="openPortUrl(pt.port)"
                        class="group/cpt inline-flex items-center gap-1 px-1.5 py-0.5 rounded bg-indigo-500/15 text-indigo-600 dark:text-indigo-400 border border-indigo-500/30 font-mono text-[10px] font-bold hover:bg-indigo-500/25 transition-all cursor-pointer"
                        :title="`HTTP API 接口 · 点击在浏览器打开 (${pt.port})`"
                      >
                        <Zap class="w-2.5 h-2.5 text-indigo-500 flex-shrink-0" />
                        <span>{{ pt.port }}</span>
                        <ExternalLink class="w-2 h-2 opacity-40 group-hover/cpt:opacity-100 transition-opacity flex-shrink-0" />
                      </button>

                      <!-- DB Non-clickable -->
                      <span 
                        v-else-if="pt.serviceType === 'db'"
                        class="inline-flex items-center gap-1 px-1.5 py-0.5 rounded bg-amber-500/10 text-amber-600 dark:text-amber-400 border border-amber-500/20 font-mono text-[10px] font-medium cursor-default select-none opacity-80"
                        :title="`数据库通讯端口 (${pt.port})`"
                      >
                        <Database class="w-2.5 h-2.5 text-amber-500 flex-shrink-0" />
                        <span>{{ pt.port }}</span>
                      </span>

                      <!-- TCP Non-clickable -->
                      <span 
                        v-else
                        class="inline-flex items-center gap-1 px-1.5 py-0.5 rounded bg-neutral-100 dark:bg-neutral-800 text-neutral-500 dark:text-neutral-400 border border-neutral-200 dark:border-neutral-700/60 font-mono text-[10px] cursor-default select-none opacity-75"
                        :title="`后端通讯端口 (${pt.port})`"
                      >
                        <Radio class="w-2.5 h-2.5 text-neutral-400 flex-shrink-0" />
                        <span>{{ pt.port }}</span>
                      </span>
                    </template>
                  </div>
                  <span v-else class="text-neutral-400">-</span>
                </td>

                <!-- Actions -->
                <td class="py-3 px-4 text-right font-sans">
                  <div class="flex items-center justify-end gap-1">
                    <button
                      v-if="!isRunning(c.state)"
                      @click="handleContainerAction(c, 'start')"
                      :disabled="actionLoading[c.id]"
                      class="p-1.5 rounded hover:bg-emerald-50 dark:hover:bg-emerald-950 text-emerald-600 dark:text-emerald-400 transition-colors"
                      title="启动容器"
                    >
                      <Play class="w-3.5 h-3.5" />
                    </button>
                    <button
                      v-if="isRunning(c.state)"
                      @click="handleContainerAction(c, 'stop')"
                      :disabled="actionLoading[c.id]"
                      class="p-1.5 rounded hover:bg-rose-50 dark:hover:bg-rose-950 text-rose-600 dark:text-rose-400 transition-colors"
                      title="停止容器"
                    >
                      <Square class="w-3.5 h-3.5" />
                    </button>
                    <button
                      @click="handleContainerAction(c, 'restart')"
                      :disabled="actionLoading[c.id]"
                      class="p-1.5 rounded hover:bg-blue-50 dark:hover:bg-blue-950 text-blue-600 dark:text-blue-400 transition-colors"
                      title="重启容器"
                    >
                      <RotateCcw class="w-3.5 h-3.5" />
                    </button>
                    <!-- Shell Exec Button -->
                    <button
                      v-if="isRunning(c.state)"
                      @click="emit('viewExec', c)"
                      class="p-1.5 rounded hover:bg-blue-50 dark:hover:bg-blue-950 text-blue-600 dark:text-blue-400 transition-colors"
                      title="进入容器内部 Shell 终端"
                    >
                      <TerminalIcon class="w-3.5 h-3.5" />
                    </button>
                    <!-- Logs Button -->
                    <button
                      @click="emit('viewLogs', c)"
                      class="p-1.5 rounded hover:bg-neutral-200 dark:hover:bg-neutral-800 text-neutral-600 dark:text-neutral-300 transition-colors"
                      title="查看实时日志"
                    >
                      <FileText class="w-3.5 h-3.5" />
                    </button>
                  </div>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </div>

    <!-- Standalone Containers Section -->
    <div v-if="overview?.standalone && overview.standalone.length > 0" class="space-y-4">
      <div class="text-xs font-semibold uppercase tracking-wider text-neutral-400">
        独立容器 · {{ overview.standalone.length }} 容器
      </div>

      <div class="card-base overflow-hidden">
        <div class="overflow-x-auto">
          <table class="w-full text-left text-xs">
            <thead class="bg-neutral-50/80 dark:bg-neutral-950/80 text-neutral-400 font-medium border-b border-neutral-200 dark:border-neutral-800 whitespace-nowrap">
              <tr>
                <th class="py-3 px-4">容器名</th>
                <th class="py-3 px-4">镜像</th>
                <th class="py-3 px-4">状态</th>
                <th class="py-3 px-4">占用端口</th>
                <th class="py-3 px-4 text-right">操作</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-neutral-100 dark:divide-neutral-800/60 font-mono">
              <tr 
                v-for="c in overview.standalone" 
                :key="c.id"
                class="hover:bg-neutral-50/80 dark:hover:bg-neutral-800/30 transition-colors"
              >
                <!-- Container Name -->
                <td class="py-3 px-4 font-sans">
                  <div class="flex items-center gap-2">
                    <span 
                      class="w-2 h-2 rounded-full flex-shrink-0"
                      :class="isRunning(c.state) ? 'bg-emerald-500' : 'bg-neutral-400'"
                    ></span>
                    <div>
                      <div class="font-bold text-neutral-900 dark:text-white">{{ c.displayName }}</div>
                      <div class="text-[10px] text-neutral-400 font-mono">{{ c.shortId }}</div>
                    </div>
                  </div>
                </td>

                <!-- Image -->
                <td class="py-3 px-4 text-neutral-600 dark:text-neutral-300 truncate max-w-[200px]" :title="c.image">
                  {{ c.image }}
                </td>

                <!-- Status -->
                <td class="py-3 px-4">
                  <span 
                    class="inline-block px-1.5 py-0.5 rounded text-[10px] font-semibold uppercase"
                    :class="isRunning(c.state) ? 'bg-emerald-500/10 text-emerald-600 dark:text-emerald-400' : 'bg-neutral-200 dark:bg-neutral-800 text-neutral-500 dark:text-neutral-400'"
                  >
                    {{ c.status }}
                  </span>
                </td>

                <!-- Ports -->
                <td class="py-3 px-4 text-[11px] whitespace-nowrap">
                  <div v-if="getContainerPortDetails(c).length > 0" class="flex flex-wrap gap-1">
                    <template v-for="pt in getContainerPortDetails(c)" :key="pt.port">
                      <!-- Offline Port -->
                      <span 
                        v-if="pt.offline || pt.serviceType === 'unprobed'"
                        class="inline-flex items-center px-1.5 py-0.5 rounded bg-neutral-100 dark:bg-neutral-800 text-neutral-500 dark:text-neutral-400 border border-neutral-200/60 dark:border-neutral-700/60 font-mono text-[10px] cursor-default select-none"
                        :title="`容器已停止 · 端口 ${pt.port}`"
                      >
                        <span>{{ pt.port }}</span>
                      </span>

                      <!-- Online WebUI -->
                      <button 
                        v-else-if="pt.serviceType === 'web'"
                        @click.stop="openPortUrl(pt.port)"
                        class="group/spt inline-flex items-center gap-1 px-1.5 py-0.5 rounded bg-blue-500/15 text-blue-600 dark:text-blue-400 border border-blue-500/30 font-mono text-[10px] font-bold hover:bg-blue-500/25 transition-all cursor-pointer"
                        title="Web UI 网页服务 · 点击在新标签页打开"
                      >
                        <Globe class="w-2.5 h-2.5 text-blue-500 flex-shrink-0" />
                        <span>{{ pt.port }}</span>
                        <ExternalLink class="w-2 h-2 opacity-40 group-hover/spt:opacity-100 transition-opacity flex-shrink-0" />
                      </button>

                      <!-- Online API -->
                      <button 
                        v-else-if="pt.serviceType === 'api'"
                        @click.stop="openPortUrl(pt.port)"
                        class="group/spt inline-flex items-center gap-1 px-1.5 py-0.5 rounded bg-indigo-500/15 text-indigo-600 dark:text-indigo-400 border border-indigo-500/30 font-mono text-[10px] font-bold hover:bg-indigo-500/25 transition-all cursor-pointer"
                        :title="`HTTP API 接口 · 点击在浏览器打开 (${pt.port})`"
                      >
                        <Zap class="w-2.5 h-2.5 text-indigo-500 flex-shrink-0" />
                        <span>{{ pt.port }}</span>
                        <ExternalLink class="w-2 h-2 opacity-40 group-hover/spt:opacity-100 transition-opacity flex-shrink-0" />
                      </button>

                      <!-- DB Non-clickable -->
                      <span 
                        v-else-if="pt.serviceType === 'db'"
                        class="inline-flex items-center gap-1 px-1.5 py-0.5 rounded bg-amber-500/10 text-amber-600 dark:text-amber-400 border border-amber-500/20 font-mono text-[10px] font-medium cursor-default select-none opacity-80"
                        :title="`数据库通讯端口 (${pt.port})`"
                      >
                        <Database class="w-2.5 h-2.5 text-amber-500 flex-shrink-0" />
                        <span>{{ pt.port }}</span>
                      </span>

                      <!-- TCP Non-clickable -->
                      <span 
                        v-else
                        class="inline-flex items-center gap-1 px-1.5 py-0.5 rounded bg-neutral-100 dark:bg-neutral-800 text-neutral-500 dark:text-neutral-400 border border-neutral-200 dark:border-neutral-700/60 font-mono text-[10px] cursor-default select-none opacity-75"
                        :title="`后端通讯端口 (${pt.port})`"
                      >
                        <Radio class="w-2.5 h-2.5 text-neutral-400 flex-shrink-0" />
                        <span>{{ pt.port }}</span>
                      </span>
                    </template>
                  </div>
                  <span v-else class="text-neutral-400">-</span>
                </td>

                <!-- Actions -->
                <td class="py-3 px-4 text-right font-sans">
                  <div class="flex items-center justify-end gap-1">
                    <button
                      v-if="!isRunning(c.state)"
                      @click="handleContainerAction(c, 'start')"
                      :disabled="actionLoading[c.id]"
                      class="p-1.5 rounded hover:bg-emerald-50 dark:hover:bg-emerald-950 text-emerald-600 dark:text-emerald-400 transition-colors"
                      title="启动容器"
                    >
                      <Play class="w-3.5 h-3.5" />
                    </button>
                    <button
                      v-if="isRunning(c.state)"
                      @click="handleContainerAction(c, 'stop')"
                      :disabled="actionLoading[c.id]"
                      class="p-1.5 rounded hover:bg-rose-50 dark:hover:bg-rose-950 text-rose-600 dark:text-rose-400 transition-colors"
                      title="停止容器"
                    >
                      <Square class="w-3.5 h-3.5" />
                    </button>
                    <button
                      @click="handleContainerAction(c, 'restart')"
                      :disabled="actionLoading[c.id]"
                      class="p-1.5 rounded hover:bg-blue-50 dark:hover:bg-blue-950 text-blue-600 dark:text-blue-400 transition-colors"
                      title="重启容器"
                    >
                      <RotateCcw class="w-3.5 h-3.5" />
                    </button>
                    <!-- Shell Exec Button -->
                    <button
                      v-if="isRunning(c.state)"
                      @click="emit('viewExec', c)"
                      class="p-1.5 rounded hover:bg-blue-50 dark:hover:bg-blue-950 text-blue-600 dark:text-blue-400 transition-colors"
                      title="进入容器内部 Shell 终端"
                    >
                      <TerminalIcon class="w-3.5 h-3.5" />
                    </button>
                    <!-- Logs Button -->
                    <button
                      @click="emit('viewLogs', c)"
                      class="p-1.5 rounded hover:bg-neutral-200 dark:hover:bg-neutral-800 text-neutral-600 dark:text-neutral-300 transition-colors"
                      title="查看实时日志"
                    >
                      <FileText class="w-3.5 h-3.5" />
                    </button>
                  </div>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </div>

    <!-- Empty State -->
    <div 
      v-if="overview?.available && (!overview.stacks || overview.stacks.length === 0) && (!overview.standalone || overview.standalone.length === 0)"
      class="card-base p-12 text-center text-neutral-400 font-sans"
    >
      <Box class="w-10 h-10 mx-auto text-neutral-300 dark:text-neutral-700 mb-3" />
      <h3 class="text-sm font-semibold text-neutral-700 dark:text-neutral-300">未发现任何 Docker 容器</h3>
      <p class="text-xs text-neutral-500 mt-1">当前 Docker 环境中没有运行或停止的容器。</p>
    </div>

    </div>

    <!-- ============================================== -->
    <!-- TAB 2: Images Management View                  -->
    <!-- ============================================== -->
    <DockerImagesView 
      v-else-if="currentSubTab === 'images'" 
      @notify="(n) => emit('notify', n)"
    />

    <!-- ============================================== -->
    <!-- TAB 3: Volumes Management View                 -->
    <!-- ============================================== -->
    <DockerVolumesView 
      v-else-if="currentSubTab === 'volumes'" 
      @notify="(n) => emit('notify', n)"
    />

    <!-- ============================================== -->
    <!-- TAB 4: Networks Management View                -->
    <!-- ============================================== -->
    <DockerNetworksView 
      v-else-if="currentSubTab === 'networks'" 
      @notify="(n) => emit('notify', n)"
    />

    <!-- ============================================== -->
    <!-- TAB 5: Storage Prune Center View               -->
    <!-- ============================================== -->
    <DockerPruneView 
      v-else-if="currentSubTab === 'prune'" 
      @notify="(n) => emit('notify', n)"
      @refreshAll="loadDocker"
    />

    <!-- Custom Confirmation Modal for Clearing Stack -->
    <Teleport to="body">
      <Transition
        enter-active-class="transition duration-200 ease-out"
        enter-from-class="opacity-0"
        enter-to-class="opacity-100"
        leave-active-class="transition duration-150 ease-in"
        leave-from-class="opacity-100"
        leave-to-class="opacity-0"
      >
        <div 
          v-if="clearModal.visible"
          class="fixed inset-0 z-50 bg-black/15 dark:bg-black/35 backdrop-blur-md flex items-center justify-center p-4 transition-all"
          @click.self="!clearModal.loading && (clearModal.visible = false)"
        >
          <div class="bg-white dark:bg-neutral-900 border border-neutral-200/80 dark:border-neutral-800 rounded-2xl shadow-2xl max-w-md w-full p-6 space-y-4 animate-in fade-in zoom-in-95 duration-200">
            
            <div class="flex items-start gap-3">
              <div class="p-2.5 rounded-xl bg-rose-500/10 text-rose-600 dark:text-rose-400 flex-shrink-0">
                <Trash2 class="w-5 h-5" />
              </div>
              <div class="min-w-0 flex-1">
                <h3 class="text-base font-bold text-neutral-900 dark:text-white">
                  确认彻底清除栈？
                </h3>
                <p class="text-xs text-neutral-500 dark:text-neutral-400 mt-1">
                  将对项目栈 <strong class="font-mono text-neutral-900 dark:text-white">{{ clearModal.stack?.name }}</strong> 执行彻底清除程序。
                </p>
              </div>
            </div>

            <div class="p-3.5 rounded-xl bg-neutral-50 dark:bg-neutral-950/70 border border-neutral-200/60 dark:border-neutral-800/80 text-xs space-y-2.5 font-sans">
              <div v-if="clearModal.stack?.workingDir" class="flex items-center justify-between text-neutral-500 font-mono text-[11px] truncate">
                <span>工作目录:</span>
                <span class="text-neutral-800 dark:text-neutral-200 truncate max-w-[230px]" :title="clearModal.stack.workingDir">
                  {{ clearModal.stack.workingDir }}
                </span>
              </div>
              <div class="flex items-center justify-between text-neutral-500">
                <span>关联容器:</span>
                <span class="font-mono font-medium text-neutral-800 dark:text-neutral-200">{{ clearModal.stack?.total }} 个容器</span>
              </div>
              <div class="pt-2 text-[11px] border-t border-neutral-200/50 dark:border-neutral-800/50 space-y-1.5">
                <div class="font-semibold text-rose-600 dark:text-rose-400 flex items-center gap-1">
                  <span>清除操作说明：</span>
                </div>
                <ul class="list-disc list-inside space-y-1 text-neutral-600 dark:text-neutral-400">
                  <li>执行 <code class="font-mono bg-neutral-200/60 dark:bg-neutral-800 px-1 py-0.5 rounded text-[10px]">docker compose down -v</code> 停止并移除关联容器与网络</li>
                  <li><strong>只清理 Docker 虚拟卷 (Named Volumes)</strong>，外部<strong>挂载卷 (Bind Mounts) 绝对不受影响</strong></li>
                  <li>删除当前栈自身的项目工作目录文件</li>
                </ul>
              </div>
            </div>

            <!-- Action Buttons -->
            <div class="flex items-center justify-end gap-2 pt-2 font-sans">
              <button
                @click="clearModal.visible = false"
                :disabled="clearModal.loading"
                class="px-4 py-2 rounded-xl text-xs font-medium bg-neutral-100 hover:bg-neutral-200 dark:bg-neutral-800 dark:hover:bg-neutral-700 text-neutral-700 dark:text-neutral-300 transition-colors btn-interaction disabled:opacity-50"
              >
                取消
              </button>
              <button
                @click="confirmClearStack"
                :disabled="clearModal.loading"
                class="flex items-center gap-1.5 px-4 py-2 rounded-xl text-xs font-medium bg-rose-600 hover:bg-rose-700 text-white shadow-sm shadow-rose-600/30 transition-all btn-interaction disabled:opacity-50"
              >
                <RefreshCw v-if="clearModal.loading" class="w-3.5 h-3.5 animate-spin" />
                <Trash2 v-else class="w-3.5 h-3.5" />
                <span>{{ clearModal.loading ? '正在执行清除...' : '确认清除' }}</span>
              </button>
            </div>

          </div>
        </div>
      </Transition>
    </Teleport>

    <!-- Scan Paths Settings Modal -->
    <Teleport to="body">
      <Transition
        enter-active-class="transition duration-200 ease-out"
        enter-from-class="opacity-0"
        enter-to-class="opacity-100"
        leave-active-class="transition duration-150 ease-in"
        leave-from-class="opacity-100"
        leave-to-class="opacity-0"
      >
        <div 
          v-if="scanPathsModal.visible"
          class="fixed inset-0 z-50 bg-black/15 dark:bg-black/35 backdrop-blur-md flex items-center justify-center p-4 transition-all"
          @click.self="!scanPathsModal.saving && (scanPathsModal.visible = false)"
        >
          <div class="bg-white dark:bg-neutral-900 border border-neutral-200/80 dark:border-neutral-800 rounded-2xl shadow-2xl max-w-lg w-full p-6 space-y-4 animate-in fade-in zoom-in-95 duration-200">
            
            <div class="flex items-start justify-between gap-3">
              <div class="flex items-center gap-2.5">
                <div class="p-2 rounded-xl bg-blue-500/10 text-blue-600 dark:text-blue-400">
                  <FolderCog class="w-5 h-5" />
                </div>
                <div>
                  <h3 class="text-base font-bold text-neutral-900 dark:text-white">
                    Compose 项目扫描目录
                  </h3>
                  <p class="text-xs text-neutral-400 mt-0.5">
                    easyPanel 会自动遍历这些根目录以纳管所有已上线或未上线的 Compose 栈
                  </p>
                </div>
              </div>
              <button 
                @click="scanPathsModal.visible = false"
                class="p-1 rounded-lg text-neutral-400 hover:text-neutral-700 dark:hover:text-neutral-200"
              >
                <X class="w-4 h-4" />
              </button>
            </div>

            <!-- Add Path Input -->
            <div class="flex items-center gap-2">
              <div class="relative flex-1">
                <Folder class="w-4 h-4 absolute left-3 top-1/2 -translate-y-1/2 text-neutral-400" />
                <input
                  v-model="scanPathsModal.newPath"
                  @keydown.enter.prevent="addScanPath()"
                  type="text"
                  placeholder="输入绝对路径 (如 /home/docker)"
                  class="w-full pl-9 pr-3 py-2 rounded-xl text-xs font-mono bg-neutral-50 dark:bg-neutral-950 border border-neutral-200 dark:border-neutral-800 text-neutral-900 dark:text-white placeholder:text-neutral-400 focus:outline-none focus:border-blue-500"
                />
              </div>
              <button
                @click="addScanPath()"
                class="flex items-center gap-1 px-3.5 py-2 rounded-xl text-xs font-medium bg-neutral-900 dark:bg-neutral-100 text-white dark:text-neutral-900 hover:bg-neutral-800 dark:hover:bg-neutral-200 transition-colors btn-interaction flex-shrink-0"
              >
                <Plus class="w-3.5 h-3.5" />
                <span>添加</span>
              </button>
            </div>

            <!-- Quick Presets -->
            <div class="flex items-center gap-2 flex-wrap text-[11px] font-mono">
              <span class="text-neutral-400">快捷添加:</span>
              <button
                v-for="preset in ['/home/docker', '/root/projects', '/opt/docker']"
                :key="preset"
                @click="addScanPath(preset)"
                class="px-2 py-0.5 rounded bg-neutral-100 dark:bg-neutral-800 text-neutral-600 dark:text-neutral-300 hover:bg-blue-500/10 hover:text-blue-600 transition-colors"
              >
                + {{ preset }}
              </button>
            </div>

            <!-- Paths List -->
            <div class="space-y-2 max-h-56 overflow-y-auto pr-1">
              <div 
                v-for="(p, idx) in scanPathsModal.paths" 
                :key="idx"
                class="flex items-center justify-between p-2.5 rounded-xl bg-neutral-50 dark:bg-neutral-950/70 border border-neutral-200/60 dark:border-neutral-800/80 text-xs font-mono group"
              >
                <div class="flex items-center gap-2 truncate">
                  <Folder class="w-3.5 h-3.5 text-blue-500 flex-shrink-0" />
                  <span class="text-neutral-800 dark:text-neutral-200 truncate">{{ p }}</span>
                </div>
                <button
                  @click="removeScanPath(idx)"
                  class="p-1 rounded text-neutral-400 hover:text-rose-500 hover:bg-rose-50 dark:hover:bg-rose-950/40 transition-colors"
                  title="删除此目录"
                >
                  <X class="w-3.5 h-3.5" />
                </button>
              </div>
            </div>

            <!-- Footer -->
            <div class="flex items-center justify-end gap-2 pt-2 border-t border-neutral-100 dark:border-neutral-800/80 font-sans">
              <button
                @click="scanPathsModal.visible = false"
                :disabled="scanPathsModal.saving"
                class="px-4 py-2 rounded-xl text-xs font-medium bg-neutral-100 hover:bg-neutral-200 dark:bg-neutral-800 dark:hover:bg-neutral-700 text-neutral-700 dark:text-neutral-300 transition-colors btn-interaction disabled:opacity-50"
              >
                取消
              </button>
              <button
                @click="handleSaveScanPaths"
                :disabled="scanPathsModal.saving"
                class="flex items-center gap-1.5 px-4 py-2 rounded-xl text-xs font-medium bg-blue-600 hover:bg-blue-700 text-white shadow-sm shadow-blue-600/30 transition-all btn-interaction disabled:opacity-50"
              >
                <RefreshCw v-if="scanPathsModal.saving" class="w-3.5 h-3.5 animate-spin" />
                <span>{{ scanPathsModal.saving ? '保存中...' : '保存并重新扫描' }}</span>
              </button>
            </div>

          </div>
        </div>
      </Transition>
    </Teleport>

  </div>
</template>
