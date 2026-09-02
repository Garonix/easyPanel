<script setup>
import { ref, computed, onMounted } from 'vue'
import { 
  Sparkles, 
  RefreshCw, 
  Trash2, 
  HardDrive, 
  Layers, 
  Database, 
  Box, 
  Cpu, 
  Terminal,
  Check,
  X
} from 'lucide-vue-next'
import { fetchDockerDiskUsage, pruneDockerSystem } from '../api/client'
import ConfirmModal from './ConfirmModal.vue'

const emit = defineEmits(['notify', 'refreshAll'])

const usage = ref(null)
const loading = ref(false)
const pruneOptions = ref({
  includeUnusedImages: false,
  includeVolumes: false
})
const pruneLog = ref('')

// Confirmation Modal State
const confirmModal = ref({
  visible: false,
  title: '',
  description: '',
  confirmText: '开始清理',
  type: 'danger',
  loading: false,
  details: [],
  action: null
})

function formatBytes(bytes) {
  if (!bytes || bytes === 0) return '0 B'
  const k = 1024
  const sizes = ['B', 'KB', 'MB', 'GB', 'TB']
  const i = Math.floor(Math.log(bytes) / Math.log(k))
  return (bytes / Math.pow(k, i)).toFixed(2) + ' ' + sizes[i]
}

async function loadDiskUsage() {
  loading.value = true
  try {
    const res = await fetchDockerDiskUsage()
    usage.value = res
  } catch (err) {
    emit('notify', { message: '获取存储分析失败: ' + err.message, type: 'error' })
  } finally {
    loading.value = false
  }
}

function promptPrune() {
  const allImages = pruneOptions.value.includeUnusedImages
  const volumes = pruneOptions.value.includeVolumes

  const details = [
    { label: '基础清理', value: '已停止容器、悬空镜像、构建缓存' }
  ]
  if (allImages) {
    details.push({ label: '扩展选项', value: '包含所有未被引用的具名镜像' })
  }
  if (volumes) {
    details.push({ label: '扩展选项', value: '包含所有未挂载的孤儿数据卷' })
  }

  confirmModal.value = {
    visible: true,
    title: '执行 Docker 存储瘦身？',
    description: '将根据所选策略释放本地冗余资源，正在运行的容器和挂载中的数据不受影响。',
    confirmText: '立即瘦身',
    type: (allImages || volumes) ? 'warning' : 'primary',
    loading: false,
    details,
    action: async () => {
      confirmModal.value.loading = true
      pruneLog.value = '>>> 开始执行 Docker 磁盘瘦身...\n'
      try {
        const res = await pruneDockerSystem(allImages, volumes)
        const reclaimed = res.result?.spaceReclaimed || 0
        
        pruneLog.value += `✓ 瘦身完成，共释放空间: ${formatBytes(reclaimed)}\n`
        if (res.result?.containersDeleted?.length) {
          pruneLog.value += `  - 删除停止容器: ${res.result.containersDeleted.length} 个\n`
        }
        if (res.result?.imagesDeleted) {
          pruneLog.value += `  - 清理镜像: ${res.result.imagesDeleted} 个\n`
        }
        if (res.result?.volumesDeleted) {
          pruneLog.value += `  - 清理孤儿数据卷: ${res.result.volumesDeleted} 个\n`
        }
        if (res.result?.networksDeleted) {
          pruneLog.value += `  - 清理未用网络: ${res.result.networksDeleted} 个\n`
        }

        emit('notify', { 
          message: `Docker 瘦身完成，释放 ${formatBytes(reclaimed)} 空间`, 
          type: 'success' 
        })
        confirmModal.value.visible = false
        await loadDiskUsage()
        emit('refreshAll')
      } catch (err) {
        pruneLog.value += `✗ 执行失败: ${err.message}\n`
        emit('notify', { message: '瘦身执行失败: ' + err.message, type: 'error' })
      } finally {
        confirmModal.value.loading = false
      }
    }
  }
}

onMounted(() => {
  loadDiskUsage()
})
</script>

