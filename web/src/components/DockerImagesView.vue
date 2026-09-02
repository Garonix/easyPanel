<script setup>
import { ref, computed, onMounted } from 'vue'
import { 
  Layers, 
  Search, 
  RefreshCw, 
  Trash2, 
  Download, 
  Sparkles, 
  Copy, 
  Check, 
  ArrowUpDown, 
  ArrowUp, 
  ArrowDown, 
  X
} from 'lucide-vue-next'
import { fetchDockerImages, deleteDockerImage, pullDockerImage, pruneDockerImages } from '../api/client'
import ConfirmModal from './ConfirmModal.vue'

const emit = defineEmits(['notify'])

const images = ref([])
const loading = ref(false)
const searchQuery = ref('')
const sortKey = ref('size')
const sortOrder = ref('desc')

// Pull Modal
const showPullModal = ref(false)
const pullImageName = ref('')
const pullLoading = ref(false)
const pullOutput = ref('')

// Confirmation Modal State
const confirmModal = ref({
  visible: false,
  title: '',
  description: '',
  confirmText: '确认',
  type: 'danger',
  loading: false,
  details: [],
  action: null
})

// Copied tooltip key
const copiedId = ref(null)

const filteredImages = computed(() => {
  let list = [...images.value]
  const q = searchQuery.value.trim().toLowerCase()
  if (q) {
    list = list.filter(img => 
      img.primaryTag.toLowerCase().includes(q) ||
      img.shortId.toLowerCase().includes(q) ||
      (img.repoTags && img.repoTags.some(t => t.toLowerCase().includes(q)))
    )
  }

  const key = sortKey.value
  const isAsc = sortOrder.value === 'asc'

  list.sort((a, b) => {
    if (key === 'status') {
      const getStatusScore = (item) => {
        if (item.inUse) return 1
        if (item.dangling) return 2
        return 3
      }
      const scoreA = getStatusScore(a)
      const scoreB = getStatusScore(b)
      return isAsc ? scoreA - scoreB : scoreB - scoreA
    }

    let valA = a[key]
    let valB = b[key]
    if (typeof valA === 'string') {
      return isAsc ? valA.localeCompare(valB) : valB.localeCompare(valA)
    }
    return isAsc ? (valA || 0) - (valB || 0) : (valB || 0) - (valA || 0)
  })

  return list
})

const danglingCount = computed(() => images.value.filter(i => i.dangling).length)
const totalSizeMB = computed(() => images.value.reduce((sum, i) => sum + (i.sizeMb || 0), 0))

function toggleSort(key) {
  if (sortKey.value === key) {
    sortOrder.value = sortOrder.value === 'desc' ? 'asc' : 'desc'
  } else {
    sortKey.value = key
    sortOrder.value = (key === 'size' || key === 'created') ? 'desc' : 'asc'
  }
}

function formatBytes(bytes) {
  if (!bytes || bytes === 0) return '0 B'
  const k = 1024
  const sizes = ['B', 'KB', 'MB', 'GB', 'TB']
  const i = Math.floor(Math.log(bytes) / Math.log(k))
  return (bytes / Math.pow(k, i)).toFixed(2) + ' ' + sizes[i]
}

function formatTime(timestamp) {
  if (!timestamp) return '-'
  const date = new Date(timestamp * 1000)
  return date.toLocaleDateString() + ' ' + date.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
}

async function loadImages() {
  loading.value = true
  try {
    const res = await fetchDockerImages()
    images.value = res.images || []
  } catch (err) {
    emit('notify', { message: '获取镜像列表失败: ' + err.message, type: 'error' })
  } finally {
    loading.value = false
  }
}

async function handleCopy(text, id) {
  try {
    await navigator.clipboard.writeText(text)
    copiedId.value = id
    setTimeout(() => {
      copiedId.value = null
    }, 2000)
    emit('notify', { message: '已复制到剪贴板', type: 'success' })
  } catch (e) {
    emit('notify', { message: '复制失败', type: 'error' })
  }
}

