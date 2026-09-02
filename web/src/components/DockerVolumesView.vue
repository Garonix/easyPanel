<script setup>
import { ref, computed, onMounted } from 'vue'
import { 
  Database, 
  Search, 
  RefreshCw, 
  Trash2, 
  Sparkles, 
  Copy, 
  Check, 
  Folder, 
  X,
  Boxes,
  ArrowUpDown,
  ArrowUp,
  ArrowDown
} from 'lucide-vue-next'
import { fetchDockerVolumes, deleteDockerVolume, pruneDockerVolumes } from '../api/client'
import ConfirmModal from './ConfirmModal.vue'

const emit = defineEmits(['notify'])

const volumes = ref([])
const loading = ref(false)
const searchQuery = ref('')
const sortKey = ref('name')
const sortOrder = ref('asc')
const copiedName = ref(null)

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

const filteredVolumes = computed(() => {
  let list = [...volumes.value]
  const q = searchQuery.value.trim().toLowerCase()
  if (q) {
    list = list.filter(v => 
      v.name.toLowerCase().includes(q) ||
      (v.stackName && v.stackName.toLowerCase().includes(q)) ||
      (v.containers && v.containers.some(c => c.toLowerCase().includes(q))) ||
      (v.mountpoint && v.mountpoint.toLowerCase().includes(q))
    )
  }

  const key = sortKey.value
  const isAsc = sortOrder.value === 'asc'

  list.sort((a, b) => {
    if (key === 'status') {
      const scoreA = a.inUse ? 1 : 2
      const scoreB = b.inUse ? 1 : 2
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

const danglingCount = computed(() => volumes.value.filter(v => v.dangling).length)
const totalSizeMB = computed(() => volumes.value.reduce((sum, v) => sum + (v.sizeMb || 0), 0))

function toggleSort(key) {
  if (sortKey.value === key) {
    sortOrder.value = sortOrder.value === 'desc' ? 'asc' : 'desc'
  } else {
    sortKey.value = key
    sortOrder.value = 'asc'
  }
}

function formatBytes(bytes) {
  if (!bytes || bytes === 0) return '0 B'
  const k = 1024
  const sizes = ['B', 'KB', 'MB', 'GB', 'TB']
  const i = Math.floor(Math.log(bytes) / Math.log(k))
  return (bytes / Math.pow(k, i)).toFixed(2) + ' ' + sizes[i]
}

async function loadVolumes() {
  loading.value = true
  try {
    const res = await fetchDockerVolumes()
    volumes.value = res.volumes || []
  } catch (err) {
    emit('notify', { message: '获取数据卷失败: ' + err.message, type: 'error' })
  } finally {
    loading.value = false
  }
}

async function handleCopy(text, name) {
  try {
    await navigator.clipboard.writeText(text)
    copiedName.value = name
    setTimeout(() => {
      copiedName.value = null
    }, 2000)
    emit('notify', { message: '路径已复制到剪贴板', type: 'success' })
  } catch (e) {
    emit('notify', { message: '复制失败', type: 'error' })
  }
}

function promptDeleteVolume(vol) {
  confirmModal.value = {
    visible: true,
    title: vol.inUse ? '强制删除使用中的数据卷？' : '删除 Docker 数据卷？',
    description: vol.inUse 
      ? '该数据卷正挂载于运行中或停止的容器，强制删除可能导致容器数据永久丢失！'
      : '确定要删除该数据卷吗？存储在该卷中的数据将被永久清除。',
    confirmText: vol.inUse ? '强制删除' : '确认删除',
    type: 'danger',
    loading: false,
    details: [
      { label: '数据卷名称', value: vol.name },
      { label: '驱动类型', value: vol.driver || 'local' },
      { label: '所属项目', value: vol.stackName || '无' }
    ],
    action: async () => {
      confirmModal.value.loading = true
      try {
        await deleteDockerVolume(vol.name, vol.inUse)
        emit('notify', { message: `数据卷 ${vol.name} 已删除`, type: 'success' })
        confirmModal.value.visible = false
        loadVolumes()
      } catch (err) {
        emit('notify', { message: `删除失败: ${err.message}`, type: 'error' })
      } finally {
        confirmModal.value.loading = false
      }
    }
  }
}

function promptPruneVolumes() {
  confirmModal.value = {
    visible: true,
    title: '清理悬空数据卷？',
    description: '将清理所有未被任何容器引用的本地数据卷（Dangling Volumes），释放磁盘空间。',
    confirmText: '开始清理',
    type: 'warning',
    loading: false,
    details: [
      { label: '待清理悬空卷', value: `${danglingCount.value} 个` }
    ],
    action: async () => {
      confirmModal.value.loading = true
      try {
        const res = await pruneDockerVolumes()
        emit('notify', { 
          message: `${res.message} (释放 ${formatBytes(res.spaceReclaimed)})`, 
          type: 'success' 
        })
        confirmModal.value.visible = false
        loadVolumes()
      } catch (err) {
        emit('notify', { message: '清理失败: ' + err.message, type: 'error' })
      } finally {
        confirmModal.value.loading = false
      }
    }
  }
}

onMounted(() => {
  loadVolumes()
})
</script>

<template>
  <div class="space-y-4">
    
    <!-- Controls Header -->
    <div class="flex flex-col lg:flex-row items-stretch lg:items-center justify-between gap-3 bg-white dark:bg-neutral-900 p-4 rounded-xl border border-neutral-200 dark:border-neutral-800/80">
      
      <!-- Stats summary -->
      <div class="flex items-center gap-3">
        <div class="flex items-center gap-2">
          <Database class="w-4 h-4 text-neutral-500" />
          <span class="text-sm font-bold text-neutral-900 dark:text-white">Docker 数据卷</span>
        </div>
        <div class="flex items-center gap-1.5 px-2.5 py-1 rounded-lg bg-neutral-100 dark:bg-neutral-950 text-xs font-mono text-neutral-600 dark:text-neutral-400 border border-neutral-200/60 dark:border-neutral-800/60">
          <span>总卷数: <strong class="text-neutral-900 dark:text-white">{{ volumes.length }}</strong></span>
          <span v-if="totalSizeMB > 0" class="text-neutral-300 dark:text-neutral-700">|</span>
          <span v-if="totalSizeMB > 0">已估空间: <strong class="text-indigo-600 dark:text-indigo-400">{{ (totalSizeMB / 1024).toFixed(2) }} GB</strong></span>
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
          placeholder="搜索卷名、所属栈或容器..."
          class="w-full pl-9 pr-8 py-2 text-xs rounded-lg bg-neutral-100 dark:bg-neutral-950 border border-neutral-200 dark:border-neutral-800 focus:outline-none focus:ring-1 focus:ring-neutral-400 dark:focus:ring-neutral-600 text-neutral-900 dark:text-white placeholder-neutral-400 font-mono transition-all"
        />
        <button v-if="searchQuery" @click="searchQuery = ''" class="absolute right-3 top-1/2 -translate-y-1/2 text-neutral-400 hover:text-neutral-600 dark:hover:text-neutral-200 cursor-pointer">
          <X class="w-3.5 h-3.5" />
        </button>
      </div>

      <!-- Action Tools -->
      <div class="flex items-center gap-2 flex-wrap">
        <!-- Prune Dangling Volumes -->
        <button
          v-if="danglingCount > 0"
          @click="promptPruneVolumes"
          class="flex items-center gap-1.5 px-3 py-2 rounded-lg text-xs font-medium bg-amber-500/10 hover:bg-amber-500/20 text-amber-600 dark:text-amber-400 border border-amber-500/30 transition-colors btn-interaction whitespace-nowrap"
          title="一键清理所有未引用的悬空数据卷"
        >
          <Sparkles class="w-3.5 h-3.5" />
          <span>清理悬空 ({{ danglingCount }})</span>
        </button>

        <!-- Refresh Button -->
        <button
          @click="loadVolumes"
          :disabled="loading"
          class="flex items-center gap-1.5 px-3 py-2 rounded-lg text-xs font-medium bg-neutral-900 hover:bg-neutral-800 dark:bg-neutral-100 dark:hover:bg-neutral-200 text-white dark:text-neutral-900 transition-all btn-interaction disabled:opacity-60 whitespace-nowrap"
        >
          <RefreshCw class="w-3.5 h-3.5" :class="{ 'animate-spin': loading }" />
          <span>刷新</span>
        </button>
      </div>

    </div>

    <!-- Volumes Table -->
    <div class="card-base overflow-hidden">
      <div class="overflow-x-auto">
        <table class="w-full text-left text-xs">
          <thead class="bg-neutral-50 dark:bg-neutral-950/80 border-b border-neutral-200 dark:border-neutral-800 text-neutral-500 dark:text-neutral-400 font-medium select-none whitespace-nowrap">
            <tr>
              <th @click="toggleSort('name')" class="py-3 px-4 cursor-pointer hover:text-neutral-900 dark:hover:text-white transition-colors group">
                <div class="flex items-center gap-1">
                  <span>名称</span>
                  <ArrowUp v-if="sortKey === 'name' && sortOrder === 'asc'" class="w-3 h-3 text-indigo-500" />
                  <ArrowDown v-else-if="sortKey === 'name' && sortOrder === 'desc'" class="w-3 h-3 text-indigo-500" />
                  <ArrowUpDown v-else class="w-3 h-3 opacity-20 group-hover:opacity-60" />
                </div>
              </th>
              <th class="py-3 px-4 w-24">驱动</th>
              <th class="py-3 px-4 w-52">所属栈 / 容器</th>
              <th class="py-3 px-4">挂载路径</th>
              <th @click="toggleSort('status')" class="py-3 px-4 cursor-pointer hover:text-neutral-900 dark:hover:text-white transition-colors group w-28">
                <div class="flex items-center gap-1">
                  <span>状态</span>
                  <ArrowUp v-if="sortKey === 'status' && sortOrder === 'asc'" class="w-3 h-3 text-indigo-500" />
                  <ArrowDown v-else-if="sortKey === 'status' && sortOrder === 'desc'" class="w-3 h-3 text-indigo-500" />
                  <ArrowUpDown v-else class="w-3 h-3 opacity-20 group-hover:opacity-60" />
                </div>
              </th>
              <th class="py-3 px-4 text-right w-20">操作</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-neutral-100 dark:divide-neutral-800/60 font-mono">
            <tr 
              v-for="vol in filteredVolumes" 
              :key="vol.name"
              class="hover:bg-neutral-50/80 dark:hover:bg-neutral-800/30 transition-colors group"
            >
              <!-- Name -->
              <td class="py-3 px-4 font-sans font-bold text-neutral-900 dark:text-white truncate max-w-xs" :title="vol.name">
                <div class="flex items-center gap-2">
                  <Database class="w-3.5 h-3.5 text-indigo-500 flex-shrink-0" />
                  <span class="truncate">{{ vol.name }}</span>
                </div>
              </td>

              <!-- Driver -->
              <td class="py-3 px-4 text-neutral-500 dark:text-neutral-400 text-[11px]">
                {{ vol.driver || 'local' }}
              </td>

              <!-- Linked Stack / Containers -->
              <td class="py-3 px-4 font-sans">
                <!-- Case 1: In use with containers -->
                <div v-if="vol.containers?.length" class="flex items-center gap-1.5 flex-wrap">
                  <span v-if="vol.stackName" class="inline-flex items-center gap-1 px-1.5 py-0.5 rounded bg-indigo-500/10 text-indigo-600 dark:text-indigo-400 border border-indigo-500/20 text-[10px] font-bold">
                    <Boxes class="w-2.5 h-2.5" />
                    <span>{{ vol.stackName }}</span>
                  </span>
                  <span class="text-[11px] text-neutral-700 dark:text-neutral-300 font-mono">
                    {{ vol.containers.join(', ') }}
                  </span>
                </div>

                <!-- Case 2: No containers but has Compose project label -->
                <div v-else-if="vol.stackName" class="flex items-center gap-1.5">
                  <span class="inline-flex items-center gap-1 px-1.5 py-0.5 rounded bg-neutral-100 dark:bg-neutral-800 text-neutral-500 dark:text-neutral-400 border border-neutral-200 dark:border-neutral-700 text-[10px]">
                    <Boxes class="w-2.5 h-2.5 text-neutral-400" />
                    <span>{{ vol.stackName }} (未挂载)</span>
                  </span>
                </div>

                <!-- Case 3: Completely orphan/unreferenced -->
                <span v-else class="text-[11px] text-neutral-400 italic">无容器关联</span>
              </td>

              <!-- Mountpoint with Copy -->
              <td class="py-3 px-4 text-neutral-500 dark:text-neutral-400 text-[11px]">
                <div class="flex items-center gap-1.5">
                  <span class="truncate max-w-sm" :title="vol.mountpoint">{{ vol.mountpoint || '-' }}</span>
                  <button 
                    v-if="vol.mountpoint"
                    @click="handleCopy(vol.mountpoint, vol.name)"
                    class="opacity-0 group-hover:opacity-100 transition-opacity p-1 hover:bg-neutral-200 dark:hover:bg-neutral-800 rounded text-neutral-400 hover:text-neutral-700 dark:hover:text-neutral-200 flex-shrink-0"
                    title="复制完整路径"
                  >
                    <Check v-if="copiedName === vol.name" class="w-3 h-3 text-emerald-500" />
                    <Copy v-else class="w-3 h-3" />
                  </button>
                </div>
              </td>

              <!-- Status -->
              <td class="py-3 px-4 whitespace-nowrap">
                <span 
                  v-if="vol.inUse" 
                  class="inline-block px-1.5 py-0.5 rounded text-[10px] font-semibold bg-emerald-500/10 text-emerald-600 dark:text-emerald-400 border border-emerald-500/20"
                >
                  使用中
                </span>
                <span 
                  v-else 
                  class="inline-block px-1.5 py-0.5 rounded text-[10px] font-semibold bg-amber-500/10 text-amber-600 dark:text-amber-400 border border-amber-500/20"
                >
                  悬空卷
                </span>
              </td>

              <!-- Actions -->
              <td class="py-3 px-4 text-right whitespace-nowrap font-sans">
                <button
                  @click="promptDeleteVolume(vol)"
                  class="p-1.5 rounded hover:bg-rose-50 dark:hover:bg-rose-950/50 text-neutral-400 hover:text-rose-600 dark:hover:text-rose-400 transition-colors"
                  :title="vol.inUse ? '强制删除数据卷' : '删除数据卷'"
                >
                  <Trash2 class="w-3.5 h-3.5" />
                </button>
              </td>
            </tr>

            <tr v-if="filteredVolumes.length === 0">
              <td colspan="6" class="py-12 text-center text-neutral-400 font-sans">
                <div class="flex flex-col items-center justify-center gap-2">
                  <Database class="w-8 h-8 text-neutral-300 dark:text-neutral-700" />
                  <p>{{ searchQuery ? '未搜索到匹配的数据卷' : '暂无数据卷' }}</p>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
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
