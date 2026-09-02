<script setup>
import { ref, computed, onMounted, watch } from 'vue'
import { 
  Sparkles, 
  RefreshCw, 
  Terminal, 
  Trash2, 
  Check, 
  Copy, 
  Package, 
  Folder, 
  HardDrive, 
  Cpu, 
  Search, 
  X, 
  Layers 
} from 'lucide-vue-next'
import { 
  fetchDevEnvRuntimes, 
  fetchDevEnvEcosystem, 
  cleanDevEnvCaches, 
  removeDevEnvVersion, 
  formatBytes 
} from '../api/client'
import ConfirmModal from './ConfirmModal.vue'

const emit = defineEmits(['notify'])

// Fast runtime tabs list
const runtimes = ref([])
const activeEnvId = ref('')
const initialLoading = ref(true)
const detailLoading = ref(false)

// In-memory cache for loaded ecosystems: { 'nodejs': { environment: {...}, caches: [...] } }
const ecosystemCache = ref({})

const cleanLog = ref('')
const copiedPath = ref(null)
const pkgSearch = ref('')

// Confirmation Modal State
const confirmModal = ref({
  visible: false,
  title: '',
  description: '',
  confirmText: '确认',
  type: 'warning',
  loading: false,
  details: [],
  action: null
})

// Current ecosystem data
const currentDetail = computed(() => {
  return ecosystemCache.value[activeEnvId.value] || null
})

const currentEnv = computed(() => {
  return currentDetail.value?.environment || null
})

const currentEnvCaches = computed(() => {
  return currentDetail.value?.caches || []
})

// Filtered global packages in current ecosystem
const filteredPackages = computed(() => {
  if (!currentEnv.value?.globalPkgs) return []
  const q = pkgSearch.value.trim().toLowerCase()
  if (!q) return currentEnv.value.globalPkgs
  return currentEnv.value.globalPkgs.filter(p => 
    p.name.toLowerCase().includes(q) || 
    p.version.toLowerCase().includes(q) || 
    p.manager.toLowerCase().includes(q)
  )
})

// Ecosystem badge themes
function getCategoryDot(cat) {
  switch (cat) {
    case 'nodejs': return 'bg-emerald-500'
    case 'python': return 'bg-blue-500'
    case 'golang': return 'bg-cyan-500'
    case 'rust': return 'bg-amber-500'
    default: return 'bg-indigo-500'
  }
}

// 1. Initial fast load of installed runtimes (milliseconds)
async function initDevEnv() {
  initialLoading.value = true
  try {
    const res = await fetchDevEnvRuntimes()
    runtimes.value = res.runtimes || []
    if (runtimes.value.length > 0) {
      activeEnvId.value = runtimes.value[0].id
      await loadEcosystemDetail(activeEnvId.value)
    }
  } catch (err) {
    emit('notify', { message: '探测开发环境失败: ' + err.message, type: 'error' })
  } finally {
    initialLoading.value = false
  }
}

// 2. Load detail for a single requested ecosystem (on-demand)
async function loadEcosystemDetail(envId, forceRefresh = false) {
  if (!envId) return
  if (!forceRefresh && ecosystemCache.value[envId]) {
    return
  }

  detailLoading.value = true
  try {
    const detail = await fetchDevEnvEcosystem(envId)
    ecosystemCache.value[envId] = detail
  } catch (err) {
    emit('notify', { message: `加载 ${envId} 详情失败: ` + err.message, type: 'error' })
  } finally {
    detailLoading.value = false
  }
}

// Watch tab switch to trigger on-demand scan
watch(activeEnvId, (newId) => {
  if (newId) {
    pkgSearch.value = ''
    loadEcosystemDetail(newId)
  }
})

// Manual refresh current ecosystem
async function handleRefreshCurrent() {
  if (!activeEnvId.value) return
  await loadEcosystemDetail(activeEnvId.value, true)
}