function promptDeleteImage(img) {
  confirmModal.value = {
    visible: true,
    title: img.inUse ? '强制删除使用中的镜像？' : '删除 Docker 镜像？',
    description: img.inUse 
      ? `该镜像正在被运行中或停止的容器使用，强制删除可能影响容器运行。` 
      : `确定要从本地移除该镜像吗？`,
    confirmText: img.inUse ? '强制删除' : '确认删除',
    type: img.inUse ? 'warning' : 'danger',
    loading: false,
    details: [
      { label: '镜像标签', value: img.primaryTag },
      { label: 'Image ID', value: img.shortId },
      { label: '占用空间', value: formatBytes(img.size) }
    ],
    action: async () => {
      confirmModal.value.loading = true
      try {
        await deleteDockerImage(img.id, img.inUse)
        emit('notify', { message: `镜像 ${img.primaryTag} 已删除`, type: 'success' })
        confirmModal.value.visible = false
        loadImages()
      } catch (err) {
        emit('notify', { message: `删除镜像失败: ${err.message}`, type: 'error' })
      } finally {
        confirmModal.value.loading = false
      }
    }
  }
}

function promptPrune(all = false) {
  confirmModal.value = {
    visible: true,
    title: all ? '清理所有未使用镜像？' : '清理悬空镜像？',
    description: all 
      ? '将清理所有未被任何容器引用的历史镜像，释放本地存储空间。' 
      : '将清理所有没有标签的悬空镜像 (<none>:<none>)。',
    confirmText: '开始清理',
    type: 'warning',
    loading: false,
    details: all ? [] : [
      { label: '待清理数量', value: `${danglingCount.value} 个悬空镜像` }
    ],
    action: async () => {
      confirmModal.value.loading = true
      try {
        const res = await pruneDockerImages(all)
        emit('notify', { 
          message: `${res.message} (释放 ${formatBytes(res.spaceReclaimed)})`, 
          type: 'success' 
        })
        confirmModal.value.visible = false
        loadImages()
      } catch (err) {
        emit('notify', { message: '清理失败: ' + err.message, type: 'error' })
      } finally {
        confirmModal.value.loading = false
      }
    }
  }
}

async function handlePullImage() {
  const name = pullImageName.value.trim()
  if (!name) {
    emit('notify', { message: '请输入要拉取的镜像名称', type: 'warning' })
    return
  }

  pullLoading.value = true
  pullOutput.value = `正在拉取镜像 ${name}...\n`
  try {
    const res = await pullDockerImage(name)
    pullOutput.value += res.output || ''
    emit('notify', { message: `镜像 ${name} 拉取成功`, type: 'success' })
    pullImageName.value = ''
    loadImages()
  } catch (err) {
    pullOutput.value += `\n拉取失败: ${err.message}`
    emit('notify', { message: `拉取失败: ${err.message}`, type: 'error' })
  } finally {
    pullLoading.value = false
  }
}

onMounted(() => {
  loadImages()
})
</script>

