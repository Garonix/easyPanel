<script setup>
import { computed } from 'vue'
import { 
  Cpu, 
  HardDrive, 
  ArrowDownUp, 
  Layers, 
  Clock, 
  Info, 
  ArrowDown, 
  ArrowUp,
  Server
} from 'lucide-vue-next'
import { formatBytes, formatRate, formatUptime } from '../api/client'

const props = defineProps({
  data: {
    type: Object,
    default: null
  }
})

const cpuPercent = computed(() => props.data?.cpu?.totalPercent?.toFixed(1) || '0.0')
const memPercent = computed(() => props.data?.memory?.usedPercent?.toFixed(1) || '0.0')
const swapPercent = computed(() => props.data?.memory?.swapPercent?.toFixed(1) || '0.0')

function getProgressColor(percent) {
  if (percent >= 90) return 'bg-rose-500'
  if (percent >= 75) return 'bg-amber-500'
  return 'bg-emerald-500'
}
</script>

<template>
  <div class="space-y-6">
    
    <!-- Top System Metrics 4-Grid -->
    <div class="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-4 gap-4">
      
      <!-- CPU Card -->
      <div class="card-base p-5 flex flex-col justify-between">
        <div>
          <div class="flex items-center justify-between text-xs text-neutral-500 dark:text-neutral-400 font-medium mb-3">
            <span class="flex items-center gap-1.5">
              <Cpu class="w-3.5 h-3.5 text-neutral-600 dark:text-neutral-300" />
              CPU 利用率
            </span>
            <span class="font-mono text-[11px]">
              {{ data?.host?.cpuCores || 0 }} 核心
            </span>
          </div>
          <div class="flex items-baseline gap-2 mb-3">
            <span class="text-3xl font-bold font-mono tracking-tight text-neutral-900 dark:text-white">
              {{ cpuPercent }}%
            </span>
          </div>
        </div>

        <div>
          <!-- CPU Progress Bar -->
          <div class="w-full bg-neutral-100 dark:bg-neutral-800 h-1.5 rounded-full overflow-hidden mb-3">
            <div 
              class="h-full rounded-full transition-all duration-300"
              :class="getProgressColor(Number(cpuPercent))"
              :style="{ width: `${Math.min(100, Math.max(2, Number(cpuPercent)))}%` }"
            ></div>
          </div>
          <!-- Load averages -->
          <div class="flex items-center justify-between text-[11px] font-mono text-neutral-500 dark:text-neutral-400">
            <span>负载</span>
            <span>{{ data?.host?.load1?.toFixed(2) || '0.00' }} / {{ data?.host?.load5?.toFixed(2) || '0.00' }} / {{ data?.host?.load15?.toFixed(2) || '0.00' }}</span>
          </div>
        </div>
      </div>

      <!-- Memory Card -->
      <div class="card-base p-5 flex flex-col justify-between">
        <div>
          <div class="flex items-center justify-between text-xs text-neutral-500 dark:text-neutral-400 font-medium mb-3">
            <span class="flex items-center gap-1.5">
              <Layers class="w-3.5 h-3.5 text-neutral-600 dark:text-neutral-300" />
              物理内存
            </span>
            <span class="font-mono text-[11px]">
              {{ formatBytes(data?.memory?.total) }}
            </span>
          </div>
          <div class="flex items-baseline gap-2 mb-3">
            <span class="text-3xl font-bold font-mono tracking-tight text-neutral-900 dark:text-white">
              {{ memPercent }}%
            </span>
            <span class="text-xs font-mono text-neutral-500 dark:text-neutral-400">
              {{ formatBytes(data?.memory?.used) }}
            </span>
          </div>
        </div>

        <div>
          <!-- RAM Progress Bar -->
          <div class="w-full bg-neutral-100 dark:bg-neutral-800 h-1.5 rounded-full overflow-hidden mb-3">
            <div 
              class="h-full rounded-full transition-all duration-300"
              :class="getProgressColor(Number(memPercent))"
              :style="{ width: `${Math.min(100, Math.max(2, Number(memPercent)))}%` }"
            ></div>
          </div>
          <!-- Swap -->
          <div class="flex items-center justify-between text-[11px] font-mono text-neutral-500 dark:text-neutral-400">
            <span>Swap ({{ swapPercent }}%)</span>
            <span>{{ formatBytes(data?.memory?.swapUsed) }} / {{ formatBytes(data?.memory?.swapTotal) }}</span>
          </div>
        </div>
      </div>

      <!-- Network Speed Card -->
      <div class="card-base p-5 flex flex-col justify-between">
        <div>
          <div class="flex items-center justify-between text-xs text-neutral-500 dark:text-neutral-400 font-medium mb-3">
            <span class="flex items-center gap-1.5">
              <ArrowDownUp class="w-3.5 h-3.5 text-neutral-600 dark:text-neutral-300" />
              实时网络速率
            </span>
            <span class="font-mono text-[10px] px-1.5 py-0.5 rounded bg-neutral-100 dark:bg-neutral-800 text-neutral-600 dark:text-neutral-400">
              I/O
            </span>
          </div>
          
          <div class="space-y-1.5 my-2">
            <div class="flex items-center justify-between">
              <span class="flex items-center gap-1 text-xs text-neutral-500 dark:text-neutral-400">
                <ArrowDown class="w-3.5 h-3.5 text-emerald-500" /> 下载
              </span>
              <span class="text-sm font-bold font-mono text-neutral-900 dark:text-white">
                {{ formatRate(data?.network?.rateRecv) }}
              </span>
            </div>
            <div class="flex items-center justify-between">
              <span class="flex items-center gap-1 text-xs text-neutral-500 dark:text-neutral-400">
                <ArrowUp class="w-3.5 h-3.5 text-blue-500" /> 上传
              </span>
              <span class="text-sm font-bold font-mono text-neutral-900 dark:text-white">
                {{ formatRate(data?.network?.rateSent) }}
              </span>
            </div>
          </div>
        </div>

        <div class="pt-2 border-t border-neutral-100 dark:border-neutral-800/60 flex items-center justify-between text-[11px] font-mono text-neutral-400">
          <span>总收 {{ formatBytes(data?.network?.bytesRecv) }}</span>
          <span>总发 {{ formatBytes(data?.network?.bytesSent) }}</span>
        </div>
      </div>

      <!-- Host Uptime Card -->
      <div class="card-base p-5 flex flex-col justify-between">
        <div>
          <div class="flex items-center justify-between text-xs text-neutral-500 dark:text-neutral-400 font-medium mb-3">
            <span class="flex items-center gap-1.5">
              <Clock class="w-3.5 h-3.5 text-neutral-600 dark:text-neutral-300" />
              运行时间 (Uptime)
            </span>
            <span class="font-mono text-[10px] px-1.5 py-0.5 rounded bg-emerald-500/10 text-emerald-600 dark:text-emerald-400 font-medium">
              ONLINE
            </span>
          </div>
          <div class="text-2xl font-bold font-mono tracking-tight text-neutral-900 dark:text-white mb-2">
            {{ formatUptime(data?.host?.uptime) }}
          </div>
        </div>

        <div class="text-[11px] text-neutral-500 dark:text-neutral-400 truncate">
          <span class="font-medium text-neutral-700 dark:text-neutral-300">{{ data?.host?.os }}</span>
          <span class="mx-1">·</span>
          <span>{{ data?.host?.kernelVersion }}</span>
        </div>
      </div>

    </div>

    <!-- Cores Distribution + Disk Partitions Row -->
    <div class="grid grid-cols-1 lg:grid-cols-2 gap-6">
      
      <!-- CPU Core Breakdown -->
      <div class="card-base p-5">
        <div class="flex items-center justify-between mb-4">
          <h3 class="text-sm font-semibold text-neutral-900 dark:text-white flex items-center gap-2">
            <Cpu class="w-4 h-4 text-neutral-500" />
            CPU 核心分布 ({{ data?.cpu?.coresPercent?.length || 0 }} Cores)
          </h3>
          <span class="text-xs font-mono text-neutral-400 truncate max-w-[200px]">
            {{ data?.host?.cpuModel || 'CPU Processor' }}
          </span>
        </div>

        <div class="grid grid-cols-4 sm:grid-cols-6 md:grid-cols-8 gap-2.5">
          <div 
            v-for="(p, index) in data?.cpu?.coresPercent || []" 
            :key="index"
            class="flex flex-col items-center p-2 rounded-lg bg-neutral-50 dark:bg-neutral-950/60 border border-neutral-200/50 dark:border-neutral-800/50"
          >
            <span class="text-[10px] font-mono text-neutral-400">#{{ index }}</span>
            <div class="w-full bg-neutral-200 dark:bg-neutral-800 h-10 rounded my-1.5 relative flex items-end overflow-hidden">
              <div 
                class="w-full transition-all duration-300 rounded"
                :class="getProgressColor(p)"
                :style="{ height: `${Math.min(100, Math.max(4, p))}%` }"
              ></div>
            </div>
            <span class="text-[10px] font-mono font-semibold text-neutral-700 dark:text-neutral-300">{{ p.toFixed(0) }}%</span>
          </div>
        </div>
      </div>

      <!-- Disk Partitions -->
      <div class="card-base p-5">
        <div class="flex items-center justify-between mb-4">
          <h3 class="text-sm font-semibold text-neutral-900 dark:text-white flex items-center gap-2">
            <HardDrive class="w-4 h-4 text-neutral-500" />
            磁盘挂载点 ({{ data?.disks?.length || 0 }})
          </h3>
        </div>

        <div class="space-y-3.5 max-h-[260px] overflow-y-auto pr-1">
          <div 
            v-for="disk in data?.disks || []" 
            :key="disk.path"
            class="p-3 rounded-lg bg-neutral-50 dark:bg-neutral-950/60 border border-neutral-200/50 dark:border-neutral-800/50"
          >
            <div class="flex items-center justify-between text-xs mb-1.5">
              <div class="flex items-center gap-2">
                <span class="font-bold font-mono text-neutral-900 dark:text-white">{{ disk.path }}</span>
                <span class="text-[10px] font-mono text-neutral-400">({{ disk.device }})</span>
              </div>
              <div class="font-mono text-neutral-600 dark:text-neutral-300 font-medium">
                {{ formatBytes(disk.used) }} / {{ formatBytes(disk.total) }} ({{ disk.usedPercent.toFixed(1) }}%)
              </div>
            </div>

            <div class="w-full bg-neutral-200 dark:bg-neutral-800 h-1.5 rounded-full overflow-hidden">
              <div 
                class="h-full rounded-full transition-all duration-300"
                :class="getProgressColor(disk.usedPercent)"
                :style="{ width: `${Math.min(100, disk.usedPercent)}%` }"
              ></div>
            </div>
          </div>
        </div>
      </div>

    </div>

  </div>
</template>
