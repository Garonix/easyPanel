<script setup>
import { ref, watch, onMounted } from 'vue'
import { 
  Settings, 
  X, 
  Radio, 
  Check, 
  AlertCircle, 
  RefreshCw, 
  ExternalLink,
  Shield,
  KeyRound,
  Lock,
  Power,
  Sun,
  Moon,
  LogOut
} from 'lucide-vue-next'
import { 
  fetchSettings, 
  checkPortAvailability, 
  updatePanelPort,
  updatePassword,
  toggleAuth
} from '../api/client'

const props = defineProps({
  isOpen: {
    type: Boolean,
    default: false
  },
  isDarkMode: {
    type: Boolean,
    default: true
  },
  authStatus: {
    type: Object,
    default: null
  }
})

const emit = defineEmits(['close', 'notify', 'toggleTheme', 'logout'])

// Tab selection: 'network' | 'security'
const activeSection = ref('network')

// --- Network & Port State ---
const currentPort = ref(9999)
const targetPort = ref(9999)
const isChecking = ref(false)
const checkResult = ref(null)
const isSavingPort = ref(false)
const portSaveError = ref('')

// Countdown redirect state
const isRedirecting = ref(false)
const countdown = ref(3)
const redirectUrl = ref('')
let countdownTimer = null

// --- Security & Auth State ---
const authEnabled = ref(false)

// Form for enabling auth
const enablePassword = ref('')
const confirmEnablePassword = ref('')
const isEnabling = ref(false)
const enableError = ref('')

// Form for changing password
const oldPassword = ref('')
const newPassword = ref('')
const confirmNewPassword = ref('')
const isUpdatingPwd = ref(false)
const updatePwdError = ref('')

// Disabling state
const isDisabling = ref(false)
const showDisableConfirm = ref(false)

async function loadCurrentSettings() {
  try {
    const data = await fetchSettings()
    if (data.port) {
      currentPort.value = data.port
      targetPort.value = data.port
    }
    authEnabled.value = !!data.authEnabled
  } catch (e) {
    console.error('Failed to load settings:', e)
  }
}

// --- Port Actions ---
async function handleCheckPort() {
  portSaveError.value = ''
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
  portSaveError.value = ''
  const p = Number(targetPort.value)
  if (!p || p < 1 || p > 65535) {
    portSaveError.value = '端口号必须在 1 到 65535 之间'
    return
  }

  if (p === currentPort.value) {
    emit('notify', { message: '端口未发生变更', type: 'info' })
    emit('close')
    return
  }

  isSavingPort.value = true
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
    portSaveError.value = err.message || '修改端口失败'
    isSavingPort.value = false
  }
}

function handleManualRedirect() {
  if (redirectUrl.value) {
    window.location.href = redirectUrl.value
  }
}

// --- Auth Actions ---
async function handleEnableAuth() {
  enableError.value = ''
  if (!enablePassword.value) {
    enableError.value = '请设置访问密码'
    return
  }
  if (enablePassword.value.length < 4) {
    enableError.value = '密码长度不能少于 4 位'
    return
  }
  if (enablePassword.value !== confirmEnablePassword.value) {
    enableError.value = '两次输入的密码不一致'
    return
  }

  isEnabling.value = true
  try {
    const res = await toggleAuth(true, enablePassword.value)
    authEnabled.value = true
    enablePassword.value = ''
    confirmEnablePassword.value = ''
    emit('notify', { message: res.message || '安全访问保护已开启', type: 'success' })
  } catch (err) {
    enableError.value = err.message || '启用保护失败'
  } finally {
    isEnabling.value = false
  }
}

async function handleUpdatePassword() {
  updatePwdError.value = ''
  if (!newPassword.value) {
    updatePwdError.value = '请输入新密码'
    return
  }
  if (newPassword.value.length < 4) {
    updatePwdError.value = '新密码长度不能少于 4 位'
    return
  }
  if (newPassword.value !== confirmNewPassword.value) {
    updatePwdError.value = '两次输入的新密码不一致'
    return
  }

  isUpdatingPwd.value = true
  try {
    const res = await updatePassword(oldPassword.value, newPassword.value)
    oldPassword.value = ''
    newPassword.value = ''
    confirmNewPassword.value = ''
    emit('notify', { message: res.message || '密码已更新', type: 'success' })
  } catch (err) {
    updatePwdError.value = err.message || '更新密码失败'
  } finally {
    isUpdatingPwd.value = false
  }
}

