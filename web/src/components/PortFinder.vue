<script setup>
import { ref, watch, onMounted } from 'vue'
import { 
  Sparkles, 
  Copy, 
  Check, 
  AlertCircle,
  CheckCircle2,
  RefreshCw,
  X
} from 'lucide-vue-next'
import { findAvailablePort } from '../api/client'

const props = defineProps({
  visible: {
    type: Boolean,
    default: false
  }
})

const emit = defineEmits(['close', 'notify'])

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

watch(() => props.visible, (val) => {
  if (val && !result.value) {
    doFind()
  }
})

onMounted(() => {
  if (props.visible) {
    doFind()
  }
})
</script>

<template>
  <Teleport to="body">
    <Transition
      enter-active-class="transition duration-200 ease-out"
      enter-from-class="opacity-0 scale-95"
      enter-to-class="opacity-100 scale-100"
      leave-active-class="transition duration-150 ease-in"
      leave-from-class="opacity-100 scale-100"
      leave-to-class="opacity-0 scale-95"
    >
      <div 
        v-if="visible"
        class="fixed inset-0 z-50 bg-black/60 backdrop-blur-sm flex items-center justify-center p-4"
        @click.self="emit('close')"
      >
        <div class="bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 rounded-2xl shadow-2xl max-w-lg w-full p-6 space-y-4 animate-in fade-in zoom-in-95 duration-150">
          
          <!-- Header -->
          <div class="flex items-start justify-between gap-3">
            <div class="flex items-center gap-2.5">
              <div class="p-2 rounded-xl bg-amber-500/10 text-amber-600 dark:text-amber-400">
                <Sparkles class="w-5 h-5" />
              </div>
              <div>
                <h3 class="text-base font-bold text-neutral-900 dark:text-white">
                  可用端口探测推荐
                </h3>
                <p class="text-xs text-neutral-400 mt-0.5">
                  扫描指定端口区间，快速推荐空闲可用端口
                </p>
              </div>
            </div>
            <button 
              @click="emit('close')"
              class="p-1 rounded-lg text-neutral-400 hover:text-neutral-700 dark:hover:text-neutral-200 transition-colors"
            >
              <X class="w-4 h-4" />
            </button>
          </div>

          <!-- Range Inputs & Scan Action -->
          <div class="space-y-2 font-sans">
            <label class="text-xs font-semibold text-neutral-700 dark:text-neutral-300">探测端口区间</label>
            <div class="flex items-center gap-2">
              <div class="flex items-center flex-1 gap-2 p-1.5 rounded-xl bg-neutral-50 dark:bg-neutral-950 border border-neutral-200 dark:border-neutral-800 font-mono text-xs">
                <span class="text-neutral-400 pl-2">起始:</span>
                <input
                  v-model.number="startPort"
                  type="number"
                  min="1"
                  max="65535"
                  class="w-full px-2 py-1 rounded-lg bg-white dark:bg-neutral-900 text-neutral-900 dark:text-white text-center border border-neutral-200 dark:border-neutral-700 focus:outline-none focus:border-amber-500"
                />
                <span class="text-neutral-400">~</span>
                <span class="text-neutral-400">结束:</span>
                <input
                  v-model.number="endPort"
                  type="number"
                  min="1"
                  max="65535"
                  class="w-full px-2 py-1 rounded-lg bg-white dark:bg-neutral-900 text-neutral-900 dark:text-white text-center border border-neutral-200 dark:border-neutral-700 focus:outline-none focus:border-amber-500"
                />
              </div>
              <button
                @click="doFind"
                :disabled="loading"
                class="flex items-center gap-1.5 px-4 py-2.5 rounded-xl bg-neutral-900 hover:bg-neutral-800 dark:bg-neutral-100 dark:hover:bg-neutral-200 text-white dark:text-neutral-900 font-sans font-medium text-xs transition-all btn-interaction disabled:opacity-60 flex-shrink-0"
              >
                <RefreshCw class="w-3.5 h-3.5" :class="{ 'animate-spin': loading }" />
                <span>{{ loading ? '探测中...' : '探测' }}</span>
              </button>
            </div>

            <!-- Quick Presets -->
            <div class="flex items-center gap-2 flex-wrap text-[11px] font-mono pt-0.5">
              <span class="text-neutral-400">常用预设:</span>
              <button
                v-for="preset in [
                  { label: '8000~8100', start: 8000, end: 8100 },
                  { label: '9000~9100', start: 9000, end: 9100 },
                  { label: '3000~3100', start: 3000, end: 3100 },
                  { label: '5000~5100', start: 5000, end: 5100 }
                ]"
                :key="preset.label"
                @click="startPort = preset.start; endPort = preset.end; doFind()"
                class="px-2 py-0.5 rounded bg-neutral-100 dark:bg-neutral-800 text-neutral-600 dark:text-neutral-300 hover:bg-amber-500/10 hover:text-amber-600 transition-colors"
              >
                {{ preset.label }}
              </button>
            </div>
          </div>

          <!-- Result Box -->
          <div v-if="result" class="space-y-3 pt-1 font-sans">
            <!-- Recommended Port Card -->
            <div 
              v-if="result.recommendedPort > 0"
              class="p-3.5 rounded-xl bg-emerald-500/10 border border-emerald-500/30 text-emerald-700 dark:text-emerald-300 flex items-center justify-between"
            >
              <div class="flex items-center gap-3">
                <CheckCircle2 class="w-5 h-5 text-emerald-500 flex-shrink-0" />
                <div>
                  <div class="text-xs text-neutral-500 dark:text-neutral-400">推荐可用最小端口</div>
                  <div class="text-lg font-bold font-mono text-emerald-600 dark:text-emerald-400">
                    {{ result.recommendedPort }}
                  </div>
                </div>
              </div>
              <button
                @click="copyPort(result.recommendedPort)"
                class="flex items-center gap-1 px-3 py-1.5 rounded-lg bg-emerald-600 hover:bg-emerald-700 text-white text-xs font-medium transition-all shadow-sm shadow-emerald-600/30 btn-interaction"
              >
                <Check v-if="copied" class="w-3.5 h-3.5" />
                <Copy v-else class="w-3.5 h-3.5" />
                <span>{{ copied ? '已复制' : '复制端口' }}</span>
              </button>
            </div>

            <div v-else class="p-3 rounded-xl bg-rose-500/10 border border-rose-500/30 text-rose-600 dark:text-rose-400 flex items-center gap-2 text-xs font-medium">
              <AlertCircle class="w-4 h-4 flex-shrink-0" />
              <span>该范围内（{{ startPort }} ~ {{ endPort }}）端口均已被占用。</span>
            </div>

            <!-- Summary counters -->
            <div class="flex items-center justify-between px-1 text-xs font-mono text-neutral-500 dark:text-neutral-400">
              <span>扫描总数: <strong class="text-neutral-900 dark:text-white">{{ result.totalScanned }}</strong></span>
              <span>已占用: <strong class="text-rose-500">{{ result.totalOccupied }}</strong></span>
              <span>空闲可用: <strong class="text-emerald-500">{{ result.totalAvailable }}</strong></span>
            </div>

            <!-- Occupied list -->
            <div v-if="result.occupied && result.occupied.length > 0" class="space-y-1.5 pt-1">
              <div class="text-[11px] text-neutral-400">区间内已占用端口：</div>
              <div class="flex items-center gap-1.5 flex-wrap max-h-28 overflow-y-auto p-2 rounded-xl bg-neutral-50 dark:bg-neutral-950/70 border border-neutral-200/60 dark:border-neutral-800/80">
                <span
                  v-for="occ in result.occupied"
                  :key="occ.port"
                  class="inline-flex items-center gap-1 px-2 py-0.5 rounded text-[11px] font-mono bg-white dark:bg-neutral-800 text-neutral-700 dark:text-neutral-300 border border-neutral-200/60 dark:border-neutral-700"
                  :title="`PID ${occ.pid}: ${occ.processName}`"
                >
                  <span class="w-1.5 h-1.5 rounded-full bg-rose-500"></span>
                  <strong class="font-bold">{{ occ.port }}</strong>
                  <span v-if="occ.processName" class="text-[10px] text-neutral-400 max-w-[120px] truncate">· {{ occ.processName }}</span>
                </span>
              </div>
            </div>
          </div>

          <!-- Footer Close -->
          <div class="flex items-center justify-end pt-2 border-t border-neutral-100 dark:border-neutral-800/80 font-sans">
            <button
              @click="emit('close')"
              class="px-4 py-2 rounded-xl text-xs font-medium bg-neutral-100 hover:bg-neutral-200 dark:bg-neutral-800 dark:hover:bg-neutral-700 text-neutral-700 dark:text-neutral-300 transition-colors btn-interaction"
            >
              关闭
            </button>
          </div>

        </div>
      </div>
    </Transition>
  </Teleport>
</template>
