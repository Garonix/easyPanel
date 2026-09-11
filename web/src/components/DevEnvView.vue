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
  Layers,
  Eye,
  ArrowUpCircle,
  CheckCircle2,
  Plus,
  ChevronLeft,
  ChevronRight,
  ArrowUpDown,
  Square,
  CheckSquare,
  Info,
  Globe,
  Zap
} from 'lucide-vue-next'
import { 
  fetchDevEnvRuntimes, 
  fetchDevEnvEcosystem, 
  fetchDevEnvOverview,
  fetchCachePackages,
  deleteCachedPackage,
  cleanDevEnvCaches, 
  removeDevEnvVersion, 
  useDevEnvVersion,
  actionDevEnvPackage,
  fetchDevEnvRegistries,
  setDevEnvRegistry,
  testDevEnvRegistry,
  fetchDevEnvVersionMeta,
  installDevEnvVersion,
  bootstrapDevEnvToolchain,
  formatBytes 
} from '../api/client'
import ConfirmModal from './ConfirmModal.vue'

const emit = defineEmits(['notify'])

// Navigation & Tab State
const runtimes = ref([])
const activeEnvId = ref('overview')
const initialLoading = ref(true)
const detailLoading = ref(false)

// In-memory cache for loaded ecosystems: { 'nodejs': { environment: {...}, caches: [...] } }
const ecosystemCache = ref({})

// Overview state
const overviewData = ref(null)
const overviewLoading = ref(false)

const cleanLog = ref('')
const copiedPath = ref(null)
const pkgSearch = ref('')


// Single package action loading state { 'pkgName_action': true }
const pkgActionLoading = ref({})

// Detailed Cache Inspection Modal / Drawer State
const inspectModal = ref({
  visible: false,
  loading: false,
  cacheId: '',
  cacheName: '',
  search: '',
  sort: 'size_desc', // 'size_desc' | 'size_asc' | 'name_asc'
  currentPage: 1,
  pageSize: 50,
  totalCount: 0,
  totalSize: 0,
  packages: []
})

// Selected packages for batch deletion in inspect modal
const selectedInspectPkgs = ref([])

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

// Version Management & Toolchain Bootstrapping State
const versionMeta = ref(null)
const versionMetaLoading = ref(false)
const installModal = ref({
  visible: false,
  category: '',
  customInput: '',
  loading: false,
  installingVersion: ''
})
const bootstrapping = ref(false)
const upgradingGo = ref(false)

// Current ecosystem data
const currentDetail = computed(() => {
  if (activeEnvId.value === 'overview') return null
  return ecosystemCache.value[activeEnvId.value] || null
})

const currentEnv = computed(() => {
  return currentDetail.value?.environment || null
})

const currentEnvCaches = computed(() => {
  return currentDetail.value?.caches || []
})

// Mirror Registry State
const registries = ref({})
const registryLoading = ref(false)
const registrySwitching = ref(false)
const customRegistryInput = ref('')
const isEditingCustomRegistry = ref(false)
const latencyMap = ref({}) // { [url]: { ms: number, testing: boolean, ok: boolean } }

const currentRegistryInfo = computed(() => {
  if (!activeEnvId.value || activeEnvId.value === 'overview') return null
  return registries.value[activeEnvId.value] || null
})

const orderedRegistries = computed(() => {
  if (!registries.value) return []
  const order = ['system', 'nodejs', 'python', 'golang', 'rust']
  const res = []
  for (const cat of order) {
    if (registries.value[cat]) {
      res.push({ cat, ...registries.value[cat] })
    }
  }
  for (const cat in registries.value) {
    if (!order.includes(cat)) {
      res.push({ cat, ...registries.value[cat] })
    }
  }
  return res
})

// Ecosystem disk usage distribution bars for overview
const distributionBars = computed(() => {
  if (!overviewData.value?.environments || overviewData.value.totalCacheSize <= 0) {
    return []
  }
  const total = overviewData.value.totalCacheSize
  return overviewData.value.environments
    .filter(env => env.cacheSize > 0)
    .map(env => {
      const pct = ((env.cacheSize / total) * 100).toFixed(1)
      return {
        id: env.id,
        name: env.name,
        size: env.cacheSize,
        percent: parseFloat(pct),
        color: getCategoryBarColor(env.id)
      }
    })
})

// Top disk consumers across all caches
const topConsumers = computed(() => {
  if (!overviewData.value?.caches) return []
  return [...overviewData.value.caches]
    .filter(c => c.size > 0)
    .sort((a, b) => b.size - a.size)
    .slice(0, 3)
})

// Elastic single-row adaptive grid layouts (never wrap, always 1 row)
const overviewGridStyle = computed(() => {
  const count = overviewData.value?.environments?.length || 1
  return {
    gridTemplateColumns: `repeat(${count}, minmax(170px, 1fr))`
  }
})

const registriesGridStyle = computed(() => {
  const count = Object.keys(registries.value || {}).length || 1
  return {
    gridTemplateColumns: `repeat(${count}, minmax(170px, 1fr))`
  }
})

const presetsGridStyle = computed(() => {
  const count = currentRegistryInfo.value?.presets?.length || 4
  return {
    gridTemplateColumns: `repeat(${count}, minmax(150px, 1fr))`
  }
})