<template>
  <div class="space-y-4 font-sans">
    
    <!-- Top Overview & Main Action -->
    <div class="card-base p-5 flex flex-col md:flex-row items-stretch md:items-center justify-between gap-6">
      
      <!-- Metrics Overview -->
      <div class="flex items-center gap-8">
        <div>
          <div class="text-xs text-neutral-500 dark:text-neutral-400 font-medium">总存储</div>
          <div class="text-2xl font-bold font-mono text-neutral-900 dark:text-white mt-1">
            {{ formatBytes(usage?.totalSize) }}
          </div>
        </div>

        <div class="h-8 w-px bg-neutral-200 dark:bg-neutral-800 hidden sm:block"></div>

        <div>
          <div class="text-xs text-neutral-500 dark:text-neutral-400 font-medium">可回收</div>
          <div class="text-2xl font-bold font-mono text-emerald-600 dark:text-emerald-400 mt-1">
            {{ formatBytes(usage?.totalReclaimable) }}
          </div>
        </div>
      </div>

      <!-- Actions -->
      <div class="flex items-center gap-2">
        <button
          @click="loadDiskUsage"
          :disabled="loading"
          class="flex items-center gap-1.5 px-3 py-2 rounded-xl text-xs font-medium bg-neutral-100 hover:bg-neutral-200 dark:bg-neutral-800 dark:hover:bg-neutral-700 text-neutral-700 dark:text-neutral-300 transition-colors btn-interaction disabled:opacity-50"
          title="刷新数据"
        >
          <RefreshCw class="w-3.5 h-3.5" :class="{ 'animate-spin': loading }" />
          <span>刷新</span>
        </button>

        <button
          @click="promptPrune"
          class="flex items-center gap-1.5 px-4 py-2 rounded-xl text-xs font-semibold bg-neutral-900 hover:bg-neutral-800 dark:bg-neutral-100 dark:hover:bg-white text-white dark:text-neutral-900 transition-all shadow-sm btn-interaction whitespace-nowrap"
        >
          <Sparkles class="w-3.5 h-3.5 text-amber-500" />
          <span>执行瘦身</span>
        </button>
      </div>

    </div>

    <!-- Main Content: Left 2x2 Assets Grid & Right 2x1 Strategy Card -->
    <div class="grid grid-cols-1 lg:grid-cols-12 gap-4 items-stretch">
      
      <!-- Left: 4-Resource Breakdown 2x2 Grid (cols: 7) -->
      <div class="lg:col-span-7 grid grid-cols-1 sm:grid-cols-2 gap-4 font-mono">
        
        <!-- Images Card -->
        <div class="card-base p-4 space-y-2 flex flex-col justify-between">
          <div class="flex items-center justify-between text-neutral-500 dark:text-neutral-400 text-xs font-sans font-medium">
            <span class="flex items-center gap-1.5">
              <Layers class="w-4 h-4 text-indigo-500" />
              <span>镜像</span>
            </span>
            <span>{{ usage?.imagesCount || 0 }} 个</span>
          </div>
          <div class="text-xl font-bold text-neutral-900 dark:text-white">
            {{ formatBytes(usage?.imagesTotalSize) }}
          </div>
          <div class="text-[11px] text-neutral-400 flex items-center justify-between pt-1 border-t border-neutral-100 dark:border-neutral-800/80 font-sans">
            <span>可回收:</span>
            <span class="text-emerald-500 font-semibold font-mono">{{ formatBytes(usage?.imagesReclaimable) }}</span>
          </div>
        </div>

        <!-- Volumes Card -->
        <div class="card-base p-4 space-y-2 flex flex-col justify-between">
          <div class="flex items-center justify-between text-neutral-500 dark:text-neutral-400 text-xs font-sans font-medium">
            <span class="flex items-center gap-1.5">
              <Database class="w-4 h-4 text-blue-500" />
              <span>数据卷</span>
            </span>
            <span>{{ usage?.volumesCount || 0 }} 个</span>
          </div>
          <div class="text-xl font-bold text-neutral-900 dark:text-white">
            {{ formatBytes(usage?.volumesTotalSize) }}
          </div>
          <div class="text-[11px] text-neutral-400 flex items-center justify-between pt-1 border-t border-neutral-100 dark:border-neutral-800/80 font-sans">
            <span>悬空:</span>
            <span class="text-emerald-500 font-semibold font-mono">{{ formatBytes(usage?.volumesReclaimable) }}</span>
          </div>
        </div>

        <!-- Containers Writable Layers -->
        <div class="card-base p-4 space-y-2 flex flex-col justify-between">
          <div class="flex items-center justify-between text-neutral-500 dark:text-neutral-400 text-xs font-sans font-medium">
            <span class="flex items-center gap-1.5">
              <Box class="w-4 h-4 text-amber-500" />
              <span>容器可写层</span>
            </span>
            <span>{{ usage?.containersCount || 0 }} 容器</span>
          </div>
          <div class="text-xl font-bold text-neutral-900 dark:text-white">
            {{ formatBytes(usage?.containersSize) }}
          </div>
          <div class="text-[11px] text-neutral-400 flex items-center justify-between pt-1 border-t border-neutral-100 dark:border-neutral-800/80 font-sans">
            <span>状态:</span>
            <span class="text-neutral-600 dark:text-neutral-300 font-mono">正常</span>
          </div>
        </div>

        <!-- Build Cache -->
        <div class="card-base p-4 space-y-2 flex flex-col justify-between">
          <div class="flex items-center justify-between text-neutral-500 dark:text-neutral-400 text-xs font-sans font-medium">
            <span class="flex items-center gap-1.5">
              <Cpu class="w-4 h-4 text-purple-500" />
              <span>构建缓存</span>
            </span>
            <span>{{ usage?.buildCacheCount || 0 }} 项</span>
          </div>
          <div class="text-xl font-bold text-neutral-900 dark:text-white">
            {{ formatBytes(usage?.buildCacheSize) }}
          </div>
          <div class="text-[11px] text-neutral-400 flex items-center justify-between pt-1 border-t border-neutral-100 dark:border-neutral-800/80 font-sans">
            <span>可回收:</span>
            <span class="text-emerald-500 font-semibold font-mono">{{ formatBytes(usage?.buildCacheSize) }}</span>
          </div>
        </div>

      </div>

      <!-- Right: Prune Strategy Options 2x1 (cols: 5) -->
      <div class="lg:col-span-5 card-base p-5 space-y-3 flex flex-col justify-between">
        <div class="flex items-center justify-between pb-2 border-b border-neutral-100 dark:border-neutral-800">
          <div class="text-xs font-bold text-neutral-900 dark:text-white">清理策略</div>
          <div class="text-[11px] text-neutral-400 font-mono">默认清理已停止容器</div>
        </div>

        <div class="grid grid-cols-1 gap-2.5 text-xs flex-1">
          
          <!-- Option 1 -->
          <label class="flex items-start gap-3 p-3 rounded-xl bg-neutral-50 dark:bg-neutral-950/60 border border-neutral-200/60 dark:border-neutral-800/80 cursor-pointer select-none hover:border-neutral-300 dark:hover:border-neutral-700 transition-colors">
            <input 
              v-model="pruneOptions.includeUnusedImages" 
              type="checkbox" 
              class="mt-0.5 rounded border-neutral-300 dark:border-neutral-700 text-neutral-900 dark:text-white focus:ring-0"
            />
            <div class="space-y-0.5">
              <div class="font-medium text-neutral-900 dark:text-white">清理未引用的具名镜像</div>
              <div class="text-[11px] text-neutral-500 dark:text-neutral-400">清理所有当前未被容器引用的镜像</div>
            </div>
          </label>

          <!-- Option 2 -->
          <label class="flex items-start gap-3 p-3 rounded-xl bg-neutral-50 dark:bg-neutral-950/60 border border-neutral-200/60 dark:border-neutral-800/80 cursor-pointer select-none hover:border-neutral-300 dark:hover:border-neutral-700 transition-colors">
            <input 
              v-model="pruneOptions.includeVolumes" 
              type="checkbox" 
              class="mt-0.5 rounded border-neutral-300 dark:border-neutral-700 text-neutral-900 dark:text-white focus:ring-0"
            />
            <div class="space-y-0.5">
              <div class="font-medium text-neutral-900 dark:text-white">清理悬空数据卷</div>
              <div class="text-[11px] text-neutral-500 dark:text-neutral-400">清理未被任何容器引用的匿名卷及残留</div>
            </div>
          </label>

        </div>
      </div>

    </div>

    <!-- Execution Terminal Log -->
    <div v-if="pruneLog" class="card-base p-4 bg-neutral-950 text-neutral-300 font-mono text-xs rounded-xl border border-neutral-800">
      <div class="flex items-center justify-between pb-2 mb-2 border-b border-neutral-800 text-neutral-400">
        <span class="flex items-center gap-1.5 font-bold">
          <Terminal class="w-3.5 h-3.5 text-neutral-400" />
          <span>日志</span>
        </span>
        <button @click="pruneLog = ''" class="hover:text-white text-[11px]">清空</button>
      </div>
      <pre class="whitespace-pre-wrap leading-relaxed max-h-48 overflow-y-auto">{{ pruneLog }}</pre>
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
