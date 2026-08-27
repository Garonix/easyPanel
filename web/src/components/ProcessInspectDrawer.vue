<script setup>
import { ref, watch } from 'vue'
import { 
  X, 
  Layers, 
  Cpu, 
  Network, 
  Terminal, 
  Copy, 
  Check, 
  Folder, 
  FileCode, 
  User, 
  Clock, 
  AlertTriangle,
  Radio,
  ExternalLink
} from 'lucide-vue-next'
import { fetchProcessInspect, killProcess, formatBytes, formatUptime } from '../api/client'

const props = defineProps({
  pid: {
    type: Number,
    default: null
  },
  isOpen: {
    type: Boolean,
    default: false
  }
})

const emit = defineEmits(['close', 'notify', 'killed', 'jumpToPort'])

const process = ref(null)
const loading = ref(false)
const copied = ref(false)
const isKilling = ref(false)

async function loadDetail() {
  if (!props.pid) return
  loading.value = true
  try {
    const res = await fetchProcessInspect(props.pid)
    process.value = res
  } catch (err) {
    emit('notify', { message: '获取进程详情失败: ' + err.message, type: 'error' })
  } finally {
    loading.value = false
  }
}

async function copyCmdline() {
  if (!process.value?.cmdline) return
  try {
    await navigator.clipboard.writeText(process.value.cmdline)
    copied.value = true
    emit('notify', { message: '已复制启动命令', type: 'success' })
    setTimeout(() => copied.value = false, 2000)
  } catch (e) {
    emit('notify', { message: '复制失败', type: 'error' })
  }
}

async function handleKill(force = false) {
  if (!props.pid) return
  isKilling.value = true
  try {
    await killProcess(props.pid, force)
    emit('notify', { 
      message: `已成功${force ? '强制强杀' : '终止'}进程 (PID ${props.pid})`, 
      type: 'success' 
    })
    emit('killed', props.pid)
    emit('close')
  } catch (err) {
    emit('notify', { message: '操作失败: ' + err.message, type: 'error' })
  } finally {
    isKilling.value = false
  }
}

watch(() => props.isOpen, (val) => {
  if (val && props.pid) {
    loadDetail()
  } else {
    process.value = null
  }
})

watch(() => props.pid, (val) => {
  if (props.isOpen && val) {
    loadDetail()
  }
})
</script>