async function handleDisableAuth() {
  isDisabling.value = true
  try {
    const res = await toggleAuth(false, '')
    authEnabled.value = false
    showDisableConfirm.value = false
    emit('notify', { message: res.message || '已停用安全访问保护', type: 'info' })
  } catch (err) {
    emit('notify', { message: '停用失败: ' + err.message, type: 'error' })
  } finally {
    isDisabling.value = false
  }
}

function handleClose() {
  if (isRedirecting.value) return
  checkResult.value = null
  portSaveError.value = ''
  enableError.value = ''
  updatePwdError.value = ''
  showDisableConfirm.value = false
  emit('close')
}

watch(() => props.isOpen, (newVal) => {
  if (newVal) {
    isRedirecting.value = false
    isSavingPort.value = false
    checkResult.value = null
    portSaveError.value = ''
    enableError.value = ''
    updatePwdError.value = ''
    showDisableConfirm.value = false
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
      enter-from-class="opacity-0"
      enter-to-class="opacity-100"
      leave-active-class="transition duration-150 ease-in"
      leave-from-class="opacity-100"
      leave-to-class="opacity-0"
    >
      <div 
        v-if="isOpen" 
        class="fixed inset-0 z-50 flex items-center justify-center p-4 bg-black/15 dark:bg-black/35 backdrop-blur-md transition-all" 
        @click.self="handleClose"
      >
        <!-- Dialog Window -->
        <div class="relative w-full max-w-md card-base bg-white dark:bg-neutral-900 p-6 shadow-2xl border border-neutral-200/80 dark:border-neutral-800 rounded-2xl z-10 font-sans animate-in fade-in zoom-in-95 duration-200">
          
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
              <div class="flex items-center gap-1.5">
                <!-- Theme Toggle Button -->
                <button
                  type="button"
                  @click="emit('toggleTheme')"
                  class="p-1.5 rounded-lg text-neutral-500 hover:text-neutral-900 dark:text-neutral-400 dark:hover:text-white hover:bg-neutral-100 dark:hover:bg-neutral-800 transition-colors cursor-pointer"
                  :title="isDarkMode ? '切换到浅色模式' : '切换到深色模式'"
                >
                  <Sun v-if="isDarkMode" class="w-4 h-4 text-amber-400" />
                  <Moon v-else class="w-4 h-4 text-neutral-600 dark:text-neutral-300" />
                </button>

                <!-- Logout Button (if logged in) -->
                <button
                  v-if="authStatus?.enabled && authStatus?.authenticated"
                  type="button"
                  @click="emit('logout')"
                  class="p-1.5 rounded-lg text-neutral-500 hover:text-rose-600 dark:text-neutral-400 dark:hover:text-rose-400 hover:bg-rose-50 dark:hover:bg-rose-950/40 transition-colors cursor-pointer"
                  title="退出登录"
                >
                  <LogOut class="w-4 h-4" />
                </button>

                <button 
                  type="button"
                  @click="handleClose"
                  class="p-1.5 rounded-lg text-neutral-400 hover:text-neutral-700 dark:hover:text-neutral-200 hover:bg-neutral-100 dark:hover:bg-neutral-800 transition-colors cursor-pointer"
                >
                  <X class="w-4 h-4" />
                </button>
              </div>
            </div>

            <!-- Pure Tab Segment Routing (Following AGENTS.md) -->
            <div class="flex items-center gap-1 p-1 bg-neutral-100 dark:bg-neutral-950 rounded-xl mt-3.5 text-xs font-medium">
              <button
                type="button"
                @click="activeSection = 'network'"
                class="flex-1 flex items-center justify-center gap-1.5 py-1.5 rounded-lg transition-all"
                :class="activeSection === 'network' 
                  ? 'bg-white dark:bg-neutral-800 text-neutral-900 dark:text-white shadow-sm font-semibold' 
                  : 'text-neutral-500 hover:text-neutral-800 dark:hover:text-neutral-200'"
              >
                <Radio class="w-3.5 h-3.5" />
                <span>网络端口</span>
              </button>

              <button
                type="button"
                @click="activeSection = 'security'"
                class="flex-1 flex items-center justify-center gap-1.5 py-1.5 rounded-lg transition-all"
                :class="activeSection === 'security' 
                  ? 'bg-white dark:bg-neutral-800 text-neutral-900 dark:text-white shadow-sm font-semibold' 
                  : 'text-neutral-500 hover:text-neutral-800 dark:hover:text-neutral-200'"
              >
                <Shield class="w-3.5 h-3.5" />
                <span>访问安全</span>
                <span 
                  class="w-1.5 h-1.5 rounded-full ml-0.5"
                  :class="authEnabled ? 'bg-emerald-500' : 'bg-amber-400'"
                ></span>
              </button>
            </div>

            <!-- SECTION 1: Network & Port -->
            <form v-if="activeSection === 'network'" @submit.prevent="handleSavePort" class="mt-4 space-y-4 text-xs">
              <div>
                <div class="flex items-center justify-between mb-1.5">
                  <label class="font-semibold text-neutral-800 dark:text-neutral-200 flex items-center gap-1.5">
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
                    class="w-full px-3 py-2 rounded-xl bg-neutral-50 dark:bg-neutral-950 border border-neutral-200 dark:border-neutral-800 text-neutral-900 dark:text-white placeholder-neutral-400 font-mono text-xs focus:outline-none focus:ring-1 focus:ring-indigo-500"
                  />
                  <button
                    type="button"
                    @click="handleCheckPort"
                    :disabled="isChecking"
                    class="px-3 py-2 rounded-xl bg-neutral-100 dark:bg-neutral-800 hover:bg-neutral-200 dark:hover:bg-neutral-700 text-neutral-700 dark:text-neutral-300 font-medium whitespace-nowrap transition-colors flex-shrink-0 cursor-pointer"
                  >
                    <RefreshCw v-if="isChecking" class="w-3.5 h-3.5 animate-spin" />
                    <span v-else>检测可用</span>
                  </button>
                </div>

                <!-- Port Check Result Feedback -->
                <div v-if="checkResult" class="mt-2 text-[11px] flex items-center gap-1.5 font-mono" :class="checkResult.available ? 'text-emerald-500' : 'text-rose-500'">
                  <Check v-if="checkResult.available" class="w-3.5 h-3.5 flex-shrink-0" />
                  <AlertCircle v-else class="w-3.5 h-3.5 flex-shrink-0" />
                  <span>{{ checkResult.message || checkResult.error }}</span>
                </div>

                <!-- Save Error Feedback -->
                <div v-if="portSaveError" class="mt-2 text-[11px] flex items-center gap-1.5 font-mono text-rose-500">
                  <AlertCircle class="w-3.5 h-3.5 flex-shrink-0" />
                  <span>{{ portSaveError }}</span>
                </div>
              </div>

              <!-- Actions Footer -->
              <div class="flex items-center justify-end gap-2 pt-3 border-t border-neutral-100 dark:border-neutral-800">
                <button
                  type="button"
                  @click="handleClose"
                  class="px-3.5 py-1.5 rounded-xl text-neutral-600 dark:text-neutral-300 hover:bg-neutral-100 dark:hover:bg-neutral-800 transition-colors cursor-pointer"
                >
                  取消
                </button>
                <button
                  type="submit"
                  :disabled="isSavingPort"
                  class="inline-flex items-center gap-1.5 px-4 py-1.5 rounded-xl bg-indigo-600 hover:bg-indigo-500 disabled:opacity-50 text-white font-semibold shadow-sm transition-colors cursor-pointer"
                >
                  <RefreshCw v-if="isSavingPort" class="w-3.5 h-3.5 animate-spin" />
                  <span>{{ isSavingPort ? '正在重启...' : '保存并重启服务' }}</span>
                </button>
              </div>
            </form>

            <!-- SECTION 2: Security & Auth -->
            <div v-else class="mt-4 space-y-4 text-xs">
              <!-- Auth Status Capsule -->
              <div class="p-3 rounded-xl bg-neutral-50 dark:bg-neutral-950 border border-neutral-200/60 dark:border-neutral-800/80 flex items-center justify-between">
                <div class="flex items-center gap-2">
                  <span 
                    class="w-2 h-2 rounded-full"
                    :class="authEnabled ? 'bg-emerald-500' : 'bg-neutral-400'"
                  ></span>
                  <div>
                    <div class="font-semibold text-neutral-900 dark:text-white flex items-center gap-1.5">
                      <span>{{ authEnabled ? '访问保护已启用' : '免密开放状态' }}</span>
                    </div>
                    <div class="text-[10px] text-neutral-400 mt-0.5">
                      {{ authEnabled ? '所有受保护接口与 WebSocket 终端均强制鉴权' : '公网部署建议开启密码保护以杜绝未授权访问' }}
                    </div>
                  </div>
                </div>

                <!-- Disable toggle button if enabled -->
                <button
                  v-if="authEnabled"
                  type="button"
                  @click="showDisableConfirm = !showDisableConfirm"
                  class="px-2.5 py-1 rounded-lg text-[11px] font-medium border border-rose-500/20 text-rose-600 dark:text-rose-400 hover:bg-rose-500/10 transition-colors cursor-pointer"
                >
                  停用保护
                </button>
              </div>

              <!-- Inline Confirm for disabling auth -->
              <div v-if="showDisableConfirm" class="p-3 rounded-xl bg-rose-500/10 border border-rose-500/20 text-[11px] text-rose-700 dark:text-rose-300 space-y-2 animate-in fade-in">
                <div class="font-semibold flex items-center gap-1">
                  <AlertCircle class="w-3.5 h-3.5 flex-shrink-0" />
                  <span>确定要停用安全访问保护吗？</span>
                </div>
                <p class="leading-relaxed">停用后任何人均可免密码直连访问此控制台及终端。</p>
                <div class="flex items-center justify-end gap-2 pt-1">
                  <button
                    type="button"
                    @click="showDisableConfirm = false"
                    class="px-2.5 py-1 rounded-lg bg-neutral-100 dark:bg-neutral-800 text-neutral-700 dark:text-neutral-300"
                  >
                    取消
                  </button>
                  <button
                    type="button"
                    @click="handleDisableAuth"
                    :disabled="isDisabling"
                    class="px-3 py-1 rounded-lg bg-rose-600 hover:bg-rose-500 text-white font-medium disabled:opacity-50"
                  >
                    {{ isDisabling ? '停用中...' : '确认停用' }}
                  </button>
                </div>
              </div>

              <!-- Case 1: Auth is currently disabled -> Form to enable -->
              <form v-if="!authEnabled" @submit.prevent="handleEnableAuth" class="space-y-3 pt-1">
                <div>
                  <label class="font-medium text-neutral-700 dark:text-neutral-300 block mb-1">设置访问密码</label>
                  <div class="relative">
                    <input
                      v-model="enablePassword"
                      type="password"
                      required
                      placeholder="至少 4 位字符"
                      class="w-full pl-8 pr-3 py-2 rounded-xl bg-neutral-50 dark:bg-neutral-950 border border-neutral-200 dark:border-neutral-800 text-neutral-900 dark:text-white placeholder-neutral-400 font-mono text-xs focus:outline-none focus:ring-1 focus:ring-indigo-500"
                    />
                    <Lock class="w-3.5 h-3.5 text-neutral-400 absolute left-2.5 top-1/2 -translate-y-1/2" />
                  </div>
                </div>

                <div>
                  <label class="font-medium text-neutral-700 dark:text-neutral-300 block mb-1">确认访问密码</label>
                  <div class="relative">
                    <input
                      v-model="confirmEnablePassword"
                      type="password"
                      required
                      placeholder="再次确认访问密码"
                      class="w-full pl-8 pr-3 py-2 rounded-xl bg-neutral-50 dark:bg-neutral-950 border border-neutral-200 dark:border-neutral-800 text-neutral-900 dark:text-white placeholder-neutral-400 font-mono text-xs focus:outline-none focus:ring-1 focus:ring-indigo-500"
                    />
                    <Check class="w-3.5 h-3.5 text-neutral-400 absolute left-2.5 top-1/2 -translate-y-1/2" />
                  </div>
                </div>

                <div v-if="enableError" class="p-2 rounded-lg bg-rose-500/10 border border-rose-500/20 text-rose-600 dark:text-rose-400 text-[11px] flex items-center gap-1.5 font-mono">
                  <AlertCircle class="w-3.5 h-3.5 flex-shrink-0" />
                  <span>{{ enableError }}</span>
                </div>

                <div class="flex items-center justify-end pt-2">
                  <button
                    type="submit"
                    :disabled="isEnabling"
                    class="inline-flex items-center gap-1.5 px-4 py-1.5 rounded-xl bg-indigo-600 hover:bg-indigo-500 disabled:opacity-50 text-white font-semibold shadow-sm transition-colors cursor-pointer"
                  >
                    <RefreshCw v-if="isEnabling" class="w-3.5 h-3.5 animate-spin" />
                    <span>{{ isEnabling ? '正在保存...' : '启用安全保护' }}</span>
                  </button>
                </div>
              </form>

              <!-- Case 2: Auth is enabled -> Form to update password -->
              <form v-else-if="!showDisableConfirm" @submit.prevent="handleUpdatePassword" class="space-y-3 pt-1">
                <div>
                  <label class="font-medium text-neutral-700 dark:text-neutral-300 block mb-1">原密码</label>
                  <div class="relative">
                    <input
                      v-model="oldPassword"
                      type="password"
                      placeholder="输入当前使用的密码"
                      class="w-full pl-8 pr-3 py-2 rounded-xl bg-neutral-50 dark:bg-neutral-950 border border-neutral-200 dark:border-neutral-800 text-neutral-900 dark:text-white placeholder-neutral-400 font-mono text-xs focus:outline-none focus:ring-1 focus:ring-indigo-500"
                    />
                    <KeyRound class="w-3.5 h-3.5 text-neutral-400 absolute left-2.5 top-1/2 -translate-y-1/2" />
                  </div>
                </div>

                <div>
                  <label class="font-medium text-neutral-700 dark:text-neutral-300 block mb-1">新密码</label>
                  <div class="relative">
                    <input
                      v-model="newPassword"
                      type="password"
                      required
                      placeholder="输入新密码 (至少 4 位)"
                      class="w-full pl-8 pr-3 py-2 rounded-xl bg-neutral-50 dark:bg-neutral-950 border border-neutral-200 dark:border-neutral-800 text-neutral-900 dark:text-white placeholder-neutral-400 font-mono text-xs focus:outline-none focus:ring-1 focus:ring-indigo-500"
                    />
                    <Lock class="w-3.5 h-3.5 text-neutral-400 absolute left-2.5 top-1/2 -translate-y-1/2" />
                  </div>
                </div>

                <div>
                  <label class="font-medium text-neutral-700 dark:text-neutral-300 block mb-1">确认新密码</label>
                  <div class="relative">
                    <input
                      v-model="confirmNewPassword"
                      type="password"
                      required
                      placeholder="再次输入新密码"
                      class="w-full pl-8 pr-3 py-2 rounded-xl bg-neutral-50 dark:bg-neutral-950 border border-neutral-200 dark:border-neutral-800 text-neutral-900 dark:text-white placeholder-neutral-400 font-mono text-xs focus:outline-none focus:ring-1 focus:ring-indigo-500"
                    />
                    <Check class="w-3.5 h-3.5 text-neutral-400 absolute left-2.5 top-1/2 -translate-y-1/2" />
                  </div>
                </div>

                <div v-if="updatePwdError" class="p-2 rounded-lg bg-rose-500/10 border border-rose-500/20 text-rose-600 dark:text-rose-400 text-[11px] flex items-center gap-1.5 font-mono">
                  <AlertCircle class="w-3.5 h-3.5 flex-shrink-0" />
                  <span>{{ updatePwdError }}</span>
                </div>

                <div class="flex items-center justify-end pt-2">
                  <button
                    type="submit"
                    :disabled="isUpdatingPwd"
                    class="inline-flex items-center gap-1.5 px-4 py-1.5 rounded-xl bg-indigo-600 hover:bg-indigo-500 disabled:opacity-50 text-white font-semibold shadow-sm transition-colors cursor-pointer"
                  >
                    <RefreshCw v-if="isUpdatingPwd" class="w-3.5 h-3.5 animate-spin" />
                    <span>{{ isUpdatingPwd ? '正在更新...' : '更新密码' }}</span>
                  </button>
                </div>
              </form>

            </div>
          </div>

        </div>
      </div>
    </Transition>
  </Teleport>
</template>
