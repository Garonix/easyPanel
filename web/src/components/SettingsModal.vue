<script setup>
import { ref, watch, onMounted } from 'vue'
import { 
  Settings, 
  X, 
  Radio, 
  Check, 
  AlertCircle, 
  RefreshCw, 
  ShieldAlert, 
  ExternalLink,
  Sliders
} from 'lucide-vue-next'
import { fetchSettings, checkPortAvailability, updatePanelPort } from '../api/client'

const props = defineProps({
  isOpen: {
    type: Boolean,
    default: false
  }
})

const emit = defineEmits(['close', 'notify'])

const currentPort = ref(9999)
const targetPort = ref(9999)
const isChecking = ref(false)
const checkResult = ref(null) // { available: true/false, message: '' }
const isSaving = ref(false)
const saveError = ref('')

// Countdown redirect state
const isRedirecting = ref(false)
const countdown = ref(3)
const redirectUrl = ref('')
let countdownTimer = null

async function loadCurrentSettings() {
  try {
    const data = await fetchSettings()
    if (data.port) {
      currentPort.value = data.port
      targetPort.value = data.port
    }
  } catch (e) {
    console.error('Failed to load settings:', e)
  }
}

async function handleCheckPort() {
  saveError.value = ''
  checkResult.value = null

  const p = Number(targetPort.value)
  if (!p || p < 1 || p > 65535) {
    checkResult.value = { available: false, message: '端口号必须在 1 到 65535 之间' }
    return
  }

  isChecking.value = true
  try {
    const res = await checkPortAvailability(p)
    checkResult.value = res
  } catch (err) {
    checkResult.value = { available: false, message: err.message || '检测端口失败' }
  } finally {
    isChecking.value = false
  }
}

async function handleSavePort() {
  saveError.value = ''
  const p = Number(targetPort.value)
  if (!p || p < 1 || p > 65535) {
    saveError.value = '端口号必须在 1 到 65535 之间'
    return
  }

  if (p === currentPort.value) {
    emit('notify', { message: '端口未发生变更', type: 'info' })
    emit('close')
    return
  }

  isSaving.value = true
  try {
    const res = await updatePanelPort(p)
    emit('notify', { message: res.message || '端口已更新，服务正在重启...', type: 'success' })
    
    // Prepare redirect URL
    const loc = window.location
    const newUrl = `${loc.protocol}//${loc.hostname}:${p}${loc.pathname}`
    redirectUrl.value = newUrl
    isRedirecting.value = true
    countdown.value = 3

    countdownTimer = setInterval(() => {
      countdown.value--
      if (countdown.value <= 0) {
        clearInterval(countdownTimer)
        window.location.href = redirectUrl.value
      }
    }, 1000)

  } catch (err) {
    saveError.value = err.message || '修改端口失败'
    isSaving.value = false
  }
}

function handleManualRedirect() {
  if (redirectUrl.value) {
    window.location.href = redirectUrl.value
  }
}

function handleClose() {
  if (isRedirecting.value) return // prevent close during migration
  checkResult.value = null
  saveError.value = ''
  emit('close')
}

watch(() => props.isOpen, (newVal) => {
  if (newVal) {
    isRedirecting.value = false
    isSaving.value = false
    checkResult.value = null
    saveError.value = ''
    loadCurrentSettings()
  }
})

