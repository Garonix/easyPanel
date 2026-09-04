<script setup>
import { ref } from 'vue'
import { Lock, KeyRound, ArrowRight, RefreshCw, AlertCircle, Shield } from 'lucide-vue-next'
import { login } from '../api/client'

const props = defineProps({
  visible: {
    type: Boolean,
    default: false
  },
  defaultUsername: {
    type: String,
    default: 'admin'
  }
})

const emit = defineEmits(['success'])

const username = ref(props.defaultUsername || 'admin')
const password = ref('')
const remember = ref(true)
const loading = ref(false)
const errorMsg = ref('')

async function handleSubmit() {
  if (!password.value) {
    errorMsg.value = '请输入访问密码'
    return
  }

  errorMsg.value = ''
  loading.value = true

  try {
    const res = await login(username.value, password.value, remember.value)
    password.value = ''
    emit('success', res)
  } catch (err) {
    errorMsg.value = err.message || '访问认证失败'
  } finally {
    loading.value = false
  }
}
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
        v-if="visible" 
        class="fixed inset-0 z-50 flex items-center justify-center p-4 bg-black/25 dark:bg-black/45 backdrop-blur-md font-sans"
      >
        <div class="w-full max-w-sm card-base bg-white dark:bg-neutral-900 p-6 shadow-2xl border border-neutral-200/80 dark:border-neutral-800 rounded-2xl animate-in fade-in zoom-in-95 duration-200">
          
          <!-- Header -->
          <div class="flex items-center gap-3 pb-4 border-b border-neutral-100 dark:border-neutral-800">
            <div class="w-9 h-9 rounded-xl bg-indigo-500/10 text-indigo-600 dark:text-indigo-400 flex items-center justify-center">
              <Shield class="w-5 h-5" />
            </div>
            <div>
              <h2 class="text-sm font-bold text-neutral-900 dark:text-white">安全访问认证</h2>
              <p class="text-[11px] text-neutral-400 mt-0.5">此实例已开启访问保护，请输入凭据</p>
            </div>
          </div>

          <!-- Form -->
          <form @submit.prevent="handleSubmit" class="mt-4 space-y-3.5 text-xs">
            <!-- Username Input -->
            <div>
              <div class="relative">
                <input
                  v-model.trim="username"
                  type="text"
                  required
                  placeholder="账号 (默认 admin)"
                  autocomplete="username"
                  class="w-full pl-8 pr-3 py-2 rounded-xl bg-neutral-50 dark:bg-neutral-950 border border-neutral-200 dark:border-neutral-800 text-neutral-900 dark:text-white placeholder-neutral-400 text-xs focus:outline-none focus:ring-1 focus:ring-indigo-500 font-mono"
                />
                <KeyRound class="w-3.5 h-3.5 text-neutral-400 absolute left-2.5 top-1/2 -translate-y-1/2" />
              </div>
            </div>

            <!-- Password Input -->
            <div>
              <div class="relative">
                <input
                  v-model="password"
                  type="password"
                  required
                  autofocus
                  placeholder="访问密码"
                  autocomplete="current-password"
                  class="w-full pl-8 pr-3 py-2 rounded-xl bg-neutral-50 dark:bg-neutral-950 border border-neutral-200 dark:border-neutral-800 text-neutral-900 dark:text-white placeholder-neutral-400 text-xs focus:outline-none focus:ring-1 focus:ring-indigo-500 font-mono"
                />
                <Lock class="w-3.5 h-3.5 text-neutral-400 absolute left-2.5 top-1/2 -translate-y-1/2" />
              </div>
            </div>

            <!-- Options & Error -->
            <div class="flex items-center justify-between pt-0.5">
              <label class="flex items-center gap-1.5 cursor-pointer text-neutral-500 dark:text-neutral-400 select-none">
                <input 
                  v-model="remember" 
                  type="checkbox" 
                  class="rounded border-neutral-300 dark:border-neutral-700 text-indigo-600 focus:ring-indigo-500 w-3.5 h-3.5"
                />
                <span class="text-[11px]">记住此设备 (30天)</span>
              </label>
            </div>

            <!-- Error Banner -->
            <div v-if="errorMsg" class="p-2.5 rounded-lg bg-rose-500/10 border border-rose-500/20 text-rose-600 dark:text-rose-400 text-[11px] flex items-center gap-1.5 animate-in fade-in">
              <AlertCircle class="w-3.5 h-3.5 flex-shrink-0" />
              <span>{{ errorMsg }}</span>
            </div>

            <!-- Submit Button -->
            <div class="pt-2">
              <button
                type="submit"
                :disabled="loading"
                class="w-full flex items-center justify-center gap-1.5 py-2 px-4 rounded-xl bg-indigo-600 hover:bg-indigo-500 text-white font-semibold transition-all shadow-sm active:scale-[0.98] disabled:opacity-50 cursor-pointer"
              >
                <RefreshCw v-if="loading" class="w-3.5 h-3.5 animate-spin" />
                <span v-else>验证并进入</span>
                <ArrowRight v-if="!loading" class="w-3.5 h-3.5" />
              </button>
            </div>
          </form>

        </div>
      </div>
    </Transition>
  </Teleport>
</template>