<template>
  <div class="space-y-4">
    
    <!-- Controls Header -->
    <div class="flex flex-col lg:flex-row items-stretch lg:items-center justify-between gap-3 bg-white dark:bg-neutral-900 p-4 rounded-xl border border-neutral-200 dark:border-neutral-800/80">
      
      <!-- Stats summary -->
      <div class="flex items-center gap-3">
        <div class="flex items-center gap-2">
          <Layers class="w-4 h-4 text-neutral-500" />
          <span class="text-sm font-bold text-neutral-900 dark:text-white">镜像</span>
        </div>
        <div class="flex items-center gap-1.5 px-2.5 py-1 rounded-lg bg-neutral-100 dark:bg-neutral-950 text-xs font-mono text-neutral-600 dark:text-neutral-400 border border-neutral-200/60 dark:border-neutral-800/60">
          <span>总计: <strong class="text-neutral-900 dark:text-white">{{ images.length }}</strong></span>
          <span class="text-neutral-300 dark:text-neutral-700">|</span>
          <span>占用: <strong class="text-indigo-600 dark:text-indigo-400">{{ (totalSizeMB / 1024).toFixed(2) }} GB</strong></span>
          <span v-if="danglingCount > 0" class="text-neutral-300 dark:text-neutral-700">|</span>
          <span v-if="danglingCount > 0">悬空: <strong class="text-amber-500">{{ danglingCount }}</strong></span>
        </div>
      </div>

      <!-- Search Input -->
      <div class="relative flex-1 max-w-xs">
        <Search class="w-4 h-4 absolute left-3 top-1/2 -translate-y-1/2 text-neutral-400" />
        <input
          v-model="searchQuery"
          type="text"
          placeholder="搜索镜像..."
          class="w-full pl-9 pr-8 py-2 text-xs rounded-lg bg-neutral-100 dark:bg-neutral-950 border border-neutral-200 dark:border-neutral-800 focus:outline-none focus:ring-1 focus:ring-neutral-400 dark:focus:ring-neutral-600 text-neutral-900 dark:text-white placeholder-neutral-400 font-mono transition-all"
        />
        <button v-if="searchQuery" @click="searchQuery = ''" class="absolute right-3 top-1/2 -translate-y-1/2 text-neutral-400 hover:text-neutral-600 dark:hover:text-neutral-200 cursor-pointer">
          <X class="w-3.5 h-3.5" />
        </button>
      </div>

      <!-- Action Tools -->
      <div class="flex items-center gap-2 flex-wrap">
        <!-- Pull Image Button -->
        <button
          @click="showPullModal = true"
          class="flex items-center gap-1.5 px-3 py-2 rounded-lg text-xs font-medium bg-indigo-500/10 hover:bg-indigo-500/20 text-indigo-600 dark:text-indigo-400 border border-indigo-500/30 transition-colors btn-interaction whitespace-nowrap cursor-pointer"
        >
          <Download class="w-3.5 h-3.5" />
          <span>拉取</span>
        </button>

        <!-- Prune Dangling Images -->
        <button
          v-if="danglingCount > 0"
          @click="promptPrune(false)"
          class="flex items-center gap-1.5 px-3 py-2 rounded-lg text-xs font-medium bg-amber-500/10 hover:bg-amber-500/20 text-amber-600 dark:text-amber-400 border border-amber-500/30 transition-colors btn-interaction whitespace-nowrap cursor-pointer"
          title="一键清理所有没有标签的悬空镜像"
        >
          <Sparkles class="w-3.5 h-3.5" />
          <span>清理悬空 ({{ danglingCount }})</span>
        </button>

        <!-- Refresh Button -->
        <button
          @click="loadImages"
          :disabled="loading"
          class="flex items-center gap-1.5 px-3 py-2 rounded-lg text-xs font-medium bg-neutral-900 hover:bg-neutral-800 dark:bg-neutral-100 dark:hover:bg-neutral-200 text-white dark:text-neutral-900 transition-all btn-interaction disabled:opacity-60 whitespace-nowrap"
        >
          <RefreshCw class="w-3.5 h-3.5" :class="{ 'animate-spin': loading }" />
          <span>刷新</span>
        </button>
      </div>

    </div>

    <!-- Images Table -->
    <div class="card-base overflow-hidden">
      <div class="overflow-x-auto">
        <table class="w-full text-left text-xs">
          <thead class="bg-neutral-50 dark:bg-neutral-950/80 border-b border-neutral-200 dark:border-neutral-800 text-neutral-500 dark:text-neutral-400 font-medium select-none whitespace-nowrap">
            <tr>
              <th @click="toggleSort('primaryTag')" class="py-3 px-4 cursor-pointer hover:text-neutral-900 dark:hover:text-white transition-colors group">
                <div class="flex items-center gap-1">
                  <span>镜像仓库 : 标签</span>
                  <ArrowUp v-if="sortKey === 'primaryTag' && sortOrder === 'asc'" class="w-3 h-3 text-indigo-500" />
                  <ArrowDown v-else-if="sortKey === 'primaryTag' && sortOrder === 'desc'" class="w-3 h-3 text-indigo-500" />
                  <ArrowUpDown v-else class="w-3 h-3 opacity-20 group-hover:opacity-60" />
                </div>
              </th>
              <th class="py-3 px-4 w-32">Image ID</th>
              <th @click="toggleSort('size')" class="py-3 px-4 cursor-pointer hover:text-neutral-900 dark:hover:text-white transition-colors group w-32">
                <div class="flex items-center gap-1">
                  <span>大小</span>
                  <ArrowUp v-if="sortKey === 'size' && sortOrder === 'asc'" class="w-3 h-3 text-indigo-500" />
                  <ArrowDown v-else-if="sortKey === 'size' && sortOrder === 'desc'" class="w-3 h-3 text-indigo-500" />
                  <ArrowUpDown v-else class="w-3 h-3 opacity-20 group-hover:opacity-60" />
                </div>
              </th>
              <th @click="toggleSort('created')" class="py-3 px-4 cursor-pointer hover:text-neutral-900 dark:hover:text-white transition-colors group w-44">
                <div class="flex items-center gap-1">
                  <span>创建时间</span>
                  <ArrowUp v-if="sortKey === 'created' && sortOrder === 'asc'" class="w-3 h-3 text-indigo-500" />
                  <ArrowDown v-else-if="sortKey === 'created' && sortOrder === 'desc'" class="w-3 h-3 text-indigo-500" />
                  <ArrowUpDown v-else class="w-3 h-3 opacity-20 group-hover:opacity-60" />
                </div>
              </th>
              <th @click="toggleSort('status')" class="py-3 px-4 cursor-pointer hover:text-neutral-900 dark:hover:text-white transition-colors group w-28">
                <div class="flex items-center gap-1">
                  <span>状态</span>
                  <ArrowUp v-if="sortKey === 'status' && sortOrder === 'asc'" class="w-3 h-3 text-indigo-500" />
                  <ArrowDown v-else-if="sortKey === 'status' && sortOrder === 'desc'" class="w-3 h-3 text-indigo-500" />
                  <ArrowUpDown v-else class="w-3 h-3 opacity-20 group-hover:opacity-60" />
                </div>
              </th>
              <th class="py-3 px-4 text-right w-24">操作</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-neutral-100 dark:divide-neutral-800/60 font-mono">
            <tr 
              v-for="img in filteredImages" 
              :key="img.id"
              class="hover:bg-neutral-50/80 dark:hover:bg-neutral-800/30 transition-colors group"
            >
              <!-- Primary Tag -->
              <td class="py-3 px-4 font-sans">
                <div class="flex items-center gap-2">
                  <span 
                    class="font-semibold text-neutral-900 dark:text-white truncate max-w-md"
                    :class="{ 'text-neutral-400 italic font-normal': img.dangling }"
                  >
                    {{ img.primaryTag }}
                  </span>
                  <button 
                    @click="handleCopy(img.primaryTag, img.id)"
                    class="opacity-0 group-hover:opacity-100 transition-opacity p-1 hover:bg-neutral-200 dark:hover:bg-neutral-800 rounded text-neutral-400 hover:text-neutral-700 dark:hover:text-neutral-200"
                    title="复制镜像名"
                  >
                    <Check v-if="copiedId === img.id" class="w-3 h-3 text-emerald-500" />
                    <Copy v-else class="w-3 h-3" />
                  </button>
                </div>
              </td>

              <!-- Short ID -->
              <td class="py-3 px-4 text-neutral-500 dark:text-neutral-400 font-mono text-[11px]">
                {{ img.shortId }}
              </td>

              <!-- Size -->
              <td class="py-3 px-4 font-semibold text-indigo-600 dark:text-indigo-400 whitespace-nowrap">
                {{ formatBytes(img.size) }}
              </td>

              <!-- Created -->
              <td class="py-3 px-4 text-neutral-500 dark:text-neutral-400 font-sans text-[11px] whitespace-nowrap">
                {{ formatTime(img.created) }}
              </td>

              <!-- Status -->
              <td class="py-3 px-4 whitespace-nowrap">
                <span 
                  v-if="img.inUse" 
                  class="inline-block px-1.5 py-0.5 rounded text-[10px] font-semibold bg-emerald-500/10 text-emerald-600 dark:text-emerald-400 border border-emerald-500/20"
                >
                  使用中
                </span>
                <span 
                  v-else-if="img.dangling" 
                  class="inline-block px-1.5 py-0.5 rounded text-[10px] font-semibold bg-amber-500/10 text-amber-600 dark:text-amber-400 border border-amber-500/20"
                >
                  悬空无标签
                </span>
                <span 
                  v-else 
                  class="inline-block px-1.5 py-0.5 rounded text-[10px] font-medium bg-neutral-100 dark:bg-neutral-800 text-neutral-500 dark:text-neutral-400 border border-neutral-200 dark:border-neutral-700"
                >
                  未引用
                </span>
              </td>

              <!-- Actions -->
              <td class="py-3 px-4 text-right whitespace-nowrap font-sans">
                <button
                  @click="promptDeleteImage(img)"
                  class="p-1.5 rounded hover:bg-rose-50 dark:hover:bg-rose-950/50 text-neutral-400 hover:text-rose-600 dark:hover:text-rose-400 transition-colors"
                  :title="img.inUse ? '强制删除镜像（容器使用中）' : '删除镜像'"
                >
                  <Trash2 class="w-3.5 h-3.5" />
                </button>
              </td>
            </tr>

            <tr v-if="filteredImages.length === 0">
              <td colspan="6" class="py-12 text-center text-neutral-400 font-sans">
                <div class="flex flex-col items-center justify-center gap-2">
                  <Layers class="w-8 h-8 text-neutral-300 dark:text-neutral-700" />
                  <p>{{ searchQuery ? '未搜索到匹配的镜像' : '暂无镜像数据' }}</p>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <!-- Pull Image Modal -->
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
          v-if="showPullModal" 
          class="fixed inset-0 z-50 flex items-center justify-center bg-black/15 dark:bg-black/35 backdrop-blur-md p-4 transition-all"
          @click.self="!pullLoading && (showPullModal = false)"
        >
          <div class="bg-white dark:bg-neutral-900 border border-neutral-200/80 dark:border-neutral-800 rounded-2xl shadow-2xl w-full max-w-lg overflow-hidden font-sans animate-in fade-in zoom-in-95 duration-200">
            <div class="flex items-center justify-between p-4 border-b border-neutral-200 dark:border-neutral-800">
              <div class="flex items-center gap-2">
                <Download class="w-4 h-4 text-indigo-500" />
                <h3 class="font-bold text-sm text-neutral-900 dark:text-white">拉取 Docker 镜像</h3>
              </div>
              <button @click="showPullModal = false" class="text-neutral-400 hover:text-neutral-600 dark:hover:text-neutral-200">
                <X class="w-4 h-4" />
              </button>
            </div>

            <div class="p-4 space-y-4">
              <div>
                <label class="block text-xs font-medium text-neutral-700 dark:text-neutral-300 mb-1.5">
                  镜像名称与标签 (如 nginx:latest, redis:alpine, postgres:15)
                </label>
                <input
                  v-model="pullImageName"
                  type="text"
                  placeholder="例如: nginx:alpine"
                  class="w-full px-3 py-2 text-xs rounded-lg bg-neutral-100 dark:bg-neutral-950 border border-neutral-200 dark:border-neutral-800 focus:outline-none focus:ring-1 focus:ring-indigo-500 text-neutral-900 dark:text-white font-mono"
                  @keydown.enter="handlePullImage"
                />
              </div>

              <div v-if="pullOutput" class="p-3 rounded-lg bg-neutral-950 text-neutral-300 font-mono text-[11px] max-h-48 overflow-y-auto whitespace-pre-wrap leading-relaxed">
                {{ pullOutput }}
              </div>
            </div>

            <div class="flex items-center justify-end gap-2 p-4 bg-neutral-50 dark:bg-neutral-950 border-t border-neutral-200 dark:border-neutral-800">
              <button
                @click="showPullModal = false"
                class="px-3.5 py-1.5 rounded-lg text-xs font-medium bg-neutral-200 dark:bg-neutral-800 text-neutral-700 dark:text-neutral-300 hover:bg-neutral-300 dark:hover:bg-neutral-700 transition-colors"
              >
                关闭
              </button>
              <button
                @click="handlePullImage"
                :disabled="pullLoading || !pullImageName.trim()"
                class="flex items-center gap-1.5 px-4 py-1.5 rounded-lg text-xs font-medium bg-indigo-600 hover:bg-indigo-500 text-white transition-all disabled:opacity-50 btn-interaction"
              >
                <RefreshCw v-if="pullLoading" class="w-3.5 h-3.5 animate-spin" />
                <Download v-else class="w-3.5 h-3.5" />
                <span>{{ pullLoading ? '正在拉取...' : '开始拉取' }}</span>
              </button>
            </div>
          </div>
        </div>
      </Transition>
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
