<script setup>
import { ref, onMounted } from 'vue'
import { 
  Compass, 
  Sparkles, 
  Copy, 
  Check, 
  Search, 
  AlertCircle,
  CheckCircle2,
  RefreshCw
} from 'lucide-vue-next'
import { findAvailablePort } from '../api/client'

const emit = defineEmits(['notify'])

const startPort = ref(9000)
const endPort = ref(9100)
const result = ref(null)
const loading = ref(false)
const copied = ref(false)

async function doFind() {
  loading.value = true
  try {
    const res = await findAvailablePort(startPort.value, endPort.value)
    result.value = res
  } catch (err) {
    emit('notify', { message: '探测端口失败: ' + err.message, type: 'error' })
  } finally {
    loading.value = false
  }
}

async function copyPort(port) {
  try {
    await navigator.clipboard.writeText(String(port))
    copied.value = true
    emit('notify', { message: `已复制端口 ${port} 到剪贴板`, type: 'success' })
    setTimeout(() => copied.value = false, 2000)
  } catch (e) {
    emit('notify', { message: '复制失败', type: 'error' })
  }
}

onMounted(() => {
  doFind()
})
</script>

<template>
  <div class="card-base p-4 bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800/80">
    <div class="flex flex-col lg:flex-row items-stretch lg:items-center justify-between gap-4">
      
      <!-- Left: Title & Range Controls -->
      <div class="flex flex-wrap items-center gap-3">
        <div class="flex items-center gap-2 text-sm font-bold text-neutral-900 dark:text-white">
          <Sparkles class="w-4 h-4 text-amber-500" />
          <span>可用端口探测推荐</span>
        </div>

        <div class="flex items-center gap-1.5 bg-neutral-100 dark:bg-neutral-950 p-1 rounded-lg border border-neutral-200/60 dark:border-neutral-800/60 text-xs font-mono">
          <span class="text-neutral-400 pl-1.5">范围:</span>
          <input
            v-model.number="startPort"
            type="number"
            min="1"
            max="65535"
            class="w-16 px-1.5 py-0.5 rounded bg-white dark:bg-neutral-800 text-neutral-900 dark:text-white text-center border border-neutral-200 dark:border-neutral-700 focus:outline-none"
          />
          <span class="text-neutral-400">~</span>
          <input
            v-model.number="endPort"
            type="number"
            min="1"
            max="65535"
            class="w-16 px-1.5 py-0.5 rounded bg-white dark:bg-neutral-800 text-neutral-900 dark:text-white text-center border border-neutral-200 dark:border-neutral-700 focus:outline-none"
          />
          <button
            @click="doFind"
            :disabled="loading"
            class="ml-1 px-2.5 py-1 rounded bg-neutral-900 hover:bg-neutral-800 dark:bg-neutral-100 dark:hover:bg-neutral-200 text-white dark:text-neutral-900 font-sans font-medium text-xs transition-all btn-interaction disabled:opacity-60 flex items-center gap-1"
          >
            <RefreshCw class="w-3 h-3" :class="{ 'animate-spin': loading }" />
            <span>探测</span>
          </button>
        </div>
      </div>

      <!-- Right: Recommendation Highlight -->
      <div v-if="result" class="flex items-center gap-3">
        <div 
          v-if="result.recommendedPort > 0"
          class="flex items-center gap-2.5 px-3 py-1.5 rounded-lg bg-emerald-500/10 border border-emerald-500/30 text-emerald-700 dark:text-emerald-300"
        >
          <CheckCircle2 class="w-4 h-4 text-emerald-500 flex-shrink-0" />
          <div class="text-xs">
            <span class="text-neutral-500 dark:text-neutral-400">推荐可用最小端口: </span>
            <strong class="font-mono text-sm font-bold text-emerald-600 dark:text-emerald-400">:{{ result.recommendedPort }}</strong>
          </div>
          <button
            @click="copyPort(result.recommendedPort)"
            class="p-1 rounded hover:bg-emerald-500/20 text-emerald-600 dark:text-emerald-300 transition-colors btn-interaction"
            title="一键复制端口"
          >
            <Check v-if="copied" class="w-3.5 h-3.5" />
            <Copy v-else class="w-3.5 h-3.5" />
          </button>
        </div>

        <div v-else class="flex items-center gap-1.5 text-xs text-rose-500 font-medium">
          <AlertCircle class="w-4 h-4" />
          <span>该范围内端口均已被占用！</span>
        </div>

        <div class="hidden xl:flex items-center gap-2 text-[11px] font-mono text-neutral-400">
          <span>已占: <strong class="text-neutral-700 dark:text-neutral-300">{{ result.totalOccupied }}</strong></span>
          <span>空闲: <strong class="text-emerald-500">{{ result.totalAvailable }}</strong></span>
        </div>
      </div>

    </div>

    <!-- Occupied Ports Details (Mini ribbon) -->
    <div v-if="result?.occupied && result.occupied.length > 0" class="mt-3 pt-3 border-t border-neutral-100 dark:border-neutral-800/60 flex items-center gap-2 overflow-x-auto text-xs">
      <span class="text-[11px] text-neutral-400 font-mono flex-shrink-0">该区间已占用端口:</span>
      <div class="flex items-center gap-1.5 flex-wrap">
        <span
          v-for="occ in result.occupied"
          :key="occ.port"
          class="inline-flex items-center gap-1 px-2 py-0.5 rounded text-[11px] font-mono bg-neutral-100 dark:bg-neutral-800 text-neutral-700 dark:text-neutral-300 border border-neutral-200/60 dark:border-neutral-700"
          :title="`PID ${occ.pid}: ${occ.processName}`"
        >
          <span class="w-1.5 h-1.5 rounded-full bg-rose-500"></span>
          <strong class="font-bold">:{{ occ.port }}</strong>
          <span v-if="occ.processName" class="text-[10px] text-neutral-400 max-w-[100px] truncate">({{ occ.processName }})</span>
        </span>
      </div>
    </div>
  </div>
</template>