<template>
  <div>
    <!-- Backdrop -->
    <Transition
      enter-active-class="transition-opacity ease-linear duration-200"
      enter-from-class="opacity-0"
      enter-to-class="opacity-100"
      leave-active-class="transition-opacity ease-linear duration-150"
      leave-from-class="opacity-100"
      leave-to-class="opacity-0"
    >
      <div 
        v-if="isOpen" 
        @click="emit('close')" 
        class="fixed inset-0 bg-neutral-950/60 backdrop-blur-xs z-50"
      ></div>
    </Transition>

    <!-- Slide-over Drawer -->
    <Transition
      enter-active-class="transform transition ease-in-out duration-200"
      enter-from-class="translate-x-full"
      enter-to-class="translate-x-0"
      leave-active-class="transform transition ease-in-out duration-150"
      leave-from-class="translate-x-0"
      leave-to-class="translate-x-full"
    >
      <aside 
        v-if="isOpen"
        class="fixed inset-y-0 right-0 z-50 w-full max-w-xl bg-white dark:bg-neutral-950 text-neutral-900 dark:text-neutral-100 shadow-2xl border-l border-neutral-200 dark:border-neutral-800 flex flex-col"
      >
        <!-- Header -->
        <div class="flex items-center justify-between px-6 py-4 border-b border-neutral-200 dark:border-neutral-800 bg-neutral-50/80 dark:bg-neutral-900/80">
          <div class="flex items-center gap-2.5">
            <div class="w-8 h-8 rounded-lg bg-neutral-900 dark:bg-neutral-100 flex items-center justify-center text-white dark:text-neutral-950 font-mono font-bold text-xs">
              PID
            </div>
            <div>
              <div class="flex items-center gap-2">
                <h3 class="text-sm font-bold truncate text-neutral-900 dark:text-white">
                  {{ process?.name || '进程详情' }}
                </h3>
                <span class="font-mono text-xs text-neutral-500 font-semibold">
                  #{{ pid }}
                </span>
                <span 
                  v-if="process?.status"
                  class="px-1.5 py-0.2 rounded text-[10px] uppercase font-mono font-semibold"
                  :class="process.status === 'running' ? 'bg-emerald-500/10 text-emerald-600 dark:text-emerald-400 border border-emerald-500/20' : 'bg-neutral-200 dark:bg-neutral-800 text-neutral-600 dark:text-neutral-400'"
                >
                  {{ process.status }}
                </span>
              </div>
              <p class="text-[11px] text-neutral-400 font-mono">
                父进程 PPID: {{ process?.ppid || '-' }} · 线程数: {{ process?.numThreads || 1 }}
              </p>
            </div>
          </div>

          <button
            @click="emit('close')"
            class="p-1.5 rounded-lg text-neutral-400 hover:text-neutral-900 dark:hover:text-white hover:bg-neutral-200 dark:hover:bg-neutral-800 transition-colors"
          >
            <X class="w-5 h-5" />
          </button>
        </div>

        <!-- Body -->
        <div class="flex-1 p-6 overflow-y-auto space-y-6">
          
          <!-- Resource 2-Col Card -->
          <div class="grid grid-cols-2 gap-3">
            <div class="p-4 rounded-xl bg-neutral-50 dark:bg-neutral-900/60 border border-neutral-200 dark:border-neutral-800">
              <div class="flex items-center gap-1.5 text-xs text-neutral-400 mb-1">
                <Cpu class="w-3.5 h-3.5 text-neutral-500" />
                <span>CPU 占用率</span>
              </div>
              <div class="text-2xl font-bold font-mono text-neutral-900 dark:text-white">
                {{ process?.cpuPercent?.toFixed(1) || '0.0' }}%
              </div>
            </div>

            <div class="p-4 rounded-xl bg-neutral-50 dark:bg-neutral-900/60 border border-neutral-200 dark:border-neutral-800">
              <div class="flex items-center gap-1.5 text-xs text-neutral-400 mb-1">
                <Layers class="w-3.5 h-3.5 text-neutral-500" />
                <span>物理内存 (RSS)</span>
              </div>
              <div class="text-2xl font-bold font-mono text-neutral-900 dark:text-white">
                {{ process?.memoryMb?.toFixed(1) || '0.0' }} <span class="text-xs text-neutral-400 font-normal">MB</span>
              </div>
            </div>
          </div>

          <!-- Network Ports Card -->
          <div class="p-4 rounded-xl bg-neutral-50 dark:bg-neutral-900/60 border border-neutral-200 dark:border-neutral-800 space-y-2">
            <div class="flex items-center justify-between">
              <span class="text-xs font-semibold text-neutral-700 dark:text-neutral-300 flex items-center gap-1.5">
                <Network class="w-3.5 h-3.5 text-blue-500" />
                <span>绑定的监听端口 ({{ process?.ports?.length || 0 }})</span>
              </span>
            </div>

            <div v-if="process?.ports && process.ports.length > 0" class="flex flex-wrap gap-2 pt-1">
              <button
                v-for="p in process.ports"
                :key="p"
                @click="emit('jumpToPort', p)"
                class="flex items-center gap-1 px-2.5 py-1 rounded-lg bg-blue-500/10 hover:bg-blue-500/20 text-blue-600 dark:text-blue-400 border border-blue-500/30 font-mono text-xs font-bold transition-colors btn-interaction"
                title="点击在端口管理中定位"
              >
                <span>:{{ p }}</span>
                <ExternalLink class="w-3 h-3 ml-0.5 opacity-60" />
              </button>
            </div>
            <div v-else class="text-xs text-neutral-400 italic">
              该进程未直接绑定监听任何 TCP/UDP 端口
            </div>
          </div>

          <!-- Process Metadata List -->
          <div class="space-y-3 text-xs">
            
            <!-- User -->
            <div class="flex items-start justify-between py-2 border-b border-neutral-100 dark:border-neutral-800/80">
              <span class="text-neutral-400 flex items-center gap-1.5">
                <User class="w-3.5 h-3.5" /> 运行用户
              </span>
              <span class="font-mono font-medium text-neutral-800 dark:text-neutral-200">
                {{ process?.username || 'root' }}
              </span>
            </div>

            <!-- Executable Path -->
            <div v-if="process?.exe" class="flex flex-col gap-1 py-2 border-b border-neutral-100 dark:border-neutral-800/80">
              <span class="text-neutral-400 flex items-center gap-1.5">
                <FileCode class="w-3.5 h-3.5" /> 可执行文件路径
              </span>
              <span class="font-mono text-neutral-700 dark:text-neutral-300 break-all bg-neutral-100 dark:bg-neutral-900 p-2 rounded-lg">
                {{ process.exe }}
              </span>
            </div>

            <!-- Working Directory -->
            <div v-if="process?.cwd" class="flex flex-col gap-1 py-2 border-b border-neutral-100 dark:border-neutral-800/80">
              <span class="text-neutral-400 flex items-center gap-1.5">
                <Folder class="w-3.5 h-3.5" /> 工作目录 (CWD)
              </span>
              <span class="font-mono text-neutral-700 dark:text-neutral-300 break-all bg-neutral-100 dark:bg-neutral-900 p-2 rounded-lg">
                {{ process.cwd }}
              </span>
            </div>

            <!-- Full Command Line -->
            <div class="flex flex-col gap-1.5 py-2">
              <div class="flex items-center justify-between">
                <span class="text-neutral-400 flex items-center gap-1.5">
                  <Terminal class="w-3.5 h-3.5" /> 完整启动命令 (Cmdline)
                </span>
                <button
                  @click="copyCmdline"
                  class="flex items-center gap-1 px-2 py-0.5 rounded text-neutral-500 hover:text-neutral-900 dark:hover:text-white hover:bg-neutral-100 dark:hover:bg-neutral-800 transition-colors"
                >
                  <Check v-if="copied" class="w-3 h-3 text-emerald-500" />
                  <Copy v-else class="w-3 h-3" />
                  <span>{{ copied ? '已复制' : '复制命令' }}</span>
                </button>
              </div>
              <pre class="p-3 rounded-lg bg-neutral-950 text-neutral-200 font-mono text-[11px] leading-relaxed break-all whitespace-pre-wrap border border-neutral-800 overflow-x-auto max-h-44">{{ process?.cmdline || process?.name }}</pre>
            </div>

          </div>

        </div>

        <!-- Footer Actions -->
        <div class="p-4 border-t border-neutral-200 dark:border-neutral-800 bg-neutral-50/80 dark:bg-neutral-900/80 flex items-center justify-between gap-3">
          <div class="text-[11px] text-neutral-400 font-mono">
            操作将直接发送 POSIX 信号至 PID {{ pid }}
          </div>

          <div class="flex items-center gap-2">
            <button
              @click="handleKill(false)"
              :disabled="isKilling"
              class="px-3.5 py-2 rounded-lg text-xs font-medium bg-neutral-200 hover:bg-rose-100 text-neutral-800 hover:text-rose-700 dark:bg-neutral-800 dark:hover:bg-rose-950 dark:text-neutral-200 dark:hover:text-rose-300 transition-colors btn-interaction disabled:opacity-60"
              title="发送 SIGTERM 优雅退出"
            >
              优雅终止 (SIGTERM)
            </button>
            <button
              @click="handleKill(true)"
              :disabled="isKilling"
              class="px-3.5 py-2 rounded-lg text-xs font-medium bg-rose-600 hover:bg-rose-700 text-white shadow-sm transition-colors btn-interaction disabled:opacity-60"
              title="发送 SIGKILL 强制杀死"
            >
              强制强杀 (kill -9)
            </button>
          </div>
        </div>

      </aside>
    </Transition>
  </div>
</template>