onMounted(() => {
  if (props.isOpen) {
    loadCurrentSettings()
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
      <div v-if="isOpen" class="fixed inset-0 z-50 flex items-center justify-center p-4">
        <!-- Backdrop -->
        <div 
          class="fixed inset-0 bg-black/60 backdrop-blur-sm" 
          @click="handleClose"
        ></div>

        <!-- Dialog Window -->
        <div class="relative w-full max-w-md card-base bg-white dark:bg-neutral-900 p-6 shadow-2xl border border-neutral-200 dark:border-neutral-800 rounded-2xl z-10 font-sans">
          
          <!-- State A: Countdown & Automatic Redirect Overlay -->
          <div v-if="isRedirecting" class="py-6 text-center space-y-4">
            <div class="w-14 h-14 mx-auto rounded-2xl bg-indigo-500/10 text-indigo-600 dark:text-indigo-400 flex items-center justify-center animate-bounce">
              <RefreshCw class="w-7 h-7 animate-spin" />
            </div>
            
            <div>
              <h3 class="text-base font-bold text-neutral-900 dark:text-white">端口已更新为 {{ targetPort }}</h3>
              <p class="text-xs text-neutral-500 dark:text-neutral-400 mt-1">
                easyPanel 正在平滑重启并迁移服务，将在 <span class="font-bold text-indigo-600 dark:text-indigo-400 font-mono text-sm">{{ countdown }}</span> 秒后自动跳转...
              </p>
            </div>

            <div class="p-3 bg-neutral-50 dark:bg-neutral-950 rounded-xl border border-neutral-200/60 dark:border-neutral-800/60 text-xs font-mono text-neutral-700 dark:text-neutral-300 break-all">
              {{ redirectUrl }}
            </div>

            <button
              @click="handleManualRedirect"
              class="inline-flex items-center gap-1.5 px-4 py-2 rounded-lg bg-indigo-600 hover:bg-indigo-500 text-white text-xs font-semibold shadow-sm transition-colors cursor-pointer"
            >
              <span>立即跳转访问</span>
              <ExternalLink class="w-3.5 h-3.5" />
            </button>
          </div>

          <!-- State B: Normal Settings Form -->
          <div v-else>
            <!-- Header -->
            <div class="flex items-center justify-between pb-3 border-b border-neutral-100 dark:border-neutral-800">
              <div class="flex items-center gap-2">
                <div class="w-7 h-7 rounded-lg bg-neutral-100 dark:bg-neutral-800 flex items-center justify-center text-neutral-700 dark:text-neutral-300">
                  <Settings class="w-4 h-4" />
                </div>
                <h3 class="font-bold text-sm text-neutral-900 dark:text-white">面板设置</h3>
              </div>
              <button 
                @click="handleClose"
                class="p-1 rounded-lg text-neutral-400 hover:text-neutral-700 dark:hover:text-neutral-200 hover:bg-neutral-100 dark:hover:bg-neutral-800 transition-colors"
              >
                <X class="w-4 h-4" />
              </button>
            </div>

            <!-- Form Content -->
            <form @submit.prevent="handleSavePort" class="mt-4 space-y-4 text-xs">
              
              <!-- Port Section -->
              <div>
                <div class="flex items-center justify-between mb-1.5">
                  <label class="font-semibold text-neutral-800 dark:text-neutral-200 flex items-center gap-1.5">
                    <Radio class="w-3.5 h-3.5 text-indigo-500" />
                    <span>面板监听端口</span>
                  </label>
                  <span class="text-[10px] font-mono text-neutral-400">
                    当前运行: {{ currentPort }}
                  </span>
                </div>

                <div class="flex items-center gap-2">
                  <input
                    v-model.number="targetPort"
                    type="number"
                    min="1"
                    max="65535"
                    required
                    placeholder="默认: 9999"
                    class="w-full px-3 py-2 rounded-lg bg-neutral-50 dark:bg-neutral-950 border border-neutral-200 dark:border-neutral-800 text-neutral-900 dark:text-white placeholder-neutral-400 font-mono text-xs focus:outline-none focus:ring-1 focus:ring-indigo-500"
                  />
                  <button
                    type="button"
                    @click="handleCheckPort"
                    :disabled="isChecking"
                    class="px-3 py-2 rounded-lg bg-neutral-100 dark:bg-neutral-800 hover:bg-neutral-200 dark:hover:bg-neutral-700 text-neutral-700 dark:text-neutral-300 font-medium whitespace-nowrap transition-colors flex-shrink-0 cursor-pointer"
                  >
                    <RefreshCw v-if="isChecking" class="w-3.5 h-3.5 animate-spin" />
                    <span v-else>检测可用性</span>
                  </button>
                </div>

                <!-- Port Check Result Feedback -->
                <div v-if="checkResult" class="mt-2 text-[11px] flex items-center gap-1.5 font-mono" :class="checkResult.available ? 'text-emerald-500' : 'text-rose-500'">
                  <Check v-if="checkResult.available" class="w-3.5 h-3.5 flex-shrink-0" />
                  <AlertCircle v-else class="w-3.5 h-3.5 flex-shrink-0" />
                  <span>{{ checkResult.message || checkResult.error }}</span>
                </div>

                <!-- Save Error Feedback -->
                <div v-if="saveError" class="mt-2 text-[11px] flex items-center gap-1.5 font-mono text-rose-500">
                  <AlertCircle class="w-3.5 h-3.5 flex-shrink-0" />
                  <span>{{ saveError }}</span>
                </div>
              </div>

              <!-- Notice Box -->
              <div class="p-3 bg-amber-500/10 border border-amber-500/20 rounded-xl text-[11px] text-amber-700 dark:text-amber-400 leading-relaxed space-y-1">
                <div class="font-semibold flex items-center gap-1">
                  <ShieldAlert class="w-3.5 h-3.5 flex-shrink-0" />
                  <span>修改注意事项</span>
                </div>
                <p>
                  1. 保存后服务将自动热重启并监听新端口，请确保云服务器防火墙/安全组已放行该端口。<br/>
                  2. 保存成功后页面将在 3 秒内自动重定向跳转至新端口地址。
                </p>
              </div>

              <!-- Actions Footer -->
              <div class="flex items-center justify-end gap-2 pt-3 border-t border-neutral-100 dark:border-neutral-800">
                <button
                  type="button"
                  @click="handleClose"
                  class="px-3.5 py-1.5 rounded-lg text-neutral-600 dark:text-neutral-300 hover:bg-neutral-100 dark:hover:bg-neutral-800 transition-colors cursor-pointer"
                >
                  取消
                </button>
                <button
                  type="submit"
                  :disabled="isSaving"
                  class="inline-flex items-center gap-1.5 px-4 py-1.5 rounded-lg bg-indigo-600 hover:bg-indigo-500 disabled:opacity-50 text-white font-semibold shadow-sm transition-colors cursor-pointer"
                >
                  <RefreshCw v-if="isSaving" class="w-3.5 h-3.5 animate-spin" />
                  <span>{{ isSaving ? '正在重启服务...' : '保存并重启服务' }}</span>
                </button>
              </div>
            </form>
          </div>

        </div>
      </div>
    </Transition>
  </Teleport>
</template>
