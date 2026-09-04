<script setup>
import { ref, computed, onMounted } from 'vue'
import { 
  Radio, 
  Search, 
  RefreshCw, 
  Trash2, 
  Sparkles, 
  X, 
  Boxes, 
  ChevronDown,
  ChevronRight
} from 'lucide-vue-next'
import { fetchDockerNetworks, deleteDockerNetwork, pruneDockerNetworks } from '../api/client'
import ConfirmModal from './ConfirmModal.vue'

const emit = defineEmits(['notify'])

const networks = ref([])
const loading = ref(false)
const searchQuery = ref('')
const expandedNetworks = ref({})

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

const customCount = computed(() => networks.value.filter(n => !n.isSystem).length)
const systemCount = computed(() => networks.value.filter(n => n.isSystem).length)

const filteredNetworks = computed(() => {
  let list = [...networks.value]
  const q = searchQuery.value.trim().toLowerCase()
  if (q) {
    list = list.filter(n => 
      n.name.toLowerCase().includes(q) ||
      n.driver.toLowerCase().includes(q) ||
      n.shortId.toLowerCase().includes(q) ||
      (n.ipam?.subnet && n.ipam.subnet.includes(q)) ||
      (n.containers && n.containers.some(c => c.name.toLowerCase().includes(q) || c.ipv4.includes(q)))
    )
  }

  // 业务自定义网络排前面，系统内置网络排在末尾
  list.sort((a, b) => {
    const isSysA = a.isSystem ? 1 : 0
    const isSysB = b.isSystem ? 1 : 0
    if (isSysA !== isSysB) {
      return isSysA - isSysB // 系统内置网络沉底
    }
    // 内置网络内部按 bridge -> host -> none 排序
    if (a.isSystem && b.isSystem) {
      const sysOrder = { 'bridge': 1, 'host': 2, 'none': 3 }
      const ordA = sysOrder[a.name.toLowerCase()] || 99
      const ordB = sysOrder[b.name.toLowerCase()] || 99
      return ordA - ordB
    }
    // 自定义业务网络：有接入容器的优先，其次按名称字母排序
    const cntA = a.containers?.length || 0
    const cntB = b.containers?.length || 0
    if (cntA !== cntB) {
      return cntB - cntA
    }
    return a.name.localeCompare(b.name)
  })

  return list
})

function toggleExpand(netName) {
  expandedNetworks.value[netName] = !expandedNetworks.value[netName]
}

async function loadNetworks() {
  loading.value = true
  try {
    const res = await fetchDockerNetworks()
    networks.value = res.networks || []
  } catch (err) {
    emit('notify', { message: '获取网络列表失败: ' + err.message, type: 'error' })
  } finally {
    loading.value = false
  }
}

function promptDeleteNetwork(net) {
  if (net.isSystem) {
    emit('notify', { message: '系统内置网络不可删除', type: 'warning' })
    return
  }

  confirmModal.value = {
    visible: true,
    title: '删除 Docker 自定义网络？',
    description: `确定要删除网络 ${net.name} 吗？如果仍有容器连接，删除将会失败。`,
    confirmText: '确认删除',
    type: 'danger',
    loading: false,
    details: [
      { label: '网络名称', value: net.name },
      { label: '驱动', value: net.driver },
      { label: '子网', value: net.ipam?.subnet || '-' }
    ],
    action: async () => {
      confirmModal.value.loading = true
      try {
        await deleteDockerNetwork(net.id)
        emit('notify', { message: `网络 ${net.name} 已删除`, type: 'success' })
        confirmModal.value.visible = false
        loadNetworks()
      } catch (err) {
        emit('notify', { message: `删除网络失败: ${err.message}`, type: 'error' })
      } finally {
        confirmModal.value.loading = false
      }
    }
  }
}

function promptPruneNetworks() {
  confirmModal.value = {
    visible: true,
    title: '清理未引用的自定义网络？',
    description: '将清理所有未被任何容器引用的自定义桥接网络，系统内置网络（bridge/host/none）将受到安全保护。',
    confirmText: '开始清理',
    type: 'warning',
    loading: false,
    details: [],
    action: async () => {
      confirmModal.value.loading = true
      try {
        const res = await pruneDockerNetworks()
        emit('notify', { message: res.message, type: 'success' })
        confirmModal.value.visible = false
        loadNetworks()
      } catch (err) {
        emit('notify', { message: `清理失败: ${err.message}`, type: 'error' })
      } finally {
        confirmModal.value.loading = false
      }
    }
  }
}

onMounted(() => {
  loadNetworks()
})
</script>