// Clean a single cache
function promptCleanSingle(cache) {
  confirmModal.value = {
    visible: true,
    title: `清理 ${cache.name}？`,
    description: `将对目录 ${cache.path} 执行安全清理操作 (${cache.cleanCmd})。`,
    confirmText: '确认清理',
    type: 'warning',
    loading: false,
    details: [
      { label: '项目', value: cache.name },
      { label: '占用空间', value: formatBytes(cache.size) },
      { label: '命令', value: cache.cleanCmd }
    ],
    action: async () => {
      confirmModal.value.loading = true
      try {
        const res = await cleanDevEnvCaches([cache.id])
        emit('notify', { message: `已成功清理 ${cache.name}`, type: 'success' })
        if (res.logs) {
          cleanLog.value = res.logs.join('\n')
        }
        confirmModal.value.visible = false
        loadEcosystemDetail(activeEnvId.value, true)
      } catch (err) {
        emit('notify', { message: '清理失败: ' + err.message, type: 'error' })
      } finally {
        confirmModal.value.loading = false
      }
    }
  }
}

// Clean all caches for current ecosystem
function promptCleanCurrentEnv() {
  if (!currentEnv.value) return
  const envCaches = currentEnvCaches.value
  if (envCaches.length === 0) {
    emit('notify', { message: `${currentEnv.value.name} 暂无可清理缓存`, type: 'info' })
    return
  }

  const ids = envCaches.map(c => c.id)
  const totalSz = envCaches.reduce((acc, c) => acc + c.size, 0)

  confirmModal.value = {
    visible: true,
    title: `清理 ${currentEnv.value.name} 全部缓存？`,
    description: `将清理 ${currentEnv.value.name} 生态下的所有下载包与构建缓存文件。`,
    confirmText: '开始清理',
    type: 'warning',
    loading: false,
    details: [
      { label: '生态', value: currentEnv.value.name },
      { label: '包含缓存', value: `${envCaches.length} 项` },
      { label: '预计释放', value: formatBytes(totalSz) }
    ],
    action: async () => {
      confirmModal.value.loading = true
      try {
        const res = await cleanDevEnvCaches(ids)
        emit('notify', { message: `${currentEnv.value.name} 缓存清理完成`, type: 'success' })
        if (res.logs) {
          cleanLog.value = res.logs.join('\n')
        }
        confirmModal.value.visible = false
        loadEcosystemDetail(activeEnvId.value, true)
      } catch (err) {
        emit('notify', { message: '清理失败: ' + err.message, type: 'error' })
      } finally {
        confirmModal.value.loading = false
      }
    }
  }
}

// Remove version
function promptRemoveVersion(env, verItem) {
  if (verItem.isCurrent) {
    emit('notify', { message: '当前默认正在使用的版本不可卸载', type: 'warning' })
    return
  }

  confirmModal.value = {
    visible: true,
    title: `卸载 ${env.name} 版本 ${verItem.version}？`,
    description: `确定要彻底删除该版本吗？其占用的 ${formatBytes(verItem.size)} 磁盘空间将被释放。`,
    confirmText: '确认卸载',
    type: 'danger',
    loading: false,
    details: [
      { label: '生态', value: env.name },
      { label: '版本', value: verItem.version },
      { label: '占用空间', value: formatBytes(verItem.size) },
      { label: '路径', value: verItem.path }
    ],
    action: async () => {
      confirmModal.value.loading = true
      try {
        await removeDevEnvVersion(env.id, verItem.version)
        emit('notify', { message: `已成功卸载版本 ${verItem.version}`, type: 'success' })
        confirmModal.value.visible = false
        loadEcosystemDetail(activeEnvId.value, true)
      } catch (err) {
        emit('notify', { message: '卸载失败: ' + err.message, type: 'error' })
      } finally {
        confirmModal.value.loading = false
      }
    }
  }
}

async function handleCopy(text, id) {
  try {
    await navigator.clipboard.writeText(text)
    copiedPath.value = id
    setTimeout(() => { copiedPath.value = null }, 2000)
    emit('notify', { message: '已复制到剪贴板', type: 'success' })
  } catch {
    emit('notify', { message: '复制失败', type: 'error' })
  }
}

onMounted(() => {
  initDevEnv()
})
</script>