// Fastest registry preset based on tested latency
const fastestPreset = computed(() => {
  if (!currentRegistryInfo.value?.presets) return null
  let minMs = Infinity
  let fastest = null
  for (const preset of currentRegistryInfo.value.presets) {
    const item = latencyMap.value[preset.url]
    if (item && item.ok && item.ms > 0 && item.ms < minMs) {
      minMs = item.ms
      fastest = preset
    }
  }
  return fastest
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

// Filtered & Sorted packages in inspector modal
const filteredInspectPackages = computed(() => {
  let list = [...inspectModal.value.packages]
  const q = inspectModal.value.search.trim().toLowerCase()
  if (q) {
    list = list.filter(p =>
      p.name.toLowerCase().includes(q) ||
      (p.version && p.version.toLowerCase().includes(q)) ||
      (p.path && p.path.toLowerCase().includes(q))
    )
  }

  // Sort
  if (inspectModal.value.sort === 'size_desc') {
    list.sort((a, b) => b.size - a.size)
  } else if (inspectModal.value.sort === 'size_asc') {
    list.sort((a, b) => a.size - b.size)
  } else if (inspectModal.value.sort === 'name_asc') {
    list.sort((a, b) => a.name.localeCompare(b.name))
  }

  return list
})

// Pagination for inspector
const totalInspectPages = computed(() => {
  return Math.ceil(filteredInspectPackages.value.length / inspectModal.value.pageSize) || 1
})

const paginatedInspectPackages = computed(() => {
  const start = (inspectModal.value.currentPage - 1) * inspectModal.value.pageSize
  return filteredInspectPackages.value.slice(start, start + inspectModal.value.pageSize)
})

// Inspector Selection state
const hasAnyRemovablePackages = computed(() => {
  return inspectModal.value.packages && inspectModal.value.packages.some(p => p.removable)
})

const hasRemovableOnCurrentPage = computed(() => {
  return paginatedInspectPackages.value.some(p => p.removable)
})

const isAllCurrentPageSelected = computed(() => {
  const current = paginatedInspectPackages.value.filter(p => p.removable)
  if (current.length === 0) return false
  return current.every(p => selectedInspectPkgs.value.some(s => s.path === p.path))
})

const totalSelectedInspectSize = computed(() => {
  return selectedInspectPkgs.value.reduce((acc, p) => acc + p.size, 0)
})

// Ecosystem badge themes
function getCategoryDot(cat) {
  switch (cat) {
    case 'overview': return 'bg-indigo-500'
    case 'nodejs': return 'bg-emerald-500'
    case 'python': return 'bg-blue-500'
    case 'golang': return 'bg-cyan-500'
    case 'rust': return 'bg-amber-500'
    case 'system': return 'bg-violet-500'
    default: return 'bg-purple-500'
  }
}

function getCategoryBarColor(cat) {
  switch (cat) {
    case 'nodejs': return 'bg-emerald-500'
    case 'python': return 'bg-blue-500'
    case 'golang': return 'bg-cyan-500'
    case 'rust': return 'bg-amber-500'
    case 'system': return 'bg-violet-500'
    default: return 'bg-indigo-500'
  }
}

// 1. Initial fast load of installed runtimes (milliseconds)
async function initDevEnv() {
  initialLoading.value = true
  try {
    const res = await fetchDevEnvRuntimes()
    const detected = res.runtimes || []
    runtimes.value = [
      { id: 'overview', name: '总览' },
      ...detected
    ]
    await loadOverview()
  } catch (err) {
    emit('notify', { message: '探测开发环境失败: ' + err.message, type: 'error' })
  } finally {
    initialLoading.value = false
  }
}

// Load global overview
async function loadOverview(forceRefresh = false) {
  if (!forceRefresh && overviewData.value) {
    return
  }
  overviewLoading.value = true
  try {
    const data = await fetchDevEnvOverview(forceRefresh)
    overviewData.value = data

    // SWR Cache: Pre-populate ecosystem cache from overview data
    if (data && data.environments && Array.isArray(data.environments)) {
      data.environments.forEach(env => {
        const envCaches = (data.caches || []).filter(c => c.category === env.id)
        ecosystemCache.value[env.id] = {
          environment: env,
          caches: envCaches
        }
      })
    }
  } catch (err) {
    emit('notify', { message: '获取全局开发环境概览失败: ' + err.message, type: 'error' })
  } finally {
    overviewLoading.value = false
  }
}

// 2. Load detail for a single requested ecosystem (on-demand)
async function loadEcosystemDetail(envId, forceRefresh = false) {
  if (!envId || envId === 'overview') return
  if (!forceRefresh && ecosystemCache.value[envId]) {
    return
  }

  if (!ecosystemCache.value[envId]) {
    detailLoading.value = true
  }
  try {
    const detail = await fetchDevEnvEcosystem(envId, forceRefresh)
    ecosystemCache.value[envId] = detail
  } catch (err) {
    emit('notify', { message: `加载 ${envId} 详情失败: ` + err.message, type: 'error' })
  } finally {
    detailLoading.value = false
  }
}

// Watch tab switch
watch(activeEnvId, (newId) => {
  if (newId === 'overview') {
    loadOverview()
  } else if (newId) {
    pkgSearch.value = ''
    loadEcosystemDetail(newId)
    loadVersionMeta(newId)
    const currReg = registries.value[newId]?.currentRegistry
    if (currReg && !latencyMap.value[currReg]) {
      testUrlLatency(currReg)
    }
  }
})

// Manual refresh
async function handleRefreshCurrent() {
  loadRegistries()
  if (activeEnvId.value === 'overview') {
    await loadOverview(true)
  } else if (activeEnvId.value) {
    await loadEcosystemDetail(activeEnvId.value, true)
    await loadVersionMeta(activeEnvId.value, true)
  }
}

// Version management actions
async function loadVersionMeta(category, forceRefresh = false) {
  if (!category || category === 'overview' || category === 'system') {
    versionMeta.value = null
    return
  }
  versionMetaLoading.value = true
  try {
    const meta = await fetchDevEnvVersionMeta(category)
    versionMeta.value = meta
  } catch (err) {
    console.warn('获取版本元数据失败', err)
  } finally {
    versionMetaLoading.value = false
  }
}

function openInstallModal(category) {
  installModal.value = {
    visible: true,
    category: category,
    customInput: '',
    loading: false,
    installingVersion: ''
  }
  loadVersionMeta(category)
}

async function handleInstallVersion(category, targetVersion) {
  if (!targetVersion) return
  installModal.value.loading = true
  installModal.value.installingVersion = targetVersion
  try {
    const res = await installDevEnvVersion(category, targetVersion)
    emit('notify', { message: res.message || `已成功安装 ${targetVersion}`, type: 'success' })
    if (res.logs) cleanLog.value = res.logs
    installModal.value.visible = false
    delete ecosystemCache.value[category]
    await loadEcosystemDetail(category, true)
    await loadVersionMeta(category, true)
  } catch (err) {
    emit('notify', { message: `安装失败: ${err.message}`, type: 'error' })
  } finally {
    installModal.value.loading = false
    installModal.value.installingVersion = ''
  }
}

async function handleBootstrapToolchain(category) {
  bootstrapping.value = true
  try {
    const res = await bootstrapDevEnvToolchain(category)
    emit('notify', { message: res.message || '自举安装完成', type: 'success' })
    if (res.logs) cleanLog.value = res.logs
    delete ecosystemCache.value[category]
    await loadEcosystemDetail(category, true)
    await loadVersionMeta(category, true)
  } catch (err) {
    emit('notify', { message: `自举安装失败: ${err.message}`, type: 'error' })
  } finally {
    bootstrapping.value = false
  }
}

const goLatestIsNewer = computed(() => {
  if (activeEnvId.value !== 'golang' || !versionMeta.value) return false
  const avail = versionMeta.value.availableVersions?.[0]?.version
  const curr = currentEnv.value?.mainVersion
  if (!avail || !curr) return false
  return avail !== curr
})

async function handleUpgradeGo() {
  const latestVer = versionMeta.value?.availableVersions?.[0]?.version
  if (!latestVer) {
    emit('notify', { message: '正在探测最新 Go 版本...', type: 'info' })
    await loadVersionMeta('golang', true)
    return
  }
  confirmModal.value = {
    visible: true,
    title: `确认升级 Go 至 ${latestVer}？`,
    description: `系统将从国内官方镜像下载 ${latestVer} 并覆盖升级 /usr/local/go（原版本将自动备份为 /usr/local/go.easypanel.bak）。`,
    type: 'primary',
    confirmText: '立即升级',
    loading: false,
    action: async () => {
      confirmModal.value.loading = true
      upgradingGo.value = true
      try {
        const res = await installDevEnvVersion('golang', latestVer)
        emit('notify', { message: res.message || 'Go 升级完成', type: 'success' })
        if (res.logs) cleanLog.value = res.logs
        confirmModal.value.visible = false
        delete ecosystemCache.value['golang']
        await loadEcosystemDetail('golang', true)
        await loadVersionMeta('golang', true)
      } catch (err) {
        emit('notify', { message: `升级失败: ${err.message}`, type: 'error' })
      } finally {
        confirmModal.value.loading = false
        upgradingGo.value = false
      }
    }
  }
}

// Clean entire ecosystem from overview card
function promptCleanEnvFromOverview(env) {
  const ids = overviewData.value?.caches?.filter(c => c.category === env.id && c.reclaimable).map(c => c.id) || []
  if (ids.length === 0) {
    emit('notify', { message: `${env.name} 暂无可清理缓存`, type: 'info' })
    return
  }

  confirmModal.value = {
    visible: true,
    title: `清理 ${env.name} 缓存？`,
    description: `将清理 ${env.name} 生态下的所有下载包与构建缓存文件。`,
    confirmText: '开始清理',
    type: 'warning',
    loading: false,
    details: [
      { label: '生态', value: env.name },
      { label: '包含缓存', value: `${ids.length} 项` },
      { label: '预计释放', value: formatBytes(env.cacheSize) }
    ],
    action: async () => {
      confirmModal.value.loading = true
      try {
        const res = await cleanDevEnvCaches(ids)
        emit('notify', { message: `${env.name} 缓存清理完成`, type: 'success' })
        if (res.logs) cleanLog.value = res.logs.join('\n')
        confirmModal.value.visible = false
        delete ecosystemCache.value[env.id]
        loadOverview(true)
      } catch (err) {
        emit('notify', { message: '清理失败: ' + err.message, type: 'error' })
      } finally {
        confirmModal.value.loading = false
      }
    }
  }
}

// Clean ALL reclaimable caches across all ecosystems
function promptCleanAllOverview() {
  if (!overviewData.value || overviewData.value.totalReclaimable <= 0) {
    emit('notify', { message: '当前没有可安全释放的缓存', type: 'info' })
    return
  }

  const allReclaimable = overviewData.value.caches.filter(c => c.reclaimable)
  const ids = allReclaimable.map(c => c.id)

  confirmModal.value = {
    visible: true,
    title: '一键释放全系统开发环境缓存？',
    description: '将安全清理所有已探测语言与工具链的下载包、编译碎片及离线缓存。',
    confirmText: '一键清理',
    type: 'warning',
    loading: false,
    details: [
      { label: '涵盖生态', value: `${overviewData.value.environments.length} 个环境` },
      { label: '清理目录', value: `${ids.length} 处缓存` },
      { label: '预计释放空间', value: formatBytes(overviewData.value.totalReclaimable) }
    ],
    action: async () => {
      confirmModal.value.loading = true
      try {
        const res = await cleanDevEnvCaches(ids)
        emit('notify', { message: '全系统开发环境缓存清理完成', type: 'success' })
        if (res.logs) cleanLog.value = res.logs.join('\n')
        confirmModal.value.visible = false
        ecosystemCache.value = {}
        loadOverview(true)
      } catch (err) {
        emit('notify', { message: '全系统清理失败: ' + err.message, type: 'error' })
      } finally {
        confirmModal.value.loading = false
      }
    }
  }
}

// Clean a single cache in ecosystem view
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
        if (res.logs) cleanLog.value = res.logs.join('\n')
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
  const envCaches = currentEnvCaches.value.filter(c => c.reclaimable || c.size > 0)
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
        if (res.logs) cleanLog.value = res.logs.join('\n')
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

// Switch active default version
function promptUseVersion(env, verItem) {
  if (verItem.isCurrent) return

  const desc = env.id === 'python' 
    ? `将通过 uv python pin --global 设置为 uv run 及全局默认解释器版本。`
    : `系统环境中的 ${env.name} 默认命令将切换指向该版本。`

  confirmModal.value = {
    visible: true,
    title: `切换默认版本至 ${verItem.version}？`,
    description: desc,
    confirmText: '确认切换',
    type: 'info',
    loading: false,
    details: [
      { label: '生态', value: env.name },
      { label: '目标版本', value: verItem.version },
      { label: '路径', value: verItem.path }
    ],
    action: async () => {
      confirmModal.value.loading = true
      try {
        await useDevEnvVersion(env.id, verItem.version)
        emit('notify', { message: `已成功将默认版本切换为 ${verItem.version}`, type: 'success' })
        confirmModal.value.visible = false
        delete ecosystemCache.value[activeEnvId.value]
        await loadEcosystemDetail(activeEnvId.value, true)
        await loadVersionMeta(activeEnvId.value, true)
      } catch (err) {
        emit('notify', { message: '切换版本失败: ' + err.message, type: 'error' })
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

// In-place Global Package Actions (Update, Uninstall, Install)
async function handlePackageUpdate(pkg) {
  const mgrKey = currentEnv.value.id === 'nodejs' ? 'npm' : (pkg.manager.includes('uv') ? 'uv' : 'pip')
  const loadKey = `${pkg.name}_update`
  pkgActionLoading.value[loadKey] = true

  try {
    const res = await actionDevEnvPackage(mgrKey, 'update', pkg.name)
    emit('notify', { message: `已成功升级 ${pkg.name}`, type: 'success' })
    if (res.output) cleanLog.value = res.output
    await loadEcosystemDetail(activeEnvId.value, true)
  } catch (err) {
    emit('notify', { message: `升级 ${pkg.name} 失败: ` + err.message, type: 'error' })
  } finally {
    pkgActionLoading.value[loadKey] = false
  }
}

function promptPackageUninstall(pkg) {
  const mgrKey = currentEnv.value.id === 'nodejs' ? 'npm' : (pkg.manager.includes('uv') ? 'uv' : 'pip')

  confirmModal.value = {
    visible: true,
    title: `卸载全局工具 ${pkg.name}？`,
    description: `确定要卸载该全局工具吗？卸载后对应的全局命令将不再可用。`,
    confirmText: '确认卸载',
    type: 'danger',
    loading: false,
    details: [
      { label: '包名', value: pkg.name },
      { label: '当前版本', value: pkg.version },
      { label: '包管理器', value: pkg.manager }
    ],
    action: async () => {
      confirmModal.value.loading = true
      try {
        const res = await actionDevEnvPackage(mgrKey, 'uninstall', pkg.name)
        emit('notify', { message: `已成功卸载 ${pkg.name}`, type: 'success' })
        if (res.output) cleanLog.value = res.output
        confirmModal.value.visible = false
        await loadEcosystemDetail(activeEnvId.value, true)
      } catch (err) {
        emit('notify', { message: '卸载失败: ' + err.message, type: 'error' })
      } finally {
        confirmModal.value.loading = false
      }
    }
  }
}


// Open Cache Packages Inspector
async function openCacheInspector(cache) {
  if (cache.canInspect === false) {
    emit('notify', { message: '该项为构建散列缓存，不支持按单包透视', type: 'info' })
    return
  }

  inspectModal.value = {
    visible: true,
    loading: true,
    cacheId: cache.id,
    cacheName: cache.name,
    search: '',
    sort: 'size_desc',
    currentPage: 1,
    pageSize: 50,
    totalCount: 0,
    totalSize: cache.size,
    packages: []
  }
  selectedInspectPkgs.value = []

  try {
    const res = await fetchCachePackages(cache.id)
    inspectModal.value.packages = res.packages || []
    inspectModal.value.totalCount = res.totalCount || res.packages?.length || 0
    inspectModal.value.totalSize = res.totalSize || cache.size
  } catch (err) {
    emit('notify', { message: '获取包体明细失败: ' + err.message, type: 'error' })
  } finally {
    inspectModal.value.loading = false
  }
}

// Inspector Selection
function toggleSelectAllCurrentPage() {
  const current = paginatedInspectPackages.value.filter(p => p.removable)
  if (current.length === 0) return
  if (isAllCurrentPageSelected.value) {
    selectedInspectPkgs.value = selectedInspectPkgs.value.filter(
      p => !current.some(c => c.path === p.path)
    )
  } else {
    const toAdd = current.filter(c => !selectedInspectPkgs.value.some(s => s.path === c.path))
    selectedInspectPkgs.value.push(...toAdd)
  }
}

function toggleSelectPkg(pkg) {
  if (!pkg.removable) return
  const idx = selectedInspectPkgs.value.findIndex(p => p.path === pkg.path)
  if (idx >= 0) {
    selectedInspectPkgs.value.splice(idx, 1)
  } else {
    selectedInspectPkgs.value.push(pkg)
  }
}

// Prompt delete single cached package
function promptDeletePackage(pkg) {
  const targetPaths = pkg.paths && pkg.paths.length > 0 ? pkg.paths.join(',') : pkg.path
  const desc = pkg.copies > 1 
    ? `确定要删除该缓存包的所有 ${pkg.copies} 处副本吗？将释放 ${formatBytes(pkg.size)} 空间。`
    : `确定要删除该缓存包吗？将释放 ${formatBytes(pkg.size)} 空间。`

  confirmModal.value = {
    visible: true,
    title: `删除缓存包 ${pkg.name}？`,
    description: desc,
    confirmText: '确认删除',
    type: 'danger',
    loading: false,
    details: [
      { label: '包名', value: pkg.name },
      { label: '版本', value: pkg.version || '-' },
      { label: '大小', value: formatBytes(pkg.size) },
      { label: '路径', value: pkg.path }
    ],
    action: async () => {
      confirmModal.value.loading = true
      try {
        await deleteCachedPackage(inspectModal.value.cacheId, targetPaths)
        emit('notify', { message: `已成功删除 ${pkg.name}`, type: 'success' })
        confirmModal.value.visible = false
        // Refresh inspector list
        inspectModal.value.packages = inspectModal.value.packages.filter(p => p.name !== pkg.name)
        inspectModal.value.totalCount = inspectModal.value.packages.length
        inspectModal.value.totalSize -= pkg.size
        selectedInspectPkgs.value = selectedInspectPkgs.value.filter(p => p.name !== pkg.name)
        // Refresh main ecosystem cache data in background
        loadEcosystemDetail(activeEnvId.value, true)
      } catch (err) {
        emit('notify', { message: '删除失败: ' + err.message, type: 'error' })
      } finally {
        confirmModal.value.loading = false
      }
    }
  }
}

// Prompt batch delete selected cached packages
function promptBatchDeletePackages() {
  if (selectedInspectPkgs.value.length === 0) return

  const count = selectedInspectPkgs.value.length
  const totalSz = totalSelectedInspectSize.value
  const allPaths = selectedInspectPkgs.value.flatMap(p => (p.paths && p.paths.length > 0 ? p.paths : [p.path])).join(',')

  confirmModal.value = {
    visible: true,
    title: `批量删除选中的 ${count} 个缓存包？`,
    description: `确定要彻底删除已选中的所有包体缓存吗？此操作不可逆。`,
    confirmText: '确认批量删除',
    type: 'danger',
    loading: false,
    details: [
      { label: '包体数量', value: `${count} 个` },
      { label: '释放空间', value: formatBytes(totalSz) }
    ],
    action: async () => {
      confirmModal.value.loading = true
      try {
        await deleteCachedPackage(inspectModal.value.cacheId, allPaths)
        emit('notify', { message: `已成功批量删除 ${count} 个缓存包`, type: 'success' })
        confirmModal.value.visible = false
        const deletedPaths = new Set(selectedInspectPkgs.value.map(p => p.path))
        inspectModal.value.packages = inspectModal.value.packages.filter(p => !deletedPaths.has(p.path))
        inspectModal.value.totalCount = inspectModal.value.packages.length
        inspectModal.value.totalSize -= totalSz
        selectedInspectPkgs.value = []
        loadEcosystemDetail(activeEnvId.value, true)
      } catch (err) {
        emit('notify', { message: '批量删除失败: ' + err.message, type: 'error' })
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

// Registry Actions
async function loadRegistries() {
  registryLoading.value = true
  try {
    const res = await fetchDevEnvRegistries()
    registries.value = res || {}
  } catch (err) {
    console.error('Failed to load registries', err)
  } finally {
    registryLoading.value = false
  }
}

async function handleSwitchRegistry(category, targetUrl) {
  if (!targetUrl || registrySwitching.value) return
  registrySwitching.value = true
  try {
    await setDevEnvRegistry(category, targetUrl)
    emit('notify', { message: `镜像源已成功切换至: ${targetUrl}`, type: 'success' })
    await loadRegistries()
    isEditingCustomRegistry.value = false
    customRegistryInput.value = ''
    testUrlLatency(targetUrl)
  } catch (err) {
    emit('notify', { message: `切换镜像源失败: ${err.message}`, type: 'error' })
  } finally {
    registrySwitching.value = false
  }
}

async function testUrlLatency(url) {
  if (!url || url === 'crates.io' || latencyMap.value[url]?.testing) return
  latencyMap.value[url] = { ms: 0, testing: true, ok: null }
  try {
    const res = await testDevEnvRegistry(url)
    if (res.reachable && res.latencyMs >= 0) {
      latencyMap.value[url] = { ms: res.latencyMs, testing: false, ok: true }
    } else {
      latencyMap.value[url] = { ms: -1, testing: false, ok: false }
    }
  } catch {
    latencyMap.value[url] = { ms: -1, testing: false, ok: false }
  }
}

async function testAllPresetsLatency(category) {
  const info = registries.value[category]
  if (!info || !info.presets) return
  for (const preset of info.presets) {
    testUrlLatency(preset.url)
  }
}

function isCurrentPreset(current, presetUrl) {
  if (!current || !presetUrl) return false
  const c = current.toLowerCase().replace(/\/+$/, '')
  const p = presetUrl.toLowerCase().replace(/\/+$/, '')
  return c === p
}

onMounted(() => {
  initDevEnv()
  loadRegistries()
})
</script>

<template>
  <div class="space-y-4 font-sans">
    
    <!-- Controls Header (Borderless & Direct) -->
    <div class="flex flex-col lg:flex-row items-stretch lg:items-center justify-between gap-3">
      
      <!-- Left: Clean Ecosystem Tabs (Pure Routing) -->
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

        <!-- Metric Capsule -->
        <div 
          v-if="activeEnvId === 'overview' && overviewData?.totalReclaimable > 0"
          class="hidden sm:flex items-center gap-1.5 px-2.5 py-1 rounded-lg bg-emerald-500/10 dark:bg-emerald-950/40 text-xs font-mono text-emerald-600 dark:text-emerald-400 border border-emerald-500/20"
        >
          <span>可释放: <strong>{{ formatBytes(overviewData.totalReclaimable) }}</strong></span>
        </div>

        <div 
          v-else-if="activeEnvId !== 'overview' && currentEnv?.cacheSize > 0" 
          class="hidden sm:flex items-center gap-1.5 px-2.5 py-1 rounded-lg bg-neutral-100 dark:bg-neutral-950 text-xs font-mono text-neutral-600 dark:text-neutral-400 border border-neutral-200/60 dark:border-neutral-800/60"
        >
          <span>缓存: <strong class="text-indigo-600 dark:text-indigo-400">{{ formatBytes(currentEnv.cacheSize) }}</strong></span>
        </div>

      </div>

      <!-- Right: Action Buttons -->
      <div class="flex items-center gap-2 flex-wrap">
        
        <!-- Overview Cleanup Button -->
        <button
          v-if="activeEnvId === 'overview' && overviewData?.totalReclaimable > 0"
          @click="promptCleanAllOverview"
          class="flex items-center gap-1.5 px-3 py-2 rounded-lg text-xs font-medium bg-emerald-600 hover:bg-emerald-700 text-white transition-colors btn-interaction whitespace-nowrap cursor-pointer shadow-sm"
        >
          <Sparkles class="w-3.5 h-3.5" />
          <span>全系统安全瘦身</span>
        </button>


        <!-- Refresh Button -->
        <button
          @click="handleRefreshCurrent"
          :disabled="detailLoading || overviewLoading"
          class="flex items-center gap-1.5 px-3 py-2 rounded-lg text-xs font-medium bg-neutral-100 hover:bg-neutral-200 dark:bg-neutral-800 dark:hover:bg-neutral-700 text-neutral-700 dark:text-neutral-300 transition-colors btn-interaction disabled:opacity-50 whitespace-nowrap cursor-pointer"
          title="刷新数据"
        >
          <RefreshCw class="w-3.5 h-3.5" :class="{ 'animate-spin': detailLoading || overviewLoading }" />
          <span>刷新</span>
        </button>
      </div>

    </div>

    <!-- Skeleton Loading State -->
    <div v-if="(activeEnvId === 'overview' && overviewLoading && !overviewData) || (activeEnvId !== 'overview' && detailLoading && !currentDetail)" class="space-y-4 animate-pulse">
      <div class="grid grid-cols-1 md:grid-cols-3 gap-4">
        <div class="card-base p-5 h-28 bg-neutral-100/60 dark:bg-neutral-900/60"></div>
        <div class="card-base p-5 h-28 bg-neutral-100/60 dark:bg-neutral-900/60"></div>
        <div class="card-base p-5 h-28 bg-neutral-100/60 dark:bg-neutral-900/60"></div>
      </div>
      <div class="card-base h-48 bg-neutral-100/60 dark:bg-neutral-900/60"></div>
    </div>

    <!-- 1. OVERVIEW VIEW (总览看板) -->
    <div v-else-if="activeEnvId === 'overview'" class="space-y-4">
      
      <!-- Metrics Row -->
      <div class="grid grid-cols-1 sm:grid-cols-3 gap-4">
        <!-- Metric 1: Total Cache -->
        <div class="card-base p-5 flex items-center gap-4">
          <div class="w-12 h-12 rounded-2xl bg-indigo-500/10 text-indigo-600 dark:text-indigo-400 flex items-center justify-center flex-shrink-0">
            <HardDrive class="w-6 h-6" />
          </div>
          <div>
            <div class="text-xs text-neutral-400 font-medium">总环境缓存</div>
            <div class="text-xl font-bold font-mono text-neutral-900 dark:text-white mt-0.5">
              {{ formatBytes(overviewData?.totalCacheSize || 0) }}
            </div>
          </div>
        </div>

        <!-- Metric 2: Reclaimable -->
        <div class="card-base p-5 flex items-center gap-4">
          <div class="w-12 h-12 rounded-2xl bg-emerald-500/10 text-emerald-600 dark:text-emerald-400 flex items-center justify-center flex-shrink-0">
            <Sparkles class="w-6 h-6" />
          </div>
          <div>
            <div class="text-xs text-neutral-400 font-medium">可安全释放</div>
            <div class="text-xl font-bold font-mono text-emerald-600 dark:text-emerald-400 mt-0.5">
              {{ formatBytes(overviewData?.totalReclaimable || 0) }}
            </div>
          </div>
        </div>

        <!-- Metric 3: Active Runtimes -->
        <div class="card-base p-5 flex items-center gap-4">
          <div class="w-12 h-12 rounded-2xl bg-purple-500/10 text-purple-600 dark:text-purple-400 flex items-center justify-center flex-shrink-0">
            <Cpu class="w-6 h-6" />
          </div>
          <div>
            <div class="text-xs text-neutral-400 font-medium">受管环境</div>
            <div class="text-xl font-bold font-mono text-neutral-900 dark:text-white mt-0.5">
              {{ overviewData?.detectedCount || 0 }} <span class="text-xs font-normal text-neutral-400 font-sans">个语言/工具链</span>
            </div>
          </div>
        </div>
      </div>

      <!-- Storage Visual Distribution Bar -->
      <div v-if="overviewData?.totalCacheSize > 0" class="card-base p-4 space-y-2.5">
        <div class="flex items-center justify-between text-xs">
          <span class="font-medium text-neutral-500 dark:text-neutral-400">各生态空间占用比例</span>
          <span class="font-mono text-[11px] text-neutral-400">{{ overviewData.environments.length }} 个受管环境</span>
        </div>
        
        <!-- Multi-segment bar -->
        <div class="w-full h-3 rounded-full bg-neutral-100 dark:bg-neutral-800 overflow-hidden flex">
          <div 
            v-for="item in distributionBars" 
            :key="item.id"
            :style="{ width: item.percent + '%' }"
            :class="item.color"
            class="h-full transition-all duration-300 hover:opacity-80 cursor-pointer"
            :title="`${item.name}: ${formatBytes(item.size)} (${item.percent}%)`"
            @click="activeEnvId = item.id"
          ></div>
        </div>

        <!-- Distribution Legend -->
        <div class="flex items-center gap-4 flex-wrap pt-1 text-xs">
          <div 
            v-for="item in distributionBars" 
            :key="item.id" 
            @click="activeEnvId = item.id"
            class="flex items-center gap-1.5 cursor-pointer hover:opacity-80 transition-opacity"
          >
            <span class="w-2.5 h-2.5 rounded-full flex-shrink-0" :class="item.color"></span>
            <span class="font-medium text-neutral-700 dark:text-neutral-300">{{ item.name }}</span>
            <span class="font-mono text-neutral-400 text-[11px]">{{ formatBytes(item.size) }} ({{ item.percent }}%)</span>
          </div>
        </div>
      </div>

      <!-- Top Disk Consumers Preview (主要空间占用前置洞察) -->
      <div v-if="topConsumers.length > 0" class="card-base p-4 space-y-2.5 font-sans">
        <div class="flex items-center justify-between text-xs">
          <div class="flex items-center gap-1.5 font-medium text-neutral-700 dark:text-neutral-300">
            <HardDrive class="w-3.5 h-3.5 text-indigo-500" />
            <span>主要空间占用</span>
          </div>
          <span class="text-[11px] text-neutral-400 font-mono">前 {{ topConsumers.length }} 大缓存目录</span>
        </div>

        <div class="grid grid-cols-1 sm:grid-cols-3 gap-2.5">
          <div 
            v-for="item in topConsumers" 
            :key="item.id"
            class="p-3 rounded-xl bg-neutral-50/80 dark:bg-neutral-950/50 border border-neutral-200/70 dark:border-neutral-800/70 flex items-center justify-between gap-2"
          >
            <div class="min-w-0">
              <div class="flex items-center gap-1.5">
                <span class="w-2 h-2 rounded-full flex-shrink-0" :class="getCategoryDot(item.category)"></span>
                <span class="font-bold text-xs text-neutral-900 dark:text-white truncate">{{ item.name }}</span>
              </div>
              <div class="text-[11px] text-neutral-400 font-mono truncate mt-0.5" :title="item.path">{{ item.path }}</div>
            </div>
            <div class="flex flex-col items-end flex-shrink-0">
              <span class="font-bold text-xs font-mono text-neutral-900 dark:text-white">{{ formatBytes(item.size) }}</span>
              <button 
                @click="activeEnvId = item.category" 
                class="text-[10px] text-indigo-600 dark:text-indigo-400 hover:underline cursor-pointer mt-0.5"
              >
                查看 →
              </button>
            </div>
          </div>
        </div>
      </div>

      <!-- Ecosystem Matrix Cards (Elastic Single-Row Layout) -->
      <div 
        v-if="overviewData?.environments?.length > 0" 
        class="grid gap-4 overflow-x-auto custom-scrollbar pb-1 min-w-0" 
        :style="overviewGridStyle"
      >
        <div 
          v-for="env in overviewData.environments" 
          :key="env.id"
          class="card-base p-4 flex flex-col justify-between space-y-3 hover:border-neutral-300 dark:hover:border-neutral-700 transition-colors min-w-[170px]"
        >
          <div>
            <div class="flex items-center justify-between">
              <div class="flex items-center gap-2">
                <span class="w-2.5 h-2.5 rounded-full" :class="getCategoryDot(env.id)"></span>
                <span class="font-bold text-sm text-neutral-900 dark:text-white">{{ env.name }}</span>
              </div>
              <span class="font-mono text-xs font-bold text-neutral-900 dark:text-white">
                {{ formatBytes(env.cacheSize) }}
              </span>
            </div>
            
            <div class="text-xs text-neutral-400 font-mono mt-1">
              {{ env.mainVersion || '已安装' }}
            </div>

            <!-- Toolchain preview badges -->
            <div class="flex items-center gap-1 flex-wrap mt-2.5">
              <span 
                v-for="(ver, tool) in env.tools" 
                :key="tool" 
                class="px-1.5 py-0.5 rounded text-[10px] bg-neutral-100 dark:bg-neutral-800 text-neutral-600 dark:text-neutral-300 font-mono"
              >
                {{ tool }}
              </span>
            </div>
          </div>

          <div class="flex items-center justify-between pt-2 border-t border-neutral-100 dark:border-neutral-800/80">
            <button 
              @click="activeEnvId = env.id" 
              class="text-xs font-medium text-indigo-600 dark:text-indigo-400 hover:underline cursor-pointer"
            >
              查看详情 →
            </button>
            <button 
              v-if="env.cacheSize > 0"
              @click="promptCleanEnvFromOverview(env)" 
              class="p-1 rounded text-neutral-400 hover:text-amber-600 dark:hover:text-amber-400 transition-colors cursor-pointer"
              title="清理该生态缓存"
            >
              <Trash2 class="w-3.5 h-3.5" />
            </button>
          </div>
        </div>
      </div>



      <!-- Zero-State Silence Fallback -->
      <div v-else-if="overviewData && overviewData.environments.length === 0" class="card-base p-12 text-center text-neutral-400 font-sans space-y-3">
        <Package class="w-10 h-10 mx-auto text-neutral-300 dark:text-neutral-700" />
        <div class="font-medium text-sm text-neutral-700 dark:text-neutral-300">本机未检测到受管开发环境</div>
        <p class="text-xs text-neutral-400 max-w-md mx-auto">
          系统支持自动探测管理 Node.js、Python、Go 和 Rust。您可在系统中安装对应的运行时或版本管理工具后刷新查看。
        </p>
      </div>

    </div>

    <!-- 2. SINGLE ECOSYSTEM VIEW (单生态详情) -->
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

            <!-- Version badge and inline path -->
            <div class="flex items-center gap-2 flex-wrap pt-1">
              <span class="px-2 py-0.5 rounded-md text-xs font-mono font-bold bg-emerald-500/10 text-emerald-600 dark:text-emerald-400 border border-emerald-500/20">
                {{ currentEnv.mainVersion || '已安装' }}
              </span>
              <span class="text-xs text-neutral-400 font-mono truncate max-w-sm" :title="currentEnv.binPath">
                {{ currentEnv.binPath || '系统环境' }}
              </span>
            </div>
          </div>

          <!-- Installed Versions List & Version Management -->
          <div class="pt-2 border-t border-neutral-100 dark:border-neutral-800/80 space-y-2.5">
            <div class="flex items-center justify-between text-xs font-medium text-neutral-500 dark:text-neutral-400">
              <span class="flex items-center gap-1.5">
                <Layers class="w-3.5 h-3.5 text-neutral-400" />
                <span>版本管理 ({{ currentEnv.versions?.length || 1 }})</span>
              </span>

              <!-- Action Controls Area -->
              <div class="flex items-center gap-2">
                <!-- Toolchain Bootstrap Button (e.g. Python missing uv) -->
                <button
                  v-if="versionMeta?.canBootstrap"
                  @click="handleBootstrapToolchain(currentEnv.id)"
                  :disabled="bootstrapping"
                  class="px-2 py-0.5 rounded text-[11px] font-semibold bg-amber-500/10 text-amber-600 dark:text-amber-400 hover:bg-amber-500/20 border border-amber-500/20 transition-colors cursor-pointer flex items-center gap-1"
                >
                  <Zap class="w-3 h-3" />
                  <span>{{ bootstrapping ? '正在安装...' : `安装 ${versionMeta.managerName}` }}</span>
                </button>

                <!-- Install New Version (nodejs, python, rust) -->
                <button
                  v-if="currentEnv.id !== 'system' && currentEnv.id !== 'golang'"
                  @click="openInstallModal(currentEnv.id)"
                  class="px-2 py-0.5 rounded text-[11px] font-semibold bg-indigo-500/10 text-indigo-600 dark:text-indigo-400 hover:bg-indigo-500/20 border border-indigo-500/20 transition-colors cursor-pointer flex items-center gap-1"
                >
                  <Plus class="w-3 h-3" />
                  <span>安装新版本</span>
                </button>

                <!-- Go Upgrade / Check -->
                <button
                  v-else-if="currentEnv.id === 'golang'"
                  @click="handleUpgradeGo"
                  :disabled="upgradingGo"
                  class="px-2 py-0.5 rounded text-[11px] font-semibold transition-colors cursor-pointer flex items-center gap-1"
                  :class="goLatestIsNewer 
                    ? 'bg-emerald-500/10 text-emerald-600 dark:text-emerald-400 hover:bg-emerald-500/20 border border-emerald-500/20' 
                    : 'bg-neutral-100 dark:bg-neutral-800 text-neutral-600 dark:text-neutral-300 hover:bg-neutral-200 dark:hover:bg-neutral-700'"
                >
                  <RefreshCw class="w-3 h-3" :class="{ 'animate-spin': upgradingGo }" />
                  <span>{{ upgradingGo ? '升级中...' : (goLatestIsNewer ? `升级至 ${versionMeta?.availableVersions?.[0]?.version}` : '检测最新版') }}</span>
                </button>
              </div>
            </div>

            <!-- Toolchain Bootstrapping Card (Zero-noise progressive disclosure) -->
            <div v-if="versionMeta?.canBootstrap" class="p-3 rounded-xl bg-amber-50/70 dark:bg-amber-950/30 border border-amber-200/80 dark:border-amber-800/60 text-xs space-y-1.5">
              <div class="flex items-center justify-between">
                <div class="flex items-center gap-1.5 font-bold text-amber-800 dark:text-amber-200">
                  <Sparkles class="w-3.5 h-3.5 text-amber-500" />
                  <span>推荐安装 {{ versionMeta.managerName }} 现代化工具链</span>
                </div>
                <button
                  @click="handleBootstrapToolchain(currentEnv.id)"
                  :disabled="bootstrapping"
                  class="px-2.5 py-1 rounded-lg text-xs font-semibold bg-amber-500 text-white hover:bg-amber-600 disabled:opacity-50 transition-colors cursor-pointer"
                >
                  {{ bootstrapping ? '正在安装...' : `一键安装 ${versionMeta.managerName}` }}
                </button>
              </div>
              <p class="text-[11px] text-amber-700/80 dark:text-amber-300/80 leading-relaxed">
                {{ versionMeta.bootstrapTip }}
              </p>
            </div>

            <!-- Go Upgrade Notice Banner -->
            <div v-else-if="currentEnv.id === 'golang' && goLatestIsNewer" class="p-3 rounded-xl bg-emerald-50/70 dark:bg-emerald-950/30 border border-emerald-200/80 dark:border-emerald-800/60 text-xs flex items-center justify-between">
              <div class="space-y-0.5">
                <div class="font-bold text-emerald-800 dark:text-emerald-200 flex items-center gap-1.5">
                  <ArrowUpCircle class="w-3.5 h-3.5 text-emerald-500" />
                  <span>发现官方最新稳定版: {{ versionMeta.availableVersions[0].version }}</span>
                </div>
                <div class="text-[11px] text-emerald-700/80 dark:text-emerald-300/80 font-mono">
                  当前系统版本: {{ currentEnv.mainVersion }}
                </div>
              </div>
              <button
                @click="handleUpgradeGo"
                :disabled="upgradingGo"
                class="px-2.5 py-1 rounded-lg text-xs font-semibold bg-emerald-600 text-white hover:bg-emerald-700 disabled:opacity-50 transition-colors cursor-pointer"
              >
                {{ upgradingGo ? '升级中...' : '一键升级' }}
              </button>
            </div>

            <!-- Multi-version list -->
            <div v-if="currentEnv.versions?.length > 1" class="grid grid-cols-1 sm:grid-cols-2 gap-2 max-h-36 overflow-y-auto custom-scrollbar pr-0.5">
              <div 
                v-for="ver in currentEnv.versions" 
                :key="ver.version"
                class="flex items-center justify-between p-2.5 rounded-xl bg-neutral-50/80 dark:bg-neutral-950/60 border border-neutral-200/80 dark:border-neutral-800/80 text-xs font-mono"
              >
                <div class="flex items-center gap-1.5 truncate">
                  <span class="font-bold text-neutral-800 dark:text-neutral-200 truncate">{{ ver.version }}</span>
                  <span 
                    v-if="ver.isCurrent" 
                    class="px-1.5 py-0.2 rounded text-[9px] bg-emerald-500/10 text-emerald-600 dark:text-emerald-400 font-sans font-medium"
                  >
                    默认
                  </span>
                </div>

                <div class="flex items-center gap-1.5 flex-shrink-0">
                  <span v-if="ver.size > 0" class="text-[10px] text-neutral-400">{{ formatBytes(ver.size) }}</span>
                  
                  <!-- Switch to Default Version Button -->
                  <button
                    v-if="!ver.isCurrent && (currentEnv.id === 'nodejs' || currentEnv.id === 'rust' || currentEnv.id === 'python')"
                    @click="promptUseVersion(currentEnv, ver)"
                    class="p-1 hover:bg-emerald-50 dark:hover:bg-emerald-950/50 rounded text-neutral-400 hover:text-emerald-600 dark:hover:text-emerald-400 transition-colors cursor-pointer"
                    :title="currentEnv.id === 'python' ? '设为 uv 全局默认版本' : '设为当前默认版本'"
                  >
                    <CheckCircle2 class="w-3 h-3" />
                  </button>

                  <!-- Remove Version Button -->
                  <button
                    v-if="!ver.isCurrent"
                    @click="promptRemoveVersion(currentEnv, ver)"
                    class="p-1 hover:bg-rose-50 dark:hover:bg-rose-950/50 rounded text-neutral-400 hover:text-rose-600 dark:hover:text-rose-400 transition-colors cursor-pointer"
                    title="卸载"
                  >
                    <Trash2 class="w-3 h-3" />
                  </button>
                </div>
              </div>
            </div>

            <!-- Single version balanced preview -->
            <div v-else class="flex items-center justify-between p-3 rounded-xl bg-neutral-50/80 dark:bg-neutral-950/60 border border-neutral-200/80 dark:border-neutral-800/80 text-xs font-mono">
              <div class="flex items-center gap-2 truncate">
                <span class="w-2 h-2 rounded-full bg-emerald-500 flex-shrink-0"></span>
                <span class="font-bold text-neutral-800 dark:text-neutral-200 truncate">{{ currentEnv.mainVersion || '已安装' }}</span>
                <span class="text-[10px] text-neutral-400 font-sans">当前版本</span>
              </div>
              <span class="text-[10px] text-neutral-400 font-mono">
                {{ currentEnv.id === 'nodejs' && currentEnv.binPath?.includes('.nvm') ? 'NVM 托管' : currentEnv.id === 'rust' ? 'Rustup 托管' : currentEnv.id === 'python' && currentEnv.tools?.uv ? 'uv 托管' : '系统底座' }}
              </span>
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
                class="inline-flex items-center gap-1 px-2.5 py-0.5 rounded-lg bg-neutral-100 dark:bg-neutral-800/70 text-neutral-700 dark:text-neutral-300 font-mono text-[11px] border border-neutral-200/80 dark:border-neutral-700/80"
              >
                <strong class="font-semibold text-neutral-900 dark:text-white">{{ tool }}</strong>
                <span class="text-neutral-400 text-[10px]">{{ ver }}</span>
              </span>
            </div>
          </div>

          <!-- Summary stats -->
          <div class="grid grid-cols-2 gap-3 pt-2 border-t border-neutral-100 dark:border-neutral-800/80">
            <div class="p-3 rounded-xl bg-neutral-50/80 dark:bg-neutral-950/60 border border-neutral-200/80 dark:border-neutral-800/80">
              <div class="text-[11px] text-neutral-400">缓存目录</div>
              <div class="text-sm font-bold font-mono text-neutral-900 dark:text-white mt-0.5">
                {{ currentEnvCaches.length }} <span class="text-xs font-normal text-neutral-400 font-sans">个</span>
              </div>
            </div>

            <div class="p-3 rounded-xl bg-neutral-50/80 dark:bg-neutral-950/60 border border-neutral-200/80 dark:border-neutral-800/80">
              <div class="text-[11px] text-neutral-400">全局工具</div>
              <div class="text-sm font-bold font-mono text-neutral-900 dark:text-white mt-0.5">
                {{ currentEnv.globalPkgs?.length || 0 }} <span class="text-xs font-normal text-neutral-400 font-sans">个</span>
              </div>
            </div>
          </div>

        </div>

      </div>

      <!-- Registry Mirror Configuration Card -->
      <div v-if="currentRegistryInfo" class="card-base p-5 space-y-3.5 font-sans">
        <div class="flex flex-col sm:flex-row sm:items-center justify-between gap-3 pb-3 border-b border-neutral-100 dark:border-neutral-800/80">
          <div class="flex items-center gap-3">
            <div class="w-9 h-9 rounded-xl bg-indigo-500/10 text-indigo-600 dark:text-indigo-400 flex items-center justify-center flex-shrink-0">
              <Globe class="w-4 h-4" />
            </div>
            <div>
              <div class="flex items-center gap-2">
                <h3 class="font-bold text-sm text-neutral-900 dark:text-white">包管理器镜像源</h3>
                <span 
                  class="px-2 py-0.5 rounded text-[10px] font-mono font-medium"
                  :class="currentRegistryInfo.isCustom ? 'bg-amber-500/10 text-amber-600 dark:text-amber-400 border border-amber-500/20' : 'bg-emerald-500/10 text-emerald-600 dark:text-emerald-400 border border-emerald-500/20'"
                >
                  {{ currentRegistryInfo.isCustom ? '自定义源' : '已加速' }}
                </span>
              </div>
              <div class="text-xs text-neutral-500 dark:text-neutral-400 flex items-center gap-1.5 mt-0.5 font-mono">
                <span class="text-neutral-400 font-sans">当前生效:</span>
                <span class="font-bold text-neutral-800 dark:text-neutral-200 select-all">{{ currentRegistryInfo.currentRegistry }}</span>
                <span 
                  v-if="latencyMap[currentRegistryInfo.currentRegistry]?.ms > 0"
                  class="ml-1 text-[10px] text-emerald-600 dark:text-emerald-400 font-bold flex items-center gap-0.5"
                >
                  <Zap class="w-2.5 h-2.5" />
                  {{ latencyMap[currentRegistryInfo.currentRegistry].ms }}ms
                </span>
              </div>
            </div>
          </div>

          <!-- Actions -->
          <div class="flex items-center gap-2 flex-wrap">
            <button
              v-if="fastestPreset && !isCurrentPreset(currentRegistryInfo.currentRegistry, fastestPreset.url)"
              @click="handleSwitchRegistry(currentRegistryInfo.category, fastestPreset.url)"
              :disabled="registrySwitching"
              class="flex items-center gap-1.5 px-3 py-1.5 rounded-xl text-xs font-medium bg-emerald-500/10 hover:bg-emerald-500/20 text-emerald-600 dark:text-emerald-400 border border-emerald-500/30 transition-colors cursor-pointer"
              :title="`一键切换至最快源: ${fastestPreset.name} (${latencyMap[fastestPreset.url]?.ms}ms)`"
            >
              <Zap class="w-3.5 h-3.5 text-emerald-500" />
              <span>推荐最快: {{ fastestPreset.name.split(' ')[0] }} ({{ latencyMap[fastestPreset.url]?.ms }}ms)</span>
            </button>

            <button
              @click="testAllPresetsLatency(currentRegistryInfo.category)"
              class="flex items-center gap-1.5 px-3 py-1.5 rounded-xl text-xs font-medium bg-neutral-100 hover:bg-neutral-200 dark:bg-neutral-800 dark:hover:bg-neutral-700 text-neutral-700 dark:text-neutral-300 transition-colors cursor-pointer"
              title="并发测速所有预设源"
            >
              <Zap class="w-3.5 h-3.5 text-amber-500" />
              <span>测速</span>
            </button>
            <button
              @click="isEditingCustomRegistry = !isEditingCustomRegistry"
              class="px-3 py-1.5 rounded-xl text-xs font-medium border border-neutral-200 dark:border-neutral-700 text-neutral-700 dark:text-neutral-300 hover:bg-neutral-50 dark:hover:bg-neutral-800 transition-colors cursor-pointer"
            >
              {{ isEditingCustomRegistry ? '收起自定义' : '自定义源' }}
            </button>
          </div>
        </div>

        <!-- Custom URL Input -->
        <div v-if="isEditingCustomRegistry" class="p-3.5 rounded-xl bg-neutral-50 dark:bg-neutral-950/70 border border-neutral-200 dark:border-neutral-800 space-y-2">
          <div class="text-xs font-medium text-neutral-700 dark:text-neutral-300">输入自定义私有源或企业内网镜像地址</div>
          <div class="flex items-center gap-2">
            <input
              v-model="customRegistryInput"
              type="text"
              placeholder="如 https://nexus.company.com/repository/npm-group/"
              class="flex-1 px-3 py-1.5 text-xs font-mono rounded-xl bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 text-neutral-900 dark:text-white placeholder:text-neutral-400 focus:outline-none focus:ring-1 focus:ring-indigo-500"
              @keydown.enter="handleSwitchRegistry(currentRegistryInfo.category, customRegistryInput)"
            />
            <button
              @click="handleSwitchRegistry(currentRegistryInfo.category, customRegistryInput)"
              :disabled="!customRegistryInput.trim() || registrySwitching"
              class="px-3.5 py-1.5 rounded-xl text-xs font-semibold bg-neutral-900 dark:bg-neutral-100 text-white dark:text-neutral-900 hover:bg-neutral-800 dark:hover:bg-neutral-200 disabled:opacity-40 transition-colors cursor-pointer"
            >
              {{ registrySwitching ? '应用中...' : '应用并生效' }}
            </button>
          </div>
        </div>

        <!-- Presets Grid (Elastic Single-Row Layout) -->
        <div 
          class="grid gap-2.5 overflow-x-auto custom-scrollbar pb-1 min-w-0" 
          :style="presetsGridStyle"
        >
          <div
            v-for="preset in currentRegistryInfo.presets"
            :key="preset.id"
            @click="handleSwitchRegistry(currentRegistryInfo.category, preset.url)"
            class="p-3 rounded-xl border transition-all cursor-pointer group flex flex-col justify-between gap-1.5 relative overflow-hidden min-w-[150px]"
            :class="isCurrentPreset(currentRegistryInfo.currentRegistry, preset.url) 
              ? 'bg-indigo-50/50 dark:bg-indigo-950/20 border-indigo-500/40 dark:border-indigo-500/40 ring-1 ring-indigo-500/20' 
              : 'bg-neutral-50/60 dark:bg-neutral-950/40 border-neutral-200/70 dark:border-neutral-800/70 hover:border-neutral-300 dark:hover:border-neutral-700'"
          >
            <div class="flex items-center justify-between">
              <span class="font-bold text-xs text-neutral-900 dark:text-white truncate" :title="preset.name">
                {{ preset.name }}
              </span>
              <CheckCircle2 v-if="isCurrentPreset(currentRegistryInfo.currentRegistry, preset.url)" class="w-3.5 h-3.5 text-indigo-600 dark:text-indigo-400 flex-shrink-0" />
            </div>

            <div class="text-[11px] font-mono text-neutral-400 truncate" :title="preset.url">
              {{ preset.url }}
            </div>

            <!-- Latency badge -->
            <div class="flex items-center justify-between pt-1 border-t border-neutral-100 dark:border-neutral-800/60 text-[10px]">
              <span class="text-neutral-400 font-sans">网络延迟</span>
              <span v-if="latencyMap[preset.url]?.testing" class="text-neutral-400 animate-pulse font-mono">测速中...</span>
              <span v-else-if="latencyMap[preset.url]?.ok" class="font-mono font-bold" :class="latencyMap[preset.url].ms < 100 ? 'text-emerald-500' : latencyMap[preset.url].ms < 300 ? 'text-amber-500' : 'text-rose-500'">
                {{ latencyMap[preset.url].ms }} ms
              </span>
              <span v-else-if="latencyMap[preset.url]?.ok === false" class="text-rose-500 font-sans">超时</span>
              <span v-else class="text-neutral-400 font-mono">-</span>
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
          <div class="flex items-center gap-2.5">
            <span class="text-xs text-neutral-400 font-mono">{{ currentEnvCaches.length }} 项</span>
            <button
              v-if="currentEnv?.cacheSize > 0"
              @click="promptCleanCurrentEnv"
              class="flex items-center gap-1 px-2.5 py-1 rounded-lg text-xs font-medium bg-amber-500/10 hover:bg-amber-500/20 text-amber-600 dark:text-amber-400 border border-amber-500/30 transition-colors btn-interaction whitespace-nowrap cursor-pointer"
              title="一键清理该生态全部缓存"
            >
              <Trash2 class="w-3 h-3" />
              <span>清理全部</span>
            </button>
          </div>
        </div>

        <div class="overflow-x-auto">
          <table class="w-full text-left text-xs">
            <thead class="bg-neutral-50 dark:bg-neutral-950/80 border-b border-neutral-200 dark:border-neutral-800 text-neutral-500 dark:text-neutral-400 font-medium select-none whitespace-nowrap">
              <tr>
                <th class="py-3 px-4 w-48">名称</th>
                <th class="py-3 px-4">路径</th>
                <th class="py-3 px-4 w-32">占用</th>
                <th class="py-3 px-4 w-48">命令</th>
                <th class="py-3 px-4 text-right w-28">操作</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-neutral-100 dark:divide-neutral-800/60 font-mono">
              <tr 
                v-for="cache in currentEnvCaches" 
                :key="cache.id"
                class="hover:bg-neutral-50/80 dark:hover:bg-neutral-800/30 transition-colors group"
              >
                <!-- Name -->
                <td class="py-3 px-4 font-sans font-bold text-neutral-900 dark:text-white">
                  {{ cache.name }}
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

                <!-- Actions: Inspect Packages + Clean -->
                <td class="py-3 px-4 text-right whitespace-nowrap font-sans">
                  <div class="flex items-center justify-end gap-1">
                    <!-- Inspect Packages Button (Icon only if canInspect) -->
                    <button
                      v-if="cache.canInspect !== false"
                      @click="openCacheInspector(cache)"
                      :disabled="cache.size === 0"
                      class="p-1.5 rounded hover:bg-neutral-200 dark:hover:bg-neutral-800 text-neutral-400 hover:text-neutral-700 dark:hover:text-neutral-200 transition-colors disabled:opacity-30 cursor-pointer"
                      title="查看包体明细"
                    >
                      <Eye class="w-3.5 h-3.5" />
                    </button>

                    <!-- Clean Single Cache Button -->
                    <button
                      @click="promptCleanSingle(cache)"
                      :disabled="cache.size === 0"
                      class="p-1.5 rounded hover:bg-rose-50 dark:hover:bg-rose-950/50 text-neutral-400 hover:text-rose-600 dark:hover:text-rose-400 transition-colors disabled:opacity-30 cursor-pointer"
                      title="清理"
                    >
                      <Trash2 class="w-3.5 h-3.5" />
                    </button>
                  </div>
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

      <!-- Bottom Detailed Section 2: Global Tools (全局工具，支持管理闭环) -->
      <div class="card-base overflow-hidden">
        <div class="px-5 py-3 border-b border-neutral-200 dark:border-neutral-800 flex items-center justify-between bg-neutral-50/50 dark:bg-neutral-950/40">
          <div class="flex items-center gap-2">
            <Package class="w-4 h-4 text-purple-500" />
            <h4 class="font-bold text-xs text-neutral-900 dark:text-white">{{ currentEnv.id === 'system' ? '基础构建底座' : '全局工具' }}</h4>
            <span class="text-xs text-neutral-400 font-mono">({{ currentEnv.globalPkgs?.length || 0 }})</span>
          </div>

          <div class="flex items-center gap-2">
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
        </div>

        <div class="overflow-x-auto">
          <table class="w-full text-left text-xs">
            <thead class="bg-neutral-50 dark:bg-neutral-950/80 border-b border-neutral-200 dark:border-neutral-800 text-neutral-500 dark:text-neutral-400 font-medium select-none whitespace-nowrap">
              <tr>
                <th class="py-3 px-4">名称</th>
                <th class="py-3 px-4 w-36">版本</th>
                <th class="py-3 px-4 w-36">来源</th>
                <th class="py-3 px-4 text-right w-24">操作</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-neutral-100 dark:divide-neutral-800/60 font-mono">
              <tr 
                v-for="pkg in filteredPackages" 
                :key="pkg.name"
                class="hover:bg-neutral-50/80 dark:hover:bg-neutral-800/30 transition-colors group"
              >
                <td class="py-2.5 px-4 font-bold text-neutral-900 dark:text-white">
                  <div class="flex items-center gap-2">
                    <Package class="w-3.5 h-3.5 text-neutral-400 flex-shrink-0" />
                    <span>{{ pkg.name }}</span>
                  </div>
                </td>
                <td class="py-2.5 px-4 text-neutral-700 dark:text-neutral-300">
                  {{ pkg.version }}
                </td>
                <td class="py-2.5 px-4 text-neutral-400 text-[11px]">
                  <span class="px-1.5 py-0.5 rounded bg-neutral-100 dark:bg-neutral-800 text-neutral-600 dark:text-neutral-300">
                    {{ pkg.manager }}
                  </span>
                </td>
                <td class="py-2.5 px-4 text-right whitespace-nowrap font-sans">
                  <!-- System base tools are immutable -->
                  <span v-if="currentEnv.id === 'system'" class="text-[11px] text-neutral-400 font-sans select-none">
                    系统底座
                  </span>
                  <div v-else class="flex items-center justify-end gap-1">
                    <!-- Update button -->
                    <button
                      @click="handlePackageUpdate(pkg)"
                      :disabled="pkgActionLoading[`${pkg.name}_update`]"
                      class="p-1 hover:bg-neutral-200 dark:hover:bg-neutral-800 rounded text-neutral-400 hover:text-indigo-600 dark:hover:text-indigo-400 transition-colors cursor-pointer"
                      title="升级至最新版本"
                    >
                      <RefreshCw class="w-3.5 h-3.5" :class="{ 'animate-spin': pkgActionLoading[`${pkg.name}_update`] }" />
                    </button>

                    <!-- Uninstall button -->
                    <button
                      @click="promptPackageUninstall(pkg)"
                      class="p-1 hover:bg-rose-50 dark:hover:bg-rose-950/50 rounded text-neutral-400 hover:text-rose-600 dark:hover:text-rose-400 transition-colors cursor-pointer"
                      title="卸载该工具"
                    >
                      <Trash2 class="w-3.5 h-3.5" />
                    </button>
                  </div>
                </td>
              </tr>

              <tr v-if="filteredPackages.length === 0">
                <td colspan="4" class="py-8 text-center text-neutral-400 font-sans">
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
          <span>执行日志</span>
        </span>
        <div class="flex items-center gap-2">
          <button @click="handleCopy(cleanLog, 'clean_log')" class="hover:text-white text-[11px] cursor-pointer">复制</button>
          <button @click="cleanLog = ''" class="hover:text-white text-[11px] cursor-pointer">清空</button>
        </div>
      </div>
      <pre class="whitespace-pre-wrap leading-relaxed max-h-48 overflow-y-auto custom-scrollbar">{{ cleanLog }}</pre>
    </div>

    <!-- Package Cache Deep Inspector Modal (Enhanced with Multi-select, Sorting, Pagination) -->
    <Teleport to="body">
      <div 
        v-if="inspectModal.visible"
        class="fixed inset-0 z-50 flex items-center justify-center p-4 sm:p-6 bg-black/15 dark:bg-black/35 backdrop-blur-md transition-all duration-200 animate-in fade-in"
      >
        <div 
          class="w-full max-w-4xl bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 rounded-2xl shadow-2xl overflow-hidden flex flex-col max-h-[85vh] font-sans animate-in zoom-in-95 duration-200"
        >
          <!-- Header -->
          <div class="p-4 sm:p-5 border-b border-neutral-200 dark:border-neutral-800 flex items-center justify-between gap-4 bg-neutral-50/50 dark:bg-neutral-950/40">
            <div class="flex items-center gap-3 min-w-0">
              <div class="w-9 h-9 rounded-xl bg-indigo-500/10 text-indigo-600 dark:text-indigo-400 flex items-center justify-center flex-shrink-0">
                <HardDrive class="w-4 h-4" />
              </div>
              <div class="min-w-0">
                <div class="flex items-center gap-2">
                  <h3 class="font-bold text-sm text-neutral-900 dark:text-white truncate">{{ inspectModal.cacheName }}</h3>
                  <span class="px-2 py-0.5 rounded text-xs font-mono bg-neutral-200 dark:bg-neutral-800 text-neutral-600 dark:text-neutral-300 font-semibold">
                    {{ formatBytes(inspectModal.totalSize) }}
                  </span>
                </div>
                <div class="text-[11px] text-neutral-400 font-mono mt-0.5">
                  共 {{ inspectModal.totalCount }} 个包体缓存
                </div>
              </div>
            </div>

            <!-- Actions: Sorting, Search and Close -->
            <div class="flex items-center gap-2 flex-shrink-0">
              <!-- Sort selection -->
              <select
                v-model="inspectModal.sort"
                class="px-2.5 py-1.5 text-xs rounded-xl bg-white dark:bg-neutral-950 border border-neutral-200 dark:border-neutral-800 text-neutral-700 dark:text-neutral-300 focus:outline-none cursor-pointer"
              >
                <option value="size_desc">按体积从大到小</option>
                <option value="size_asc">按体积从小到大</option>
                <option value="name_asc">按包名字母排序</option>
              </select>

              <div class="relative w-44 sm:w-56">
                <Search class="w-3.5 h-3.5 absolute left-2.5 top-1/2 -translate-y-1/2 text-neutral-400" />
                <input
                  v-model="inspectModal.search"
                  type="text"
                  placeholder="搜索缓存包名..."
                  class="w-full pl-8 pr-7 py-1.5 text-xs rounded-xl bg-white dark:bg-neutral-950 border border-neutral-200 dark:border-neutral-800 text-neutral-900 dark:text-white placeholder:text-neutral-400 focus:outline-none"
                />
                <button v-if="inspectModal.search" @click="inspectModal.search = ''" class="absolute right-2.5 top-1/2 -translate-y-1/2 text-neutral-400 hover:text-neutral-600">
                  <X class="w-3 h-3" />
                </button>
              </div>

              <button 
                @click="inspectModal.visible = false"
                class="p-2 rounded-xl text-neutral-400 hover:text-neutral-700 dark:hover:text-neutral-200 hover:bg-neutral-100 dark:hover:bg-neutral-800 transition-colors cursor-pointer"
              >
                <X class="w-4 h-4" />
              </button>
            </div>
          </div>

          <!-- CAS Notice banner if non-removable -->
          <div 
            v-if="!inspectModal.loading && inspectModal.packages.length > 0 && !hasAnyRemovablePackages"
            class="px-4 py-2.5 bg-indigo-50/70 dark:bg-indigo-950/30 border-b border-indigo-100 dark:border-indigo-900/40 text-xs text-indigo-800 dark:text-indigo-300 flex items-center justify-between gap-3 flex-shrink-0"
          >
            <div class="flex items-center gap-2 min-w-0">
              <Info class="w-4 h-4 text-indigo-500 flex-shrink-0" />
              <span class="truncate">该缓存采用内容寻址存储(CAS)与硬链接机制，单独删除碎片会损坏项目依赖。</span>
            </div>
            <span class="text-indigo-600 dark:text-indigo-400 text-[11px] flex-shrink-0 font-medium">请在概览页点击「清理」执行全局 prune 深度修剪</span>
          </div>

          <!-- Body: Packages Table with Selection & Pagination -->
          <div class="flex-1 overflow-y-auto p-0 custom-scrollbar">
            <!-- Loading -->
            <div v-if="inspectModal.loading" class="p-12 text-center text-xs text-neutral-400 space-y-2">
              <RefreshCw class="w-5 h-5 animate-spin mx-auto text-indigo-500" />
              <div>正在扫描包体明细...</div>
            </div>

            <!-- List -->
            <table v-else class="w-full text-left text-xs">
              <thead class="sticky top-0 bg-neutral-50 dark:bg-neutral-950/90 border-b border-neutral-200 dark:border-neutral-800 text-neutral-500 dark:text-neutral-400 font-medium select-none whitespace-nowrap z-10">
                <tr>
                  <th class="py-3 px-3 w-10 text-center">
                    <button 
                      v-if="hasRemovableOnCurrentPage"
                      @click="toggleSelectAllCurrentPage" 
                      class="text-neutral-400 hover:text-neutral-700 dark:hover:text-neutral-200 cursor-pointer"
                      title="全选/取消全选当前页 (50项)"
                    >
                      <CheckSquare v-if="isAllCurrentPageSelected" class="w-4 h-4 text-indigo-500" />
                      <Square v-else class="w-4 h-4" />
                    </button>
                    <span v-else class="text-neutral-300 dark:text-neutral-700 select-none">-</span>
                  </th>
                  <th class="py-3 px-4">包名 / 模块路径</th>
                  <th class="py-3 px-4 w-32">版本 / 类型</th>
                  <th class="py-3 px-4 w-28">大小</th>
                  <th class="py-3 px-4">存储路径</th>
                  <th class="py-3 px-4 text-right w-20">操作</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-neutral-100 dark:divide-neutral-800/60 font-mono">
                <tr 
                  v-for="pkg in paginatedInspectPackages" 
                  :key="pkg.path"
                  class="hover:bg-neutral-50/80 dark:hover:bg-neutral-800/30 transition-colors group"
                  :class="{ 'bg-indigo-50/40 dark:bg-indigo-950/20': selectedInspectPkgs.some(s => s.path === pkg.path) }"
                >
                  <!-- Checkbox -->
                  <td class="py-2.5 px-3 text-center">
                    <button 
                      v-if="pkg.removable"
                      @click="toggleSelectPkg(pkg)"
                      class="text-neutral-400 hover:text-neutral-700 dark:hover:text-neutral-200 cursor-pointer"
                    >
                      <CheckSquare v-if="selectedInspectPkgs.some(s => s.path === pkg.path)" class="w-4 h-4 text-indigo-500" />
                      <Square v-else class="w-4 h-4" />
                    </button>
                    <span v-else class="text-neutral-300 dark:text-neutral-700 text-xs select-none" title="该条目受全局 CAS 索引保护，请使用统一清理命令修剪">-</span>
                  </td>

                  <!-- Name -->
                  <td class="py-2.5 px-4 font-sans font-bold text-neutral-900 dark:text-white max-w-xs truncate" :title="pkg.name">
                    {{ pkg.name }}
                  </td>

                  <!-- Version -->
                  <td class="py-2.5 px-4 text-neutral-600 dark:text-neutral-300">
                    <span v-if="pkg.version && pkg.version !== '-'" class="px-1.5 py-0.2 rounded bg-neutral-100 dark:bg-neutral-800 text-[11px]">
                      {{ pkg.version }}
                    </span>
                    <span v-else class="text-neutral-400">-</span>
                  </td>

                  <!-- Size -->
                  <td class="py-2.5 px-4 font-bold text-neutral-900 dark:text-white whitespace-nowrap">
                    {{ formatBytes(pkg.size) }}
                  </td>

                  <!-- Path with Copy -->
                  <td class="py-2.5 px-4 text-neutral-400 text-[11px]">
                    <div class="flex items-center gap-1.5">
                      <span class="truncate max-w-xs" :title="pkg.paths ? pkg.paths.join('\n') : pkg.path">
                        {{ pkg.path }}
                      </span>
                      <span v-if="pkg.copies > 1" class="px-1 rounded bg-neutral-100 dark:bg-neutral-800 text-[10px] text-neutral-500 flex-shrink-0">
                        +{{ pkg.copies - 1 }}
                      </span>
                      <button 
                        @click="handleCopy(pkg.paths ? pkg.paths.join('\n') : pkg.path, pkg.name)"
                        class="opacity-0 group-hover:opacity-100 transition-opacity p-0.5 hover:bg-neutral-200 dark:hover:bg-neutral-800 rounded text-neutral-400 hover:text-neutral-700 dark:hover:text-neutral-200 flex-shrink-0 cursor-pointer"
                        title="复制路径"
                      >
                        <Check v-if="copiedPath === pkg.name" class="w-3 h-3 text-emerald-500" />
                        <Copy v-else class="w-3 h-3" />
                      </button>
                    </div>
                  </td>

                  <!-- Delete single button -->
                  <td class="py-2.5 px-4 text-right whitespace-nowrap font-sans">
                    <button
                      v-if="pkg.removable"
                      @click="promptDeletePackage(pkg)"
                      class="p-1 hover:bg-rose-50 dark:hover:bg-rose-950/50 rounded text-neutral-400 hover:text-rose-600 dark:hover:text-rose-400 transition-colors cursor-pointer"
                      :title="pkg.copies > 1 ? `删除该包所有 ${pkg.copies} 处副本缓存` : '删除此包缓存'"
                    >
                      <Trash2 class="w-3.5 h-3.5" />
                    </button>
                    <span v-else class="text-[11px] text-neutral-400 dark:text-neutral-500 select-none" title="由内容寻址(CAS)或全局硬链接管理，请使用统一清理命令释放">
                      受保护
                    </span>
                  </td>
                </tr>

                <tr v-if="filteredInspectPackages.length === 0">
                  <td colspan="6" class="py-12 text-center text-neutral-400 font-sans">
                    {{ inspectModal.search ? '未找到匹配的缓存包' : '该目录暂无可展示的独立包体' }}
                  </td>
                </tr>
              </tbody>
            </table>
          </div>

          <!-- Footer with Batch Actions & Pagination -->
          <div class="p-3 px-5 border-t border-neutral-200 dark:border-neutral-800 flex items-center justify-between text-xs text-neutral-500 bg-neutral-50/50 dark:bg-neutral-950/40 flex-wrap gap-2">
            <!-- Left: Batch Selection Status -->
            <div class="flex items-center gap-3">
              <div v-if="selectedInspectPkgs.length > 0" class="flex items-center gap-2 font-mono">
                <span class="text-neutral-800 dark:text-neutral-200">
                  已选 <strong>{{ selectedInspectPkgs.length }}</strong> 项 (共 {{ formatBytes(totalSelectedInspectSize) }})
                </span>
                <button
                  @click="selectedInspectPkgs = []"
                  class="text-[11px] text-neutral-400 hover:text-neutral-700 dark:hover:text-neutral-200 underline cursor-pointer"
                >
                  清空
                </button>
              </div>
              <span v-else>
                共 {{ filteredInspectPackages.length }} 个包体
              </span>

              <button
                v-if="selectedInspectPkgs.length > 0"
                @click="promptBatchDeletePackages"
                class="px-3 py-1 rounded-lg bg-rose-600 hover:bg-rose-700 text-white font-medium transition-colors cursor-pointer flex items-center gap-1.5"
              >
                <Trash2 class="w-3 h-3" />
                <span>批量清理</span>
              </button>
            </div>

            <!-- Right: Pagination & Done -->
            <div class="flex items-center gap-3">
              <!-- Pagination controls -->
              <div v-if="totalInspectPages > 1" class="flex items-center gap-1 font-mono">
                <button
                  @click="inspectModal.currentPage--"
                  :disabled="inspectModal.currentPage <= 1"
                  class="p-1 rounded hover:bg-neutral-200 dark:hover:bg-neutral-800 disabled:opacity-30 cursor-pointer"
                >
                  <ChevronLeft class="w-4 h-4" />
                </button>
                <span class="px-2">{{ inspectModal.currentPage }} / {{ totalInspectPages }}</span>
                <button
                  @click="inspectModal.currentPage++"
                  :disabled="inspectModal.currentPage >= totalInspectPages"
                  class="p-1 rounded hover:bg-neutral-200 dark:hover:bg-neutral-800 disabled:opacity-30 cursor-pointer"
                >
                  <ChevronRight class="w-4 h-4" />
                </button>
              </div>

              <button 
                @click="inspectModal.visible = false"
                class="px-3.5 py-1.5 rounded-xl bg-neutral-900 dark:bg-neutral-100 text-white dark:text-neutral-900 font-semibold cursor-pointer"
              >
                完成
              </button>
            </div>
          </div>
        </div>
      </div>
    </Teleport>

    <!-- Install New Version Modal (Node.js / Python / Rust) -->
    <Teleport to="body">
      <div 
        v-if="installModal.visible"
        class="fixed inset-0 z-50 flex items-center justify-center p-4 sm:p-6 bg-black/20 dark:bg-black/40 backdrop-blur-md transition-all duration-200 animate-in fade-in"
      >
        <div 
          class="w-full max-w-xl bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 rounded-2xl shadow-2xl overflow-hidden flex flex-col font-sans animate-in zoom-in-95 duration-200"
        >
          <!-- Modal Header -->
          <div class="p-4 sm:p-5 border-b border-neutral-200 dark:border-neutral-800 flex items-center justify-between bg-neutral-50/50 dark:bg-neutral-950/40">
            <div class="flex items-center gap-3">
              <div class="w-9 h-9 rounded-xl bg-indigo-500/10 text-indigo-600 dark:text-indigo-400 flex items-center justify-center flex-shrink-0">
                <Layers class="w-4 h-4" />
              </div>
              <div>
                <h3 class="font-bold text-sm text-neutral-900 dark:text-white">
                  安装 {{ installModal.category === 'nodejs' ? 'Node.js' : installModal.category === 'python' ? 'Python' : 'Rust 工具链' }} 新版本
                </h3>
                <p class="text-[11px] text-neutral-400 font-mono mt-0.5">
                  通过 {{ versionMeta?.managerName || '包管理器' }} 极速拉取并自动配置环境变量
                </p>
              </div>
            </div>

            <button 
              @click="installModal.visible = false"
              :disabled="installModal.loading"
              class="p-2 rounded-xl text-neutral-400 hover:text-neutral-700 dark:hover:text-neutral-200 hover:bg-neutral-100 dark:hover:bg-neutral-800 transition-colors cursor-pointer"
            >
              <X class="w-4 h-4" />
            </button>
          </div>

          <!-- Modal Body -->
          <div class="p-5 space-y-4 max-h-[70vh] overflow-y-auto custom-scrollbar">
            <!-- Loading versions state -->
            <div v-if="versionMetaLoading && !versionMeta" class="py-8 text-center text-xs text-neutral-400 space-y-2">
              <RefreshCw class="w-5 h-5 animate-spin mx-auto text-indigo-500" />
              <div>正在获取可用版本索引...</div>
            </div>

            <template v-else>
              <!-- 1. Presets / Recommended Versions Grid -->
              <div class="space-y-2">
                <div class="text-xs font-semibold text-neutral-700 dark:text-neutral-300 flex items-center justify-between">
                  <span>推荐与常用版本</span>
                  <span class="text-[11px] text-neutral-400 font-normal">已自动应用镜像源加速</span>
                </div>

                <div class="grid grid-cols-1 sm:grid-cols-2 gap-2">
                  <div 
                    v-for="item in versionMeta?.availableVersions || []"
                    :key="item.version"
                    class="p-3 rounded-xl border transition-all flex items-center justify-between gap-2"
                    :class="item.installed 
                      ? 'bg-neutral-50/60 dark:bg-neutral-950/40 border-neutral-200/60 dark:border-neutral-800/60 opacity-85' 
                      : 'bg-white dark:bg-neutral-900 border-neutral-200 dark:border-neutral-800 hover:border-indigo-400 dark:hover:border-indigo-600'"
                  >
                    <div class="min-w-0 space-y-0.5">
                      <div class="flex items-center gap-1.5 flex-wrap">
                        <span class="font-bold text-xs font-mono text-neutral-900 dark:text-white truncate">
                          {{ item.version }}
                        </span>
                        <span 
                          v-if="item.tag"
                          class="px-1.5 py-0.2 rounded text-[10px] font-sans font-medium"
                          :class="item.tag.includes('推荐') || item.tag === 'LTS'
                            ? 'bg-emerald-500/10 text-emerald-600 dark:text-emerald-400 border border-emerald-500/20' 
                            : 'bg-indigo-500/10 text-indigo-600 dark:text-indigo-400 border border-indigo-500/20'"
                        >
                          {{ item.tag }}
                        </span>
                      </div>
                      <div class="text-[11px] text-neutral-400 truncate" :title="item.name">
                        {{ item.name }}
                      </div>
                    </div>

                    <!-- Action -->
                    <div class="flex-shrink-0">
                      <span v-if="item.installed" class="text-[11px] text-neutral-400 font-sans flex items-center gap-1">
                        <Check class="w-3 h-3 text-emerald-500" />
                        <span>已安装</span>
                      </span>
                      <button
                        v-else
                        @click="handleInstallVersion(installModal.category, item.version)"
                        :disabled="installModal.loading"
                        class="px-2.5 py-1 rounded-lg text-xs font-semibold bg-neutral-900 dark:bg-neutral-100 text-white dark:text-neutral-900 hover:bg-indigo-600 dark:hover:bg-indigo-400 dark:hover:text-white transition-colors cursor-pointer disabled:opacity-40"
                      >
                        <span v-if="installModal.installingVersion === item.version">安装中...</span>
                        <span v-else>安装</span>
                      </button>
                    </div>
                  </div>
                </div>
              </div>

              <!-- 2. Custom Version Input -->
              <div class="pt-3 border-t border-neutral-100 dark:border-neutral-800/80 space-y-2">
                <div class="text-xs font-semibold text-neutral-700 dark:text-neutral-300">
                  指定其他版本
                </div>
                <div class="flex items-center gap-2">
                  <input
                    v-model="installModal.customInput"
                    type="text"
                    :placeholder="installModal.category === 'nodejs' ? '如: 20.18.0 或 22.14.0' : installModal.category === 'python' ? '如: 3.10 或 3.12' : '如: nightly 或 beta'"
                    class="flex-1 px-3 py-1.5 text-xs rounded-xl bg-neutral-50 dark:bg-neutral-950 border border-neutral-200 dark:border-neutral-800 text-neutral-900 dark:text-white font-mono focus:outline-none focus:border-indigo-500"
                    :disabled="installModal.loading"
                    @keyup.enter="handleInstallVersion(installModal.category, installModal.customInput.trim())"
                  />
                  <button
                    @click="handleInstallVersion(installModal.category, installModal.customInput.trim())"
                    :disabled="!installModal.customInput.trim() || installModal.loading"
                    class="px-4 py-1.5 rounded-xl text-xs font-semibold bg-neutral-900 dark:bg-neutral-100 text-white dark:text-neutral-900 hover:bg-neutral-800 dark:hover:bg-neutral-200 disabled:opacity-40 transition-colors cursor-pointer"
                  >
                    {{ installModal.installingVersion === installModal.customInput.trim() ? '安装中...' : '下载安装' }}
                  </button>
                </div>
              </div>
            </template>
          </div>

          <!-- Modal Footer -->
          <div class="p-3 px-5 border-t border-neutral-200 dark:border-neutral-800 flex items-center justify-between text-xs text-neutral-400 bg-neutral-50/50 dark:bg-neutral-950/40">
            <span>下载耗时视网络状况约需 10~30 秒，完成后自动生效</span>
            <button 
              @click="installModal.visible = false"
              :disabled="installModal.loading"
              class="px-3.5 py-1.5 rounded-xl text-xs font-medium text-neutral-600 dark:text-neutral-300 hover:bg-neutral-200 dark:hover:bg-neutral-800 transition-colors cursor-pointer"
            >
              关闭
            </button>
          </div>
        </div>
      </div>
    </Teleport>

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