<template>
  <div class="space-y-4">
    
    <!-- Controls Header (Borderless & Direct) -->
    <div class="flex flex-col lg:flex-row items-stretch lg:items-center justify-between gap-3">
      
      <!-- Stats summary (Pill Capsule Only) -->
      <div class="flex items-center gap-1.5 px-2.5 py-1 rounded-lg bg-neutral-100 dark:bg-neutral-950 text-xs font-mono text-neutral-600 dark:text-neutral-400 border border-neutral-200/60 dark:border-neutral-800/60">
        <span>总计: <strong class="text-neutral-900 dark:text-white">{{ networks.length }}</strong></span>
        <span class="text-neutral-300 dark:text-neutral-700">|</span>
        <span>自定义: <strong class="text-indigo-600 dark:text-indigo-400">{{ customCount }}</strong></span>
        <span class="text-neutral-300 dark:text-neutral-700">|</span>
        <span>内置: <strong class="text-neutral-400">{{ systemCount }}</strong></span>
      </div>

      <!-- Search Input -->
      <div class="relative flex-1 max-w-xs">
        <Search class="w-4 h-4 absolute left-3 top-1/2 -translate-y-1/2 text-neutral-400" />
        <input
          v-model="searchQuery"
          type="text"
          placeholder="搜索网络名、驱动、网段或连接容器..."
          class="w-full pl-9 pr-8 py-2 text-xs rounded-lg bg-neutral-100 dark:bg-neutral-950 border border-neutral-200 dark:border-neutral-800 focus:outline-none focus:ring-1 focus:ring-neutral-400 dark:focus:ring-neutral-600 text-neutral-900 dark:text-white placeholder-neutral-400 font-mono transition-all"
        />
        <button v-if="searchQuery" @click="searchQuery = ''" class="absolute right-3 top-1/2 -translate-y-1/2 text-neutral-400 hover:text-neutral-600 dark:hover:text-neutral-200 cursor-pointer">
          <X class="w-3.5 h-3.5" />
        </button>
      </div>

      <!-- Action Tools -->
      <div class="flex items-center gap-2 flex-wrap">
        <!-- Prune Networks -->
        <button
          @click="promptPruneNetworks"
          class="flex items-center gap-1.5 px-3 py-2 rounded-lg text-xs font-medium bg-neutral-100 dark:bg-neutral-800 hover:bg-neutral-200 dark:hover:bg-neutral-700 text-neutral-700 dark:text-neutral-300 border border-neutral-200 dark:border-neutral-700 transition-colors btn-interaction whitespace-nowrap"
          title="清理未使用的自定义网络"
        >
          <Sparkles class="w-3.5 h-3.5 text-indigo-500" />
          <span>清理未用网络</span>
        </button>

        <!-- Refresh Button -->
        <button
          @click="loadNetworks"
          :disabled="loading"
          class="flex items-center gap-1.5 px-3 py-2 rounded-lg text-xs font-medium bg-neutral-900 hover:bg-neutral-800 dark:bg-neutral-100 dark:hover:bg-neutral-200 text-white dark:text-neutral-900 transition-all btn-interaction disabled:opacity-60 whitespace-nowrap"
        >
          <RefreshCw class="w-3.5 h-3.5" :class="{ 'animate-spin': loading }" />
          <span>刷新</span>
        </button>
      </div>

    </div>

    <!-- Networks Table -->
    <div class="card-base overflow-hidden">
      <div class="overflow-x-auto">
        <table class="w-full text-left text-xs">
          <thead class="bg-neutral-50 dark:bg-neutral-950/80 border-b border-neutral-200 dark:border-neutral-800 text-neutral-500 dark:text-neutral-400 font-medium select-none whitespace-nowrap">
            <tr>
              <th class="py-3 px-4">网络名称</th>
              <th class="py-3 px-4 w-28">ID</th>
              <th class="py-3 px-4 w-28">驱动</th>
              <th class="py-3 px-4 w-44">子网</th>
              <th class="py-3 px-4 w-36">网关</th>
              <th class="py-3 px-4">容器</th>
              <th class="py-3 px-4 text-right w-20">操作</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-neutral-100 dark:divide-neutral-800/60 font-mono">
            <template v-for="net in filteredNetworks" :key="net.id">
              <tr class="hover:bg-neutral-50/80 dark:hover:bg-neutral-800/30 transition-colors group">
                <!-- Name -->
                <td class="py-3 px-4 font-sans font-bold text-neutral-900 dark:text-white">
                  <div class="flex items-center gap-2">
                    <span 
                      v-if="net.isSystem" 
                      class="px-1.5 py-0.5 rounded text-[10px] font-semibold bg-neutral-200 dark:bg-neutral-800 text-neutral-600 dark:text-neutral-400"
                      title="系统内置网络"
                    >
                      内置
                    </span>
                    <span>{{ net.name }}</span>
                  </div>
                </td>

                <!-- ID -->
                <td class="py-3 px-4 text-neutral-500 dark:text-neutral-400 text-[11px]">
                  {{ net.shortId }}
                </td>

                <!-- Driver & Scope -->
                <td class="py-3 px-4 font-sans text-neutral-700 dark:text-neutral-300">
                  <span class="inline-block px-1.5 py-0.5 rounded bg-neutral-100 dark:bg-neutral-800 border border-neutral-200 dark:border-neutral-700 text-[11px] font-mono">
                    {{ net.driver }}
                  </span>
                </td>

                <!-- Subnet -->
                <td class="py-3 px-4 text-neutral-600 dark:text-neutral-400 text-[11px]">
                  {{ net.ipam?.subnet || '-' }}
                </td>

                <!-- Gateway -->
                <td class="py-3 px-4 text-neutral-600 dark:text-neutral-400 text-[11px]">
                  {{ net.ipam?.gateway || '-' }}
                </td>

                <!-- Containers count & preview -->
                <td class="py-3 px-4 font-sans">
                  <div v-if="net.containers && net.containers.length > 0" class="flex items-center gap-1.5 flex-wrap">
                    <button
                      @click="toggleExpand(net.name)"
                      class="inline-flex items-center gap-1 px-1.5 py-0.5 rounded bg-blue-500/10 hover:bg-blue-500/20 text-blue-600 dark:text-blue-400 border border-blue-500/20 text-[10px] font-bold font-mono transition-colors"
                    >
                      <component :is="expandedNetworks[net.name] ? ChevronDown : ChevronRight" class="w-3 h-3" />
                      <span>{{ net.containers.length }} 容器</span>
                    </button>
                    <span class="text-[10px] text-neutral-400 truncate max-w-xs font-mono">
                      {{ net.containers.map(c => c.name).slice(0, 2).join(', ') }}{{ net.containers.length > 2 ? '...' : '' }}
                    </span>
                  </div>
                  <span v-else class="text-neutral-400 text-[11px] italic">无容器接入</span>
                </td>

                <!-- Actions -->
                <td class="py-3 px-4 text-right whitespace-nowrap font-sans">
                  <button
                    v-if="!net.isSystem"
                    @click="promptDeleteNetwork(net)"
                    class="p-1.5 rounded hover:bg-rose-50 dark:hover:bg-rose-950/50 text-neutral-400 hover:text-rose-600 dark:hover:text-rose-400 transition-colors"
                    title="删除网络"
                  >
                    <Trash2 class="w-3.5 h-3.5" />
                  </button>
                  <span v-else class="text-[10px] text-neutral-400 italic">只读</span>
                </td>
              </tr>

              <!-- Expanded container IP list -->
              <tr v-if="expandedNetworks[net.name] && net.containers?.length" class="bg-neutral-50/50 dark:bg-neutral-950/40">
                <td colspan="7" class="py-2.5 px-6 font-mono text-[11px]">
                  <div class="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-2">
                    <div 
                      v-for="c in net.containers" 
                      :key="c.id"
                      class="flex items-center justify-between p-2 rounded-lg bg-white dark:bg-neutral-900 border border-neutral-200/80 dark:border-neutral-800"
                    >
                      <div class="flex items-center gap-1.5 font-sans font-semibold text-neutral-800 dark:text-neutral-200 truncate">
                        <Boxes class="w-3.5 h-3.5 text-blue-500 flex-shrink-0" />
                        <span class="truncate">{{ c.name }}</span>
                      </div>
                      <span class="text-indigo-600 dark:text-indigo-400 font-mono text-[10px] bg-indigo-500/10 px-1.5 py-0.5 rounded">
                        {{ c.ipv4 || '-' }}
                      </span>
                    </div>
                  </div>
                </td>
              </tr>
            </template>

            <tr v-if="filteredNetworks.length === 0">
              <td colspan="7" class="py-12 text-center text-neutral-400 font-sans">
                <div class="flex flex-col items-center justify-center gap-2">
                  <Radio class="w-8 h-8 text-neutral-300 dark:text-neutral-700" />
                  <p>{{ searchQuery ? '未搜索到匹配的网络' : '暂无网络数据' }}</p>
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