<template>
  <div class="space-y-4 font-sans">
    
    <!-- Controls Header with Clean Minimalist Tabs -->
    <div class="flex flex-col lg:flex-row items-stretch lg:items-center justify-between gap-3 bg-white dark:bg-neutral-900 p-4 rounded-xl border border-neutral-200 dark:border-neutral-800/80">
      
      <!-- Left: Clean Ecosystem Tabs (No version noise) -->
      <div class="flex items-center gap-3 flex-wrap">
        
        <div class="flex items-center gap-1 bg-neutral-100 dark:bg-neutral-950 p-1 rounded-xl border border-neutral-200/60 dark:border-neutral-800/60">
          <button
            v-for="env in runtimes"
            :key="env.id"
            @click="activeEnvId = env.id"
            class="flex items-center gap-1.5 px-3.5 py-1.5 rounded-lg text-xs font-medium transition-all duration-150 btn-interaction cursor-pointer"
            :class="activeEnvId === env.id 
              ? 'bg-white dark:bg-neutral-800 text-neutral-900 dark:text-white shadow-sm font-semibold' 
              : 'text-neutral-500 hover:text-neutral-900 dark:text-neutral-400 dark:hover:text-white'"
          >
            <span class="w-2 h-2 rounded-full flex-shrink-0" :class="getCategoryDot(env.id)"></span>
            <span>{{ env.name }}</span>
          </button>
        </div>

        <div v-if="currentEnv?.cacheSize > 0" class="hidden sm:flex items-center gap-1.5 px-2.5 py-1 rounded-lg bg-neutral-100 dark:bg-neutral-950 text-xs font-mono text-neutral-600 dark:text-neutral-400 border border-neutral-200/60 dark:border-neutral-800/60">
          <span>缓存: <strong class="text-indigo-600 dark:text-indigo-400">{{ formatBytes(currentEnv.cacheSize) }}</strong></span>
        </div>

      </div>

      <!-- Right: Action Buttons -->
      <div class="flex items-center gap-2 flex-wrap">
        
        <button
          v-if="currentEnv?.cacheSize > 0"
          @click="promptCleanCurrentEnv"
          class="flex items-center gap-1.5 px-3 py-2 rounded-lg text-xs font-medium bg-amber-500/10 hover:bg-amber-500/20 text-amber-600 dark:text-amber-400 border border-amber-500/30 transition-colors btn-interaction whitespace-nowrap cursor-pointer"
        >
          <Trash2 class="w-3.5 h-3.5" />
          <span>清理缓存</span>
        </button>

        <button
          @click="handleRefreshCurrent"
          :disabled="detailLoading"
          class="flex items-center gap-1.5 px-3 py-2 rounded-lg text-xs font-medium bg-neutral-100 hover:bg-neutral-200 dark:bg-neutral-800 dark:hover:bg-neutral-700 text-neutral-700 dark:text-neutral-300 transition-colors btn-interaction disabled:opacity-50 whitespace-nowrap cursor-pointer"
          title="刷新数据"
        >
          <RefreshCw class="w-3.5 h-3.5" :class="{ 'animate-spin': detailLoading }" />
          <span>刷新</span>
        </button>
      </div>

    </div>

    <!-- Skeleton Loading State -->
    <div v-if="detailLoading && !currentDetail" class="space-y-4 animate-pulse">
      <div class="grid grid-cols-1 lg:grid-cols-2 gap-4">
        <div class="card-base p-5 h-44 bg-neutral-100/60 dark:bg-neutral-900/60"></div>
        <div class="card-base p-5 h-44 bg-neutral-100/60 dark:bg-neutral-900/60"></div>
      </div>
      <div class="card-base h-48 bg-neutral-100/60 dark:bg-neutral-900/60"></div>
    </div>

    <!-- Active Ecosystem View Content -->
    <div v-else-if="currentEnv" class="space-y-4">
      
      <!-- Top 2-Column Overview Cards -->
      <div class="grid grid-cols-1 lg:grid-cols-2 gap-4 items-stretch">
        
        <!-- Card 1: Runtime (运行时) -->
        <div class="card-base p-5 space-y-3.5 flex flex-col justify-between">
          <div class="space-y-2">
            <div class="flex items-center justify-between">
              <div class="flex items-center gap-2">
                <Cpu class="w-4 h-4 text-indigo-500" />
                <h3 class="font-bold text-sm text-neutral-900 dark:text-white">运行时</h3>
              </div>
            </div>

            <!-- Version badge and inline path (Clean, compact, no labels) -->
            <div class="flex items-center gap-2 flex-wrap pt-1">
              <span class="px-2 py-0.5 rounded-md text-xs font-mono font-bold bg-emerald-500/10 text-emerald-600 dark:text-emerald-400 border border-emerald-500/20">
                {{ currentEnv.mainVersion || '已安装' }}
              </span>
              <span class="text-xs text-neutral-400 font-mono truncate max-w-sm" :title="currentEnv.binPath">
                {{ currentEnv.binPath || '系统环境' }}
              </span>
            </div>
          </div>

          <!-- Installed Versions List -->
          <div class="pt-2 border-t border-neutral-100 dark:border-neutral-800/80 space-y-2">
            <div class="flex items-center justify-between text-xs font-medium text-neutral-500 dark:text-neutral-400">
              <span class="flex items-center gap-1.5">
                <Layers class="w-3.5 h-3.5 text-neutral-400" />
                <span>已安装</span>
              </span>
            </div>

            <div v-if="currentEnv.versions?.length > 0" class="grid grid-cols-1 sm:grid-cols-2 gap-2 max-h-36 overflow-y-auto custom-scrollbar pr-0.5">
              <div 
                v-for="ver in currentEnv.versions" 
                :key="ver.version"
                class="p-2 rounded-lg bg-neutral-50 dark:bg-neutral-950/60 border border-neutral-200/60 dark:border-neutral-800/80 text-xs font-mono flex items-center justify-between"
              >
                <div class="flex items-center gap-1.5 truncate">
                  <span class="font-bold text-neutral-800 dark:text-neutral-200 truncate">{{ ver.version }}</span>
                  <span 
                    v-if="ver.isCurrent" 
                    class="px-1 py-0.2 rounded text-[9px] bg-emerald-500/10 text-emerald-600 dark:text-emerald-400 font-sans font-medium"
                  >
                    默认
                  </span>
                </div>

                <div class="flex items-center gap-1.5 flex-shrink-0">
                  <span class="text-[10px] text-neutral-400">{{ formatBytes(ver.size) }}</span>
                  <button
                    v-if="!ver.isCurrent"
                    @click="promptRemoveVersion(currentEnv, ver)"
                    class="p-1 hover:bg-rose-50 dark:hover:bg-rose-950/50 rounded text-neutral-400 hover:text-rose-600 dark:hover:text-rose-400 transition-colors"
                    title="卸载"
                  >
                    <Trash2 class="w-3 h-3" />
                  </button>
                </div>
              </div>
            </div>

            <div v-else class="text-xs text-neutral-400 py-1 font-mono">
              单版本
            </div>
          </div>
        </div>

        <!-- Card 2: Overview (总览) -->
        <div class="card-base p-5 space-y-3.5 flex flex-col justify-between">
          <div class="space-y-2">
            <div class="flex items-center justify-between">
              <div class="flex items-center gap-2">
                <HardDrive class="w-4 h-4 text-emerald-500" />
                <h3 class="font-bold text-sm text-neutral-900 dark:text-white">总览</h3>
              </div>
              <span class="text-lg font-bold font-mono text-neutral-900 dark:text-white">
                {{ formatBytes(currentEnv.cacheSize) }}
              </span>
            </div>

            <!-- Toolchain badges -->
            <div class="flex items-center gap-1.5 flex-wrap pt-1">
              <span 
                v-for="(ver, tool) in currentEnv.tools" 
                :key="tool"
                class="inline-flex items-center gap-1 px-2 py-0.5 rounded-md bg-neutral-100 dark:bg-neutral-800/70 text-neutral-700 dark:text-neutral-300 font-mono text-[11px] border border-neutral-200/60 dark:border-neutral-700/50"
              >
                <strong class="font-semibold text-neutral-900 dark:text-white">{{ tool }}</strong>
                <span class="text-neutral-400 text-[10px]">{{ ver }}</span>
              </span>
            </div>
          </div>

          <!-- Summary stats -->
          <div class="grid grid-cols-2 gap-3 pt-2 border-t border-neutral-100 dark:border-neutral-800/80">
            <div class="p-2.5 rounded-xl bg-neutral-50 dark:bg-neutral-950/60 border border-neutral-200/60 dark:border-neutral-800/60">
              <div class="text-[11px] text-neutral-400">缓存目录</div>
              <div class="text-sm font-bold font-mono text-neutral-900 dark:text-white mt-0.5">
                {{ currentEnvCaches.length }} <span class="text-xs font-normal text-neutral-400 font-sans">个</span>
              </div>
            </div>

            <div class="p-2.5 rounded-xl bg-neutral-50 dark:bg-neutral-950/60 border border-neutral-200/60 dark:border-neutral-800/60">
              <div class="text-[11px] text-neutral-400">全局工具</div>
              <div class="text-sm font-bold font-mono text-neutral-900 dark:text-white mt-0.5">
                {{ currentEnv.globalPkgs?.length || 0 }} <span class="text-xs font-normal text-neutral-400 font-sans">个</span>
              </div>
            </div>
          </div>

        </div>

      </div>

      <!-- Bottom Detailed Section 1: Caches (缓存) -->
      <div class="card-base overflow-hidden">
        <div class="px-5 py-3 border-b border-neutral-200 dark:border-neutral-800 flex items-center justify-between bg-neutral-50/50 dark:bg-neutral-950/40">
          <div class="flex items-center gap-2">
            <HardDrive class="w-4 h-4 text-indigo-500" />
            <h4 class="font-bold text-xs text-neutral-900 dark:text-white">缓存</h4>
          </div>
          <span class="text-xs text-neutral-400 font-mono">{{ currentEnvCaches.length }} 项</span>
        </div>

        <div class="overflow-x-auto">
          <table class="w-full text-left text-xs">
            <thead class="bg-neutral-50 dark:bg-neutral-950/80 border-b border-neutral-200 dark:border-neutral-800 text-neutral-500 dark:text-neutral-400 font-medium select-none whitespace-nowrap">
              <tr>
                <th class="py-3 px-4 w-48">名称</th>
                <th class="py-3 px-4">路径</th>
                <th class="py-3 px-4 w-32">占用</th>
                <th class="py-3 px-4 w-48">命令</th>
                <th class="py-3 px-4 text-right w-20">操作</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-neutral-100 dark:divide-neutral-800/60 font-mono">
              <tr 
                v-for="cache in currentEnvCaches" 
                :key="cache.id"
                class="hover:bg-neutral-50/80 dark:hover:bg-neutral-800/30 transition-colors group"
              >
                <!-- Name -->
                <td class="py-3 px-4 font-sans">
                  <div class="font-bold text-neutral-900 dark:text-white">{{ cache.name }}</div>
                  <div class="text-[11px] text-neutral-400 mt-0.5">{{ cache.description }}</div>
                </td>

                <!-- Path -->
                <td class="py-3 px-4 text-neutral-500 dark:text-neutral-400 text-[11px]">
                  <div class="flex items-center gap-1.5">
                    <span class="truncate max-w-sm" :title="cache.path">{{ cache.path }}</span>
                    <button 
                      @click="handleCopy(cache.path, cache.id)"
                      class="opacity-0 group-hover:opacity-100 transition-opacity p-1 hover:bg-neutral-200 dark:hover:bg-neutral-800 rounded text-neutral-400 hover:text-neutral-700 dark:hover:text-neutral-200 flex-shrink-0 cursor-pointer"
                      title="复制"
                    >
                      <Check v-if="copiedPath === cache.id" class="w-3 h-3 text-emerald-500" />
                      <Copy v-else class="w-3 h-3" />
                    </button>
                  </div>
                </td>

                <!-- Size -->
                <td class="py-3 px-4 font-bold text-neutral-900 dark:text-white whitespace-nowrap">
                  {{ formatBytes(cache.size) }}
                </td>

                <!-- Clean Command -->
                <td class="py-3 px-4 text-[11px] text-neutral-500 dark:text-neutral-400">
                  <code class="px-1.5 py-0.5 rounded bg-neutral-100 dark:bg-neutral-800 text-[10px]">
                    {{ cache.cleanCmd }}
                  </code>
                </td>

                <!-- Actions -->
                <td class="py-3 px-4 text-right whitespace-nowrap font-sans">
                  <button
                    @click="promptCleanSingle(cache)"
                    :disabled="cache.size === 0"
                    class="p-1.5 rounded hover:bg-rose-50 dark:hover:bg-rose-950/50 text-neutral-400 hover:text-rose-600 dark:hover:text-rose-400 transition-colors disabled:opacity-30 cursor-pointer"
                    title="清理"
                  >
                    <Trash2 class="w-3.5 h-3.5" />
                  </button>
                </td>
              </tr>

              <tr v-if="currentEnvCaches.length === 0">
                <td colspan="5" class="py-8 text-center text-neutral-400 font-sans">
                  无活跃缓存目录
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>

      <!-- Bottom Detailed Section 2: Global Tools (全局工具) -->
      <div v-if="currentEnv.globalPkgs?.length > 0" class="card-base overflow-hidden">
        <div class="px-5 py-3 border-b border-neutral-200 dark:border-neutral-800 flex items-center justify-between bg-neutral-50/50 dark:bg-neutral-950/40">
          <div class="flex items-center gap-2">
            <Package class="w-4 h-4 text-purple-500" />
            <h4 class="font-bold text-xs text-neutral-900 dark:text-white">全局工具</h4>
          </div>

          <!-- Search filter -->
          <div class="relative max-w-xs">
            <Search class="w-3.5 h-3.5 absolute left-2.5 top-1/2 -translate-y-1/2 text-neutral-400" />
            <input
              v-model="pkgSearch"
              type="text"
              placeholder="搜索..."
              class="w-36 pl-8 pr-7 py-1 text-xs rounded-lg bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 text-neutral-900 dark:text-white placeholder:text-neutral-400 focus:outline-none"
            />
            <button v-if="pkgSearch" @click="pkgSearch = ''" class="absolute right-2 top-1/2 -translate-y-1/2 text-neutral-400 hover:text-neutral-600 dark:hover:text-neutral-200">
              <X class="w-3 h-3" />
            </button>
          </div>
        </div>

        <div class="overflow-x-auto">
          <table class="w-full text-left text-xs">
            <thead class="bg-neutral-50 dark:bg-neutral-950/80 border-b border-neutral-200 dark:border-neutral-800 text-neutral-500 dark:text-neutral-400 font-medium select-none whitespace-nowrap">
              <tr>
                <th class="py-3 px-4">名称</th>
                <th class="py-3 px-4 w-40">版本</th>
                <th class="py-3 px-4 w-48">来源</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-neutral-100 dark:divide-neutral-800/60 font-mono">
              <tr 
                v-for="pkg in filteredPackages" 
                :key="pkg.name"
                class="hover:bg-neutral-50/80 dark:hover:bg-neutral-800/30 transition-colors"
              >
                <td class="py-3 px-4 font-bold text-neutral-900 dark:text-white">
                  <div class="flex items-center gap-2">
                    <Package class="w-3.5 h-3.5 text-neutral-400" />
                    <span>{{ pkg.name }}</span>
                  </div>
                </td>
                <td class="py-3 px-4 text-neutral-700 dark:text-neutral-300">
                  {{ pkg.version }}
                </td>
                <td class="py-3 px-4 text-neutral-400 text-[11px]">
                  <span class="px-1.5 py-0.5 rounded bg-neutral-100 dark:bg-neutral-800 text-neutral-600 dark:text-neutral-300">
                    {{ pkg.manager }}
                  </span>
                </td>
              </tr>

              <tr v-if="filteredPackages.length === 0">
                <td colspan="3" class="py-8 text-center text-neutral-400 font-sans">
                  {{ pkgSearch ? '无匹配项' : '无全局工具' }}
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>

    </div>

    <!-- Execution Terminal Log -->
    <div v-if="cleanLog" class="card-base p-4 bg-neutral-950 text-neutral-300 font-mono text-xs rounded-xl border border-neutral-800">
      <div class="flex items-center justify-between pb-2 mb-2 border-b border-neutral-800 text-neutral-400">
        <span class="flex items-center gap-1.5 font-bold">
          <Terminal class="w-3.5 h-3.5 text-neutral-400" />
          <span>日志</span>
        </span>
        <button @click="cleanLog = ''" class="hover:text-white text-[11px] cursor-pointer">清空</button>
      </div>
      <pre class="whitespace-pre-wrap leading-relaxed max-h-48 overflow-y-auto">{{ cleanLog }}</pre>
    </div>

    <!-- Reusable Confirmation Modal -->
    <ConfirmModal
      :visible="confirmModal.visible"
      :title="confirmModal.title"
      :description="confirmModal.description"
      :confirmText="confirmModal.confirmText"
      :type="confirmModal.type"
      :loading="confirmModal.loading"
      :details="confirmModal.details"
      @confirm="confirmModal.action"
      @cancel="confirmModal.visible = false"
    />

  </div>
</template>
