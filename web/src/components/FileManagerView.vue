<script setup>
import { ref, computed, watch, onMounted, onActivated, onUnmounted, nextTick } from 'vue'
import { 
  Folder, 
  FileText, 
  FileCode, 
  File, 
  ChevronRight, 
  Plus, 
  Upload, 
  RefreshCw, 
  Edit3, 
  Info, 
  Trash2, 
  MoreVertical, 
  Check, 
  AlertCircle, 
  X, 
  Terminal, 
  Copy, 
  Save, 
  ArrowLeft, 
  FilePlus, 
  FolderPlus, 
  Shield, 
  Clock, 
  HardDrive,
  Sliders,
  Archive,
  Code
} from 'lucide-vue-next'
import { 
  fetchFileList, 
  readFileContent, 
  saveFileContent, 
  createFileItem, 
  renameFileItem, 
  deleteFileItems, 
  chmodFileItem, 
  uploadFileItem,
  formatBytes
} from '../api/client'

const emit = defineEmits(['notify', 'openTerminal'])

// Column container ref for auto-scrolling
const columnsContainerRef = ref(null)

// Column state: array of { path: string, items: Array, selectedPath: string, loading: boolean }
const columns = ref([])
const activeColumnIndex = ref(0)
const selectedItem = ref(null)

// Online Editor State
const isEditing = ref(false)
const editingFile = ref(null)
const editorContent = ref('')
const originalContent = ref('')
const isContentDirty = ref(false)
const isSavingFile = ref(false)
const isLoadingFile = ref(false)
const hasLocalDraft = ref(false)
const cursorLine = ref(1)
const cursorCol = ref(1)
let draftTimer = null

// Editor Elements Ref
const textareaRef = ref(null)
const lineNumbersGutterRef = ref(null)

const lineCount = computed(() => {
  if (!editorContent.value) return 1
  return Math.max(1, editorContent.value.split('\n').length)
})

const fileTypeBadge = computed(() => {
  if (!editingFile.value) return 'PLAIN TEXT'
  const ext = (editingFile.value.extension || '').toLowerCase()
  if (['.yaml', '.yml'].includes(ext)) return 'YAML'
  if (ext === '.json') return 'JSON'
  if (['.sh', '.bash', '.zsh'].includes(ext)) return 'SHELL'
  if (ext === '.go') return 'GO'
  if (ext === '.py') return 'PYTHON'
  if (['.js', '.ts'].includes(ext)) return 'JAVASCRIPT'
  if (ext === '.vue') return 'VUE'
  if (ext === '.sql') return 'SQL'
  if (ext === '.md') return 'MARKDOWN'
  if (['.conf', '.ini', '.env'].includes(ext)) return 'CONFIG'
  return 'TEXT'
})

const trackStyle = computed(() => {
  const n = columns.value.length
  if (n <= 4) {
    return {
      width: '100%',
      transform: 'translateX(0%)'
    }
  }
  const totalTrackWidth = n * 25
  const shiftPercentOfViewport = (n - 4) * 25
  const shiftPercentOfTrack = (shiftPercentOfViewport / totalTrackWidth) * 100
  return {
    width: `${totalTrackWidth}%`,
    transform: `translateX(-${shiftPercentOfTrack}%)`
  }
})

const columnStyle = computed(() => {
  const n = columns.value.length
  if (n === 1) {
    return { width: '100%', flex: '0 0 100%' }
  }
  if (n === 2) {
    return { width: '50%', flex: '0 0 50%' }
  }
  if (n === 3) {
    return { width: '33.333333%', flex: '0 0 33.333333%' }
  }
  const widthInTrack = 100 / n
  return {
    width: `${widthInTrack}%`,
    flex: `0 0 ${widthInTrack}%`
  }
})

// Modals
const showCreateModal = ref(false)
const createType = ref('file')
const createName = ref('')

const showRenameModal = ref(false)
const renameTarget = ref(null)
const renameNewName = ref('')

const showDeleteModal = ref(false)
const deleteTarget = ref(null)

const showPropsModal = ref(false)
const propsTarget = ref(null)
const permMatrix = ref({
  user: { r: true, w: true, x: false },
  group: { r: true, w: false, x: false },
  other: { r: true, w: false, x: false }
})

const showLargeFileModal = ref(false)
const largeFileTarget = ref(null)

const uploadFileInput = ref(null)

// Context Menu
const contextMenu = ref({
  show: false,
  x: 0,
  y: 0,
  item: null,
  colIndex: 0
})

const currentBreadcrumbs = computed(() => {
  if (columns.value.length === 0) return [{ name: '/', path: '/' }]
  const targetCol = columns.value[columns.value.length - 1]
  const p = targetCol.path || '/'
  if (p === '/') return [{ name: '根目录 (/)', path: '/' }]
  
  const segments = p.split('/').filter(Boolean)
  const crumbs = [{ name: '根目录 (/)', path: '/' }]
  let currentAccum = ''
  for (const seg of segments) {
    currentAccum += '/' + seg
    crumbs.push({ name: seg, path: currentAccum })
  }
  return crumbs
})

const currentActiveFolder = computed(() => {
  if (columns.value.length === 0) return '/'
  return columns.value[columns.value.length - 1].path || '/'
})

async function initRoot() {
  columns.value = []
  await openColumn('/', 0)
}

async function openColumn(path, index) {
  const cleanPath = path || '/'
  
  if (index < columns.value.length && columns.value[index]?.path === cleanPath) {
    columns.value = columns.value.slice(0, index + 1)
    activeColumnIndex.value = index
    try {
      const res = await fetchFileList(cleanPath)
      if (columns.value[index]) {
        columns.value[index].items = res.items || []
      }
    } catch (_) {}
    return
  }

  columns.value = columns.value.slice(0, index)

  const newCol = {
    path: cleanPath,
    items: [],
    selectedPath: '',
    loading: true
  }
  columns.value.push(newCol)
  const targetIndex = columns.value.length - 1
  activeColumnIndex.value = targetIndex

  try {
    const res = await fetchFileList(cleanPath)
    if (columns.value[targetIndex]) {
      columns.value[targetIndex].items = res.items || []
    }
  } catch (err) {
    emit('notify', { message: `读取目录失败: ${err.message}`, type: 'error' })
  } finally {
    if (columns.value[targetIndex]) {
      columns.value[targetIndex].loading = false
    }
  }
}

async function navigateToBreadcrumb(crumb, idx) {
  if (isEditing.value) {
    if (!exitEditor()) return
  }

  const cleanPath = crumb.path || '/'
  if (idx < columns.value.length && columns.value[idx]?.path === cleanPath) {
    columns.value = columns.value.slice(0, idx + 1)
    activeColumnIndex.value = idx
    try {
      const res = await fetchFileList(cleanPath)
      if (columns.value[idx]) {
        columns.value[idx].items = res.items || []
      }
    } catch (_) {}
    return
  }

  await openColumn(cleanPath, idx)
}

async function handleEditorSidebarItemClick(item) {
  if (item.isDir) {
    if (!exitEditor()) return
    const lastIndex = columns.value.length - 1
    if (lastIndex >= 0) {
      const col = columns.value[lastIndex]
      col.selectedPath = item.path
      selectedItem.value = item
      await openColumn(item.path, lastIndex + 1)
    }
  } else {
    await openEditor(item)
  }
}

async function handleItemClick(item, colIndex) {
  if (!item) return

  if (colIndex < columns.value.length - 1) {
    columns.value = columns.value.slice(0, colIndex + 1)
  }

  const col = columns.value[colIndex]
  col.selectedPath = item.path
  selectedItem.value = item
  activeColumnIndex.value = colIndex

  if (item.isDir) {
    await openColumn(item.path, colIndex + 1)
  } else {
    await openEditor(item)
  }
}

function handleItemDoubleClick(item, colIndex) {
  if (item.isDir) {
    handleItemClick(item, colIndex)
  } else {
    openEditor(item)
  }
}

async function openEditor(item) {
  if (!item || item.isDir) return

  if (item.size > 2 * 1024 * 1024) {
    largeFileTarget.value = item
    showLargeFileModal.value = true
    return
  }

  editingFile.value = item
  isEditing.value = true
  isLoadingFile.value = true
  editorContent.value = ''
  originalContent.value = ''
  isContentDirty.value = false
  hasLocalDraft.value = false
  cursorLine.value = 1
  cursorCol.value = 1

  try {
    const res = await readFileContent(item.path)
    editorContent.value = res.content || ''
    originalContent.value = res.content || ''

    const draftKey = `easypanel_draft_${item.path}`
    const savedDraft = localStorage.getItem(draftKey)
    if (savedDraft && savedDraft !== res.content) {
      hasLocalDraft.value = true
    }
  } catch (err) {
    if (err.payload && err.payload.error === 'FILE_TOO_LARGE') {
      largeFileTarget.value = item
      showLargeFileModal.value = true
      isEditing.value = false
    } else {
      emit('notify', { message: `无法读取文件: ${err.message}`, type: 'error' })
      isEditing.value = false
    }
  } finally {
    isLoadingFile.value = false
  }
}

function handleEditorInput() {
  isContentDirty.value = editorContent.value !== originalContent.value
  updateCursorPosition()
  
  if (draftTimer) clearTimeout(draftTimer)
  draftTimer = setTimeout(() => {
    if (editingFile.value) {
      const draftKey = `easypanel_draft_${editingFile.value.path}`
      if (isContentDirty.value) {
        localStorage.setItem(draftKey, editorContent.value)
      } else {
        localStorage.removeItem(draftKey)
      }
    }
  }, 500)
}

function updateCursorPosition() {
  if (!textareaRef.value) return
  const pos = textareaRef.value.selectionStart
  const textBefore = editorContent.value.substring(0, pos)
  const lines = textBefore.split('\n')
  cursorLine.value = lines.length
  cursorCol.value = lines[lines.length - 1].length + 1
}

function syncEditorGutterScroll() {
  if (textareaRef.value && lineNumbersGutterRef.value) {
    lineNumbersGutterRef.value.scrollTop = textareaRef.value.scrollTop
  }
}

function restoreDraft() {
  if (!editingFile.value) return
  const draftKey = `easypanel_draft_${editingFile.value.path}`
  const savedDraft = localStorage.getItem(draftKey)
  if (savedDraft) {
    editorContent.value = savedDraft
    isContentDirty.value = editorContent.value !== originalContent.value
    hasLocalDraft.value = false
    emit('notify', { message: '已恢复本地修改草稿', type: 'info' })
  }
}

function discardDraft() {
  if (!editingFile.value) return
  const draftKey = `easypanel_draft_${editingFile.value.path}`
  localStorage.removeItem(draftKey)
  hasLocalDraft.value = false
  emit('notify', { message: '已放弃本地草稿', type: 'info' })
}

async function handleSaveFile() {
  if (!editingFile.value) return
  isSavingFile.value = true
  try {
    await saveFileContent(editingFile.value.path, editorContent.value)
    originalContent.value = editorContent.value
    isContentDirty.value = false
    
    const draftKey = `easypanel_draft_${editingFile.value.path}`
    localStorage.removeItem(draftKey)
    hasLocalDraft.value = false

    emit('notify', { message: `文件已成功保存: ${editingFile.value.name}`, type: 'success' })
  } catch (err) {
    emit('notify', { message: `保存失败: ${err.message}`, type: 'error' })
  } finally {
    isSavingFile.value = false
  }
}

function exitEditor() {
  if (isContentDirty.value) {
    if (!confirm('当前有未保存的修改，退出后修改将暂存于本地草稿中，确定退出吗？')) {
      return false
    }
  }
  isEditing.value = false
  editingFile.value = null
  return true
}

function handleEditorKeydown(e) {
  if ((e.ctrlKey || e.metaKey) && e.key === 's') {
    e.preventDefault()
    handleSaveFile()
    return
  }
  if (e.key === 'Tab') {
    e.preventDefault()
    const textarea = e.target
    const start = textarea.selectionStart
    const end = textarea.selectionEnd
    editorContent.value = editorContent.value.substring(0, start) + '  ' + editorContent.value.substring(end)
    nextTick(() => {
      textarea.selectionStart = textarea.selectionEnd = start + 2
      updateCursorPosition()
    })
  }
}

function openContextMenu(e, item, colIndex) {
  e.preventDefault()
  contextMenu.value = {
    show: true,
    x: Math.min(e.clientX, window.innerWidth - 190),
    y: Math.min(e.clientY, window.innerHeight - 220),
    item,
    colIndex
  }
  selectedItem.value = item
}

function closeContextMenu() {
  contextMenu.value.show = false
}

function triggerCreate(type) {
  createType.value = type
  createName.value = ''
  showCreateModal.value = true
}

async function handleCreateSubmit() {
  if (!createName.value.trim()) return
  const destDir = currentActiveFolder.value
  const targetPath = (destDir.endsWith('/') ? destDir : destDir + '/') + createName.value.trim()
  
  try {
    await createFileItem(targetPath, createType.value === 'dir')
    emit('notify', { message: `创建成功: ${createName.value}`, type: 'success' })
    showCreateModal.value = false
    await refreshCurrentFolder()
  } catch (err) {
    emit('notify', { message: `创建失败: ${err.message}`, type: 'error' })
  }
}

function triggerRename(item) {
  const target = item || selectedItem.value
  if (!target) return
  renameTarget.value = target
  renameNewName.value = target.name
  showRenameModal.value = true
}

async function handleRenameSubmit() {
  if (!renameTarget.value || !renameNewName.value.trim()) return
  const parentDir = renameTarget.value.path.substring(0, renameTarget.value.path.lastIndexOf('/')) || '/'
  const newPath = (parentDir.endsWith('/') ? parentDir : parentDir + '/') + renameNewName.value.trim()

  try {
    await renameFileItem(renameTarget.value.path, newPath)
    emit('notify', { message: '重命名成功', type: 'success' })
    showRenameModal.value = false
    await refreshCurrentFolder()
  } catch (err) {
    emit('notify', { message: `重命名失败: ${err.message}`, type: 'error' })
  }
}

function triggerDelete(item) {
  const target = item || selectedItem.value
  if (!target) return
  deleteTarget.value = target
  showDeleteModal.value = true
}

async function handleDeleteSubmit() {
  if (!deleteTarget.value) return
  try {
    await deleteFileItems(deleteTarget.value.path)
    emit('notify', { message: `已删除: ${deleteTarget.value.name}`, type: 'success' })
    showDeleteModal.value = false
    selectedItem.value = null
    await refreshCurrentFolder()
  } catch (err) {
    emit('notify', { message: `删除失败: ${err.message}`, type: 'error' })
  }
}

function triggerProps(item) {
  const target = item || selectedItem.value
  if (!target) return
  propsTarget.value = target

  const octal = (target.octalMode || '0644').slice(-3)
  const u = parseInt(octal[0] || '6', 10)
  const g = parseInt(octal[1] || '4', 10)
  const o = parseInt(octal[2] || '4', 10)

  permMatrix.value = {
    user: { r: (u & 4) !== 0, w: (u & 2) !== 0, x: (u & 1) !== 0 },
    group: { r: (g & 4) !== 0, w: (g & 2) !== 0, x: (g & 1) !== 0 },
    other: { r: (o & 4) !== 0, w: (o & 2) !== 0, x: (o & 1) !== 0 }
  }

  showPropsModal.value = true
}

const computedOctalMode = computed(() => {
  const calc = (p) => (p.r ? 4 : 0) + (p.w ? 2 : 0) + (p.x ? 1 : 0)
  const u = calc(permMatrix.value.user)
  const g = calc(permMatrix.value.group)
  const o = calc(permMatrix.value.other)
  return `0${u}${g}${o}`
})

async function handleSavePermissions() {
  if (!propsTarget.value) return
  try {
    await chmodFileItem(propsTarget.value.path, computedOctalMode.value)
    emit('notify', { message: `权限已更新为 ${computedOctalMode.value}`, type: 'success' })
    showPropsModal.value = false
    await refreshCurrentFolder()
  } catch (err) {
    emit('notify', { message: `修改权限失败: ${err.message}`, type: 'error' })
  }
}

function triggerUpload() {
  if (uploadFileInput.value) {
    uploadFileInput.value.click()
  }
}

async function handleFileSelected(e) {
  const file = e.target.files?.[0]
  if (!file) return
  const destDir = currentActiveFolder.value

  try {
    await uploadFileItem(destDir, file)
    emit('notify', { message: `文件 ${file.name} 上传成功`, type: 'success' })
    await refreshCurrentFolder()
  } catch (err) {
    emit('notify', { message: `上传失败: ${err.message}`, type: 'error' })
  } finally {
    e.target.value = ''
  }
}

async function refreshCurrentFolder() {
  if (columns.value.length === 0) {
    await initRoot()
    return
  }
  const lastIndex = columns.value.length - 1
  const lastCol = columns.value[lastIndex]
  await openColumn(lastCol.path, lastIndex)
}

function copyTerminalViCommand(path) {
  const cmd = `vi "${path}"`
  navigator.clipboard.writeText(cmd).then(() => {
    emit('notify', { message: `已复制命令: ${cmd}`, type: 'success' })
  }).catch(() => {
    emit('notify', { message: `复制命令: ${cmd}`, type: 'info' })
  })
}

function formatDate(unixSec) {
  if (!unixSec) return '-'
  const d = new Date(unixSec * 1000)
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')} ${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`
}

function getFileIconMeta(item) {
  if (item.isDir) {
    return { icon: Folder, colorClass: 'text-amber-500 fill-amber-500/20' }
  }
  const ext = (item.extension || '').toLowerCase()
  if (['.yaml', '.yml'].includes(ext)) {
    return { icon: FileCode, colorClass: 'text-emerald-500' }
  }
  if (['.json', '.toml'].includes(ext)) {
    return { icon: FileCode, colorClass: 'text-amber-500' }
  }
  if (['.sh', '.bash', '.zsh'].includes(ext)) {
    return { icon: Terminal, colorClass: 'text-cyan-500' }
  }
  if (['.go', '.py', '.js', '.ts', '.vue', '.html', '.css', '.sql'].includes(ext)) {
    return { icon: FileCode, colorClass: 'text-blue-500' }
  }
  if (['.env', '.conf', '.ini', '.service'].includes(ext)) {
    return { icon: Sliders, colorClass: 'text-purple-500' }
  }
  if (['.tar', '.gz', '.zip', '.rar', '.7z'].includes(ext)) {
    return { icon: Archive, colorClass: 'text-rose-500' }
  }
  if (['.md', '.txt', '.log'].includes(ext)) {
    return { icon: FileText, colorClass: 'text-indigo-400' }
  }
  return { icon: File, colorClass: 'text-neutral-400' }
}

onMounted(() => {
  if (columns.value.length === 0) {
    initRoot()
  }
  window.addEventListener('click', closeContextMenu)
})

onActivated(() => {
  if (columns.value.length === 0) {
    initRoot()
  }
})

onUnmounted(() => {
  window.removeEventListener('click', closeContextMenu)
})
</script>

<template>
  <div class="space-y-4 font-sans">
    
    <div class="flex flex-col lg:flex-row items-stretch lg:items-center justify-between gap-3 bg-white dark:bg-neutral-900 p-3.5 rounded-2xl border border-neutral-200/80 dark:border-neutral-800/80 shadow-sm">
      
      <div class="flex items-center gap-1.5 overflow-x-auto py-1 max-w-full lg:max-w-2xl text-xs font-mono text-neutral-600 dark:text-neutral-300 no-scrollbar">
        <div class="w-6 h-6 rounded-lg bg-indigo-500/10 text-indigo-600 dark:text-indigo-400 flex items-center justify-center flex-shrink-0">
          <HardDrive class="w-3.5 h-3.5" />
        </div>
        <template v-for="(crumb, idx) in currentBreadcrumbs" :key="crumb.path">
          <button 
            @click="navigateToBreadcrumb(crumb, idx)"
            class="px-2 py-1 rounded-lg hover:bg-neutral-100 dark:hover:bg-neutral-800 hover:text-neutral-900 dark:hover:text-white transition-colors truncate max-w-[160px] cursor-pointer"
            :class="{ 'font-bold text-neutral-900 dark:text-white bg-neutral-100/60 dark:bg-neutral-800/60': idx === currentBreadcrumbs.length - 1 }"
          >
            {{ crumb.name }}
          </button>
          <ChevronRight v-if="idx < currentBreadcrumbs.length - 1" class="w-3.5 h-3.5 text-neutral-400 flex-shrink-0" />
        </template>
      </div>

      <div class="flex items-center gap-2 flex-wrap">
        
        <div class="relative group">
          <button 
            class="flex items-center gap-1.5 px-3.5 py-1.5 bg-neutral-900 text-white dark:bg-white dark:text-neutral-900 rounded-xl text-xs font-semibold hover:opacity-90 transition-opacity shadow-sm cursor-pointer"
          >
            <Plus class="w-3.5 h-3.5" />
            <span>新建</span>
          </button>
          <div class="absolute right-0 top-full mt-1.5 w-36 bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 rounded-xl shadow-xl py-1 z-30 hidden group-hover:block transition-all">
            <button 
              @click="triggerCreate('file')"
              class="w-full flex items-center gap-2 px-3 py-2 text-xs text-neutral-700 dark:text-neutral-300 hover:bg-neutral-100 dark:hover:bg-neutral-800 text-left cursor-pointer"
            >
              <FilePlus class="w-3.5 h-3.5 text-indigo-500" />
              <span>新建文件</span>
            </button>
            <button 
              @click="triggerCreate('dir')"
              class="w-full flex items-center gap-2 px-3 py-2 text-xs text-neutral-700 dark:text-neutral-300 hover:bg-neutral-100 dark:hover:bg-neutral-800 text-left cursor-pointer"
            >
              <FolderPlus class="w-3.5 h-3.5 text-amber-500" />
              <span>新建目录</span>
            </button>
          </div>
        </div>

        <button 
          @click="triggerUpload"
          class="flex items-center gap-1.5 px-3 py-1.5 bg-neutral-100 dark:bg-neutral-800 text-neutral-700 dark:text-neutral-300 rounded-xl text-xs font-medium hover:bg-neutral-200 dark:hover:bg-neutral-700 transition-colors cursor-pointer"
          title="上传文件到当前目录"
        >
          <Upload class="w-3.5 h-3.5 text-emerald-500" />
          <span>上传</span>
        </button>
        <input 
          ref="uploadFileInput" 
          type="file" 
          class="hidden" 
          @change="handleFileSelected" 
        />

        <button 
          @click="refreshCurrentFolder"
          class="p-2 bg-neutral-100 dark:bg-neutral-800 text-neutral-600 dark:text-neutral-300 rounded-xl hover:bg-neutral-200 dark:hover:bg-neutral-700 transition-colors cursor-pointer"
          title="刷新目录"
        >
          <RefreshCw class="w-3.5 h-3.5" />
        </button>

        <button 
          @click="openEditor(selectedItem)"
          :disabled="!selectedItem || selectedItem.isDir"
          class="flex items-center gap-1.5 px-3 py-1.5 bg-neutral-100 dark:bg-neutral-800 disabled:opacity-40 text-neutral-700 dark:text-neutral-300 rounded-xl text-xs font-medium hover:bg-neutral-200 dark:hover:bg-neutral-700 transition-colors cursor-pointer"
          title="在线编辑选中文件"
        >
          <Edit3 class="w-3.5 h-3.5 text-indigo-500" />
          <span>编辑</span>
        </button>

        <button 
          @click="triggerRename(null)"
          :disabled="!selectedItem"
          class="flex items-center gap-1.5 px-3 py-1.5 bg-neutral-100 dark:bg-neutral-800 disabled:opacity-40 text-neutral-700 dark:text-neutral-300 rounded-xl text-xs font-medium hover:bg-neutral-200 dark:hover:bg-neutral-700 transition-colors cursor-pointer"
          title="重命名选中项"
        >
          <Edit3 class="w-3.5 h-3.5" />
          <span>重命名</span>
        </button>

        <button 
          @click="triggerProps(null)"
          :disabled="!selectedItem"
          class="flex items-center gap-1.5 px-3 py-1.5 bg-neutral-100 dark:bg-neutral-800 disabled:opacity-40 text-neutral-700 dark:text-neutral-300 rounded-xl text-xs font-medium hover:bg-neutral-200 dark:hover:bg-neutral-700 transition-colors cursor-pointer"
          title="查看与修改权限属性"
        >
          <Info class="w-3.5 h-3.5 text-blue-500" />
          <span>属性</span>
        </button>

        <button 
          @click="triggerDelete(null)"
          :disabled="!selectedItem"
          class="flex items-center gap-1.5 px-3 py-1.5 bg-rose-50 dark:bg-rose-950/40 text-rose-600 dark:text-rose-400 disabled:opacity-40 border border-rose-200/60 dark:border-rose-800/60 rounded-xl text-xs font-medium hover:bg-rose-100 dark:hover:bg-rose-900/60 transition-colors cursor-pointer"
          title="删除选中项"
        >
          <Trash2 class="w-3.5 h-3.5" />
          <span>删除</span>
        </button>
      </div>
    </div>

    <div class="card-base overflow-hidden bg-white dark:bg-neutral-900 border border-neutral-200/80 dark:border-neutral-800/80 rounded-2xl h-[calc(100vh-210px)] min-h-[520px] shadow-sm relative">
      
      <!-- MODE B: Track-Level Sliding Miller Columns (Base Layer) -->
      <div class="h-full w-full overflow-hidden relative bg-white dark:bg-neutral-900">
        <div 
          class="flex h-full transition-all duration-450 ease-[cubic-bezier(0.2,0.9,0.2,1)] divide-x divide-neutral-200/80 dark:divide-neutral-800/80"
          :style="trackStyle"
        >
          <div 
            v-for="(col, index) in columns" 
            :key="col.path"
            class="h-full flex flex-col flex-shrink-0 overflow-hidden bg-white dark:bg-neutral-900 transition-all duration-450 ease-[cubic-bezier(0.2,0.9,0.2,1)]"
            :style="columnStyle"
          >
            <div class="p-3.5 border-b border-neutral-200/80 dark:border-neutral-800/80 flex items-center justify-between bg-neutral-50/60 dark:bg-neutral-950/50 flex-shrink-0">
              <span class="text-xs font-bold text-neutral-800 dark:text-neutral-200 truncate">
                {{ col.path === '/' ? '根目录 (/)' : col.path.split('/').pop() }}
              </span>
              <span class="text-[10px] font-mono px-2 py-0.5 rounded-full bg-neutral-200/70 dark:bg-neutral-800 text-neutral-600 dark:text-neutral-400 font-semibold flex-shrink-0">
                {{ col.items.length }} 项
              </span>
            </div>

            <div class="flex-1 overflow-y-auto p-2 space-y-1 custom-scrollbar">
              <div v-if="col.loading" class="p-6 text-center text-xs text-neutral-400">
                <RefreshCw class="w-5 h-5 animate-spin mx-auto mb-2 text-indigo-500" />
                <span>加载中...</span>
              </div>

              <div v-else-if="col.items.length === 0" class="p-8 text-center text-xs text-neutral-400">
                <Folder class="w-8 h-8 mx-auto mb-2 text-neutral-300 dark:text-neutral-700 stroke-1" />
                <span>空目录</span>
              </div>

              <div
                v-else
                v-for="item in col.items"
                :key="item.path"
                @click="handleItemClick(item, index)"
                @dblclick="handleItemDoubleClick(item, index)"
                @contextmenu="openContextMenu($event, item, index)"
                class="group flex items-center justify-between px-3 py-2 rounded-xl text-xs cursor-pointer select-none border border-transparent hover:bg-neutral-100/80 dark:hover:bg-neutral-800/60"
                :class="col.selectedPath === item.path 
                  ? 'bg-indigo-500/10 dark:bg-indigo-500/15 text-indigo-600 dark:text-indigo-400 font-semibold border-indigo-500/20' 
                  : 'text-neutral-700 dark:text-neutral-300'"
              >
                <div class="flex items-center gap-2.5 min-w-0 pr-2">
                  <component 
                    :is="getFileIconMeta(item).icon" 
                    class="w-4 h-4 flex-shrink-0" 
                    :class="getFileIconMeta(item).colorClass" 
                  />
                  <span class="truncate">{{ item.name }}</span>
                </div>

                <div class="flex items-center gap-2 flex-shrink-0">
                  <span v-if="!item.isDir" class="text-[10px] text-neutral-400 font-mono">
                    {{ formatBytes(item.size) }}
                  </span>
                  <ChevronRight 
                    v-if="item.isDir" 
                    class="w-3.5 h-3.5" 
                    :class="col.selectedPath === item.path ? 'text-indigo-500' : 'text-neutral-400'"
                  />
                  <button 
                    @click.stop="openContextMenu($event, item, index)" 
                    class="opacity-0 group-hover:opacity-100 p-1 hover:bg-neutral-200 dark:hover:bg-neutral-700 rounded-lg transition-opacity"
                  >
                    <MoreVertical class="w-3 h-3 text-neutral-400" />
                  </button>
                </div>
              </div>
            </div>

          </div>
        </div>
      </div>

      <!-- MODE A: Online File Editor (Sliding Top Layer) -->
      <div 
        class="absolute inset-0 z-20 flex h-full w-full bg-white dark:bg-neutral-900 transition-transform duration-450 ease-[cubic-bezier(0.2,0.9,0.2,1)]"
        :class="isEditing ? 'translate-x-0 pointer-events-auto' : 'translate-x-full pointer-events-none'"
      >
        <!-- Left 1 Column: Sibling File Tree -->
        <div class="w-1/4 min-w-[240px] max-w-[320px] border-r border-neutral-200/80 dark:border-neutral-800/80 flex flex-col h-full bg-neutral-50/50 dark:bg-neutral-950/40">
          <div class="p-3.5 border-b border-neutral-200/80 dark:border-neutral-800/80 flex items-center justify-between">
            <span class="text-xs font-bold text-neutral-800 dark:text-neutral-200 truncate">
              {{ currentActiveFolder }}
            </span>
            <button 
              @click="exitEditor" 
              class="p-1 rounded-lg text-neutral-400 hover:text-neutral-700 dark:hover:text-neutral-200 hover:bg-neutral-200/60 dark:hover:bg-neutral-800 transition-colors cursor-pointer"
              title="返回文件树"
            >
              <ArrowLeft class="w-4 h-4" />
            </button>
          </div>

          <div class="flex-1 overflow-y-auto p-2 space-y-1 custom-scrollbar">
            <template v-if="columns.length > 0">
              <div 
                v-for="item in columns[columns.length - 1].items" 
                :key="item.path"
                @click="handleEditorSidebarItemClick(item)"
                class="flex items-center gap-2.5 px-3 py-2 rounded-xl text-xs transition-colors duration-150 cursor-pointer"
                :class="editingFile && editingFile.path === item.path 
                  ? 'bg-indigo-500/10 dark:bg-indigo-500/15 text-indigo-600 dark:text-indigo-400 font-semibold' 
                  : 'text-neutral-600 dark:text-neutral-400 hover:bg-neutral-100 dark:hover:bg-neutral-800/60'"
              >
                <component 
                  :is="getFileIconMeta(item).icon" 
                  class="w-4 h-4 flex-shrink-0" 
                  :class="getFileIconMeta(item).colorClass" 
                />
                <span class="truncate">{{ item.name }}</span>
              </div>
            </template>
          </div>
        </div>

        <!-- Right 3 Columns: Code Editor Area -->
        <div class="flex-1 flex flex-col h-full overflow-hidden bg-white dark:bg-neutral-900">
          
          <div class="px-5 py-3 border-b border-neutral-200/80 dark:border-neutral-800/80 flex items-center justify-between bg-neutral-50/60 dark:bg-neutral-950/60 backdrop-blur-sm">
            <div class="flex items-center gap-2.5 min-w-0">
              <div class="w-7 h-7 rounded-lg bg-indigo-500/10 text-indigo-600 dark:text-indigo-400 flex items-center justify-center flex-shrink-0">
                <Code class="w-4 h-4" />
              </div>
              <span class="font-bold text-xs text-neutral-900 dark:text-white font-mono truncate">
                {{ editingFile?.name }}
              </span>
              <span 
                v-if="isContentDirty" 
                class="inline-flex items-center px-1.5 py-0.5 rounded text-[10px] font-mono bg-amber-500/10 text-amber-600 dark:text-amber-400 border border-amber-500/20"
              >
                未保存
              </span>
              <span class="text-[11px] text-neutral-400 font-mono">
                {{ formatBytes(editingFile?.size || 0) }}
              </span>
            </div>

            <div class="flex items-center gap-2">
              <button 
                @click="exitEditor"
                class="px-3.5 py-1.5 text-xs rounded-xl text-neutral-600 dark:text-neutral-300 hover:bg-neutral-100 dark:hover:bg-neutral-800 transition-colors cursor-pointer"
              >
                退出
              </button>
              <button 
                @click="handleSaveFile"
                :disabled="isSavingFile"
                class="flex items-center gap-1.5 px-4 py-1.5 text-xs rounded-xl bg-indigo-600 hover:bg-indigo-500 text-white font-semibold shadow-sm transition-colors cursor-pointer"
              >
                <RefreshCw v-if="isSavingFile" class="w-3.5 h-3.5 animate-spin" />
                <Save v-else class="w-3.5 h-3.5" />
                <span>保存 (Ctrl+S)</span>
              </button>
            </div>
          </div>

          <div v-if="hasLocalDraft" class="px-5 py-2 bg-amber-500/10 border-b border-amber-500/20 flex items-center justify-between text-xs text-amber-700 dark:text-amber-400">
            <div class="flex items-center gap-2">
              <AlertCircle class="w-4 h-4" />
              <span>检测到本地未保存的修改草稿</span>
            </div>
            <div class="flex items-center gap-2.5">
              <button @click="restoreDraft" class="font-bold underline hover:opacity-80 cursor-pointer">恢复草稿</button>
              <button @click="discardDraft" class="text-neutral-500 hover:text-neutral-700 dark:hover:text-neutral-300 cursor-pointer">放弃</button>
            </div>
          </div>

          <div v-if="isLoadingFile" class="flex-1 flex flex-col items-center justify-center text-neutral-400 bg-neutral-50/30 dark:bg-neutral-950/20">
            <RefreshCw class="w-8 h-8 animate-spin text-indigo-500 mb-2.5" />
            <span class="text-xs font-semibold text-neutral-700 dark:text-neutral-300">正在加载文件内容...</span>
            <span class="text-[11px] text-neutral-400 font-mono mt-1">{{ editingFile?.path }}</span>
          </div>

          <div v-else class="flex-1 flex h-full overflow-hidden relative">
            <div 
              ref="lineNumbersGutterRef"
              class="py-4 pl-3.5 pr-2.5 text-right font-mono text-[11px] text-neutral-400 dark:text-neutral-500 select-none bg-neutral-50/70 dark:bg-neutral-950/60 border-r border-neutral-200/80 dark:border-neutral-800/80 overflow-hidden min-w-[44px]"
            >
              <div v-for="n in lineCount" :key="n" class="leading-6">{{ n }}</div>
            </div>
            
            <textarea
              ref="textareaRef"
              v-model="editorContent"
              @input="handleEditorInput"
              @keydown="handleEditorKeydown"
              @scroll="syncEditorGutterScroll"
              @click="updateCursorPosition"
              @keyup="updateCursorPosition"
              @select="updateCursorPosition"
              spellcheck="false"
              class="flex-1 h-full p-4 bg-transparent font-mono text-xs text-neutral-900 dark:text-neutral-100 resize-none focus:outline-none leading-6 tracking-tight selection:bg-indigo-500/20 whitespace-pre overflow-auto custom-scrollbar"
              placeholder="文件内容为空..."
            ></textarea>
          </div>

          <div class="px-5 py-2 border-t border-neutral-200/80 dark:border-neutral-800/80 bg-neutral-50/50 dark:bg-neutral-950/50 flex items-center justify-between text-[11px] font-mono text-neutral-500 dark:text-neutral-400">
            <div class="flex items-center gap-3">
              <span>第 {{ cursorLine }} 行，第 {{ cursorCol }} 列</span>
              <span>·</span>
              <span>共 {{ lineCount }} 行</span>
              <span>·</span>
              <span>{{ formatBytes(editorContent.length) }}</span>
            </div>
            <div class="flex items-center gap-3">
              <span class="px-1.5 py-0.5 rounded bg-neutral-200/60 dark:bg-neutral-800 text-[10px] font-bold text-neutral-600 dark:text-neutral-300">
                {{ fileTypeBadge }}
              </span>
              <span>UTF-8</span>
              <span>LF</span>
            </div>
          </div>

        </div>

      </div>

    </div>

    <div 
      v-if="contextMenu.show"
      :style="{ left: contextMenu.x + 'px', top: contextMenu.y + 'px' }"
      class="fixed z-50 w-48 bg-white dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 rounded-2xl shadow-2xl py-1.5 text-xs font-sans animate-scale-in"
    >
      <button 
        v-if="!contextMenu.item?.isDir"
        @click="openEditor(contextMenu.item)"
        class="w-full flex items-center gap-2.5 px-3.5 py-2 text-neutral-700 dark:text-neutral-300 hover:bg-neutral-100 dark:hover:bg-neutral-800 text-left cursor-pointer"
      >
        <Edit3 class="w-3.5 h-3.5 text-indigo-500" />
        <span>在线编辑</span>
      </button>
      <button 
        @click="triggerProps(contextMenu.item)"
        class="w-full flex items-center gap-2.5 px-3.5 py-2 text-neutral-700 dark:text-neutral-300 hover:bg-neutral-100 dark:hover:bg-neutral-800 text-left cursor-pointer"
      >
        <Info class="w-3.5 h-3.5 text-blue-500" />
        <span>查看属性 / 权限</span>
      </button>
      <button 
        @click="triggerRename(contextMenu.item)"
        class="w-full flex items-center gap-2.5 px-3.5 py-2 text-neutral-700 dark:text-neutral-300 hover:bg-neutral-100 dark:hover:bg-neutral-800 text-left cursor-pointer"
      >
        <Edit3 class="w-3.5 h-3.5 text-amber-500" />
        <span>重命名</span>
      </button>
      <div class="my-1 border-t border-neutral-100 dark:border-neutral-800"></div>
      <button 
        @click="triggerDelete(contextMenu.item)"
        class="w-full flex items-center gap-2.5 px-3.5 py-2 text-rose-600 dark:text-rose-400 hover:bg-rose-50 dark:hover:bg-rose-950/50 text-left cursor-pointer font-medium"
      >
        <Trash2 class="w-3.5 h-3.5" />
        <span>删除</span>
      </button>
    </div>

    <div v-if="showCreateModal" class="fixed inset-0 z-50 flex items-center justify-center p-4">
      <div class="fixed inset-0 bg-black/60 backdrop-blur-sm" @click="showCreateModal = false"></div>
      <div class="relative w-full max-w-sm card-base bg-white dark:bg-neutral-900 p-6 rounded-2xl shadow-2xl border border-neutral-200 dark:border-neutral-800 z-10 text-xs">
        <h3 class="font-bold text-sm text-neutral-900 dark:text-white mb-4 flex items-center gap-2">
          <component :is="createType === 'dir' ? FolderPlus : FilePlus" class="w-4 h-4 text-indigo-500" />
          <span>{{ createType === 'dir' ? '新建目录' : '新建文件' }}</span>
        </h3>
        <form @submit.prevent="handleCreateSubmit" class="space-y-4">
          <div>
            <label class="block text-neutral-500 dark:text-neutral-400 mb-1.5">名称</label>
            <input 
              v-model="createName" 
              type="text" 
              required 
              autofocus
              placeholder="请输入名称..."
              class="w-full px-3.5 py-2.5 rounded-xl bg-neutral-50 dark:bg-neutral-950 border border-neutral-200 dark:border-neutral-800 text-neutral-900 dark:text-white font-mono text-xs focus:outline-none focus:ring-1 focus:ring-indigo-500"
            />
          </div>
          <div class="flex justify-end gap-2 pt-2">
            <button type="button" @click="showCreateModal = false" class="px-4 py-2 rounded-xl text-neutral-600 dark:text-neutral-300 hover:bg-neutral-100 dark:hover:bg-neutral-800 cursor-pointer">取消</button>
            <button type="submit" class="px-5 py-2 bg-indigo-600 hover:bg-indigo-500 text-white font-semibold rounded-xl shadow-sm cursor-pointer">创建</button>
          </div>
        </form>
      </div>
    </div>

    <div v-if="showRenameModal" class="fixed inset-0 z-50 flex items-center justify-center p-4">
      <div class="fixed inset-0 bg-black/60 backdrop-blur-sm" @click="showRenameModal = false"></div>
      <div class="relative w-full max-w-sm card-base bg-white dark:bg-neutral-900 p-6 rounded-2xl shadow-2xl border border-neutral-200 dark:border-neutral-800 z-10 text-xs">
        <h3 class="font-bold text-sm text-neutral-900 dark:text-white mb-4">重命名</h3>
        <form @submit.prevent="handleRenameSubmit" class="space-y-4">
          <div>
            <label class="block text-neutral-500 dark:text-neutral-400 mb-1.5">新名称</label>
            <input 
              v-model="renameNewName" 
              type="text" 
              required 
              autofocus
              class="w-full px-3.5 py-2.5 rounded-xl bg-neutral-50 dark:bg-neutral-950 border border-neutral-200 dark:border-neutral-800 text-neutral-900 dark:text-white font-mono text-xs focus:outline-none focus:ring-1 focus:ring-indigo-500"
            />
          </div>
          <div class="flex justify-end gap-2 pt-2">
            <button type="button" @click="showRenameModal = false" class="px-4 py-2 rounded-xl text-neutral-600 dark:text-neutral-300 hover:bg-neutral-100 dark:hover:bg-neutral-800 cursor-pointer">取消</button>
            <button type="submit" class="px-5 py-2 bg-indigo-600 hover:bg-indigo-500 text-white font-semibold rounded-xl shadow-sm cursor-pointer">保存</button>
          </div>
        </form>
      </div>
    </div>

    <div v-if="showDeleteModal" class="fixed inset-0 z-50 flex items-center justify-center p-4">
      <div class="fixed inset-0 bg-black/60 backdrop-blur-sm" @click="showDeleteModal = false"></div>
      <div class="relative w-full max-w-sm card-base bg-white dark:bg-neutral-900 p-6 rounded-2xl shadow-2xl border border-neutral-200 dark:border-neutral-800 z-10 text-xs space-y-4">
        <h3 class="font-bold text-sm text-rose-600 dark:text-rose-400 flex items-center gap-2">
          <Trash2 class="w-4 h-4" />
          <span>确认删除</span>
        </h3>
        <p class="text-neutral-600 dark:text-neutral-300 leading-relaxed">
          确定要永久删除以下项目吗？此操作无法撤销。
        </p>
        <div class="p-3 bg-neutral-100 dark:bg-neutral-950 rounded-xl font-mono text-[11px] text-neutral-800 dark:text-neutral-200 truncate">
          {{ deleteTarget?.path }}
        </div>
        <div class="flex justify-end gap-2 pt-2">
          <button type="button" @click="showDeleteModal = false" class="px-4 py-2 rounded-xl text-neutral-600 dark:text-neutral-300 hover:bg-neutral-100 dark:hover:bg-neutral-800 cursor-pointer">取消</button>
          <button type="button" @click="handleDeleteSubmit" class="px-5 py-2 bg-rose-600 hover:bg-rose-500 text-white font-semibold rounded-xl shadow-sm cursor-pointer">确认删除</button>
        </div>
      </div>
    </div>

    <div v-if="showPropsModal" class="fixed inset-0 z-50 flex items-center justify-center p-4">
      <div class="fixed inset-0 bg-black/60 backdrop-blur-sm" @click="showPropsModal = false"></div>
      <div class="relative w-full max-w-md card-base bg-white dark:bg-neutral-900 p-6 rounded-2xl shadow-2xl border border-neutral-200 dark:border-neutral-800 z-10 text-xs space-y-4 font-sans">
        
        <div class="flex items-center justify-between pb-3 border-b border-neutral-100 dark:border-neutral-800">
          <h3 class="font-bold text-sm text-neutral-900 dark:text-white flex items-center gap-2">
            <Info class="w-4 h-4 text-indigo-500" />
            <span>项目属性与权限</span>
          </h3>
          <button @click="showPropsModal = false" class="p-1 text-neutral-400 hover:text-neutral-600 dark:hover:text-neutral-200">
            <X class="w-4 h-4" />
          </button>
        </div>

        <div class="grid grid-cols-2 gap-2.5 p-3.5 bg-neutral-50 dark:bg-neutral-950 rounded-xl font-mono text-[11px]">
          <div>
            <span class="text-neutral-400">名称: </span>
            <span class="text-neutral-800 dark:text-neutral-200 font-bold truncate">{{ propsTarget?.name }}</span>
          </div>
          <div>
            <span class="text-neutral-400">大小: </span>
            <span class="text-neutral-800 dark:text-neutral-200">{{ formatBytes(propsTarget?.size || 0) }}</span>
          </div>
          <div>
            <span class="text-neutral-400">所有者: </span>
            <span class="text-neutral-800 dark:text-neutral-200">{{ propsTarget?.owner }} ({{ propsTarget?.uid }}:{{ propsTarget?.gid }})</span>
          </div>
          <div>
            <span class="text-neutral-400">修改时间: </span>
            <span class="text-neutral-800 dark:text-neutral-200">{{ formatDate(propsTarget?.modTime) }}</span>
          </div>
          <div class="col-span-2">
            <span class="text-neutral-400">绝对路径: </span>
            <span class="text-neutral-800 dark:text-neutral-200 truncate">{{ propsTarget?.path }}</span>
          </div>
        </div>

        <div>
          <div class="flex items-center justify-between mb-2.5">
            <label class="font-semibold text-neutral-800 dark:text-neutral-200 flex items-center gap-1.5">
              <Shield class="w-3.5 h-3.5 text-indigo-500" />
              <span>POSIX 权限矩阵</span>
            </label>
            <span class="font-mono text-indigo-600 dark:text-indigo-400 font-bold bg-indigo-500/10 px-2 py-0.5 rounded-md">
              {{ computedOctalMode }} ({{ propsTarget?.mode }})
            </span>
          </div>

          <div class="grid grid-cols-4 gap-2 text-center p-3.5 bg-neutral-50 dark:bg-neutral-950 rounded-xl border border-neutral-200/60 dark:border-neutral-800/60">
            <div class="font-semibold text-neutral-400 text-[10px]">角色</div>
            <div class="font-semibold text-neutral-400 text-[10px]">读取 (r)</div>
            <div class="font-semibold text-neutral-400 text-[10px]">写入 (w)</div>
            <div class="font-semibold text-neutral-400 text-[10px]">执行 (x)</div>

            <div class="text-left font-medium text-neutral-700 dark:text-neutral-300">所有者</div>
            <div><input type="checkbox" v-model="permMatrix.user.r" class="rounded accent-indigo-600" /></div>
            <div><input type="checkbox" v-model="permMatrix.user.w" class="rounded accent-indigo-600" /></div>
            <div><input type="checkbox" v-model="permMatrix.user.x" class="rounded accent-indigo-600" /></div>

            <div class="text-left font-medium text-neutral-700 dark:text-neutral-300">用户组</div>
            <div><input type="checkbox" v-model="permMatrix.group.r" class="rounded accent-indigo-600" /></div>
            <div><input type="checkbox" v-model="permMatrix.group.w" class="rounded accent-indigo-600" /></div>
            <div><input type="checkbox" v-model="permMatrix.group.x" class="rounded accent-indigo-600" /></div>

            <div class="text-left font-medium text-neutral-700 dark:text-neutral-300">公共</div>
            <div><input type="checkbox" v-model="permMatrix.other.r" class="rounded accent-indigo-600" /></div>
            <div><input type="checkbox" v-model="permMatrix.other.w" class="rounded accent-indigo-600" /></div>
            <div><input type="checkbox" v-model="permMatrix.other.x" class="rounded accent-indigo-600" /></div>
          </div>
        </div>

        <div class="flex justify-end gap-2 pt-3 border-t border-neutral-100 dark:border-neutral-800">
          <button type="button" @click="showPropsModal = false" class="px-4 py-2 rounded-xl text-neutral-600 dark:text-neutral-300 hover:bg-neutral-100 dark:hover:bg-neutral-800 cursor-pointer">取消</button>
          <button type="button" @click="handleSavePermissions" class="px-5 py-2 bg-indigo-600 hover:bg-indigo-500 text-white font-semibold rounded-xl shadow-sm cursor-pointer">保存权限</button>
        </div>

      </div>
    </div>

    <div v-if="showLargeFileModal" class="fixed inset-0 z-50 flex items-center justify-center p-4">
      <div class="fixed inset-0 bg-black/60 backdrop-blur-sm" @click="showLargeFileModal = false"></div>
      <div class="relative w-full max-w-sm card-base bg-white dark:bg-neutral-900 p-6 rounded-2xl shadow-2xl border border-neutral-200 dark:border-neutral-800 z-10 text-xs space-y-4">
        <h3 class="font-bold text-sm text-amber-600 dark:text-amber-400 flex items-center gap-2">
          <AlertCircle class="w-4 h-4" />
          <span>文件过大</span>
        </h3>
        <p class="text-neutral-600 dark:text-neutral-300 leading-relaxed">
          该文件大小为 <span class="font-mono font-bold">{{ formatBytes(largeFileTarget?.size || 0) }}</span>，已超过浏览器在线编辑上限 (2 MB)。为避免卡顿，建议使用终端进行编辑。
        </p>
        <div class="p-3 bg-neutral-100 dark:bg-neutral-950 rounded-xl font-mono text-[11px] text-neutral-800 dark:text-neutral-200 break-all">
          vi "{{ largeFileTarget?.path }}"
        </div>
        <div class="flex justify-end gap-2 pt-2">
          <button type="button" @click="showLargeFileModal = false" class="px-4 py-2 rounded-xl text-neutral-600 dark:text-neutral-300 hover:bg-neutral-100 dark:hover:bg-neutral-800 cursor-pointer">取消</button>
          <button 
            type="button" 
            @click="copyTerminalViCommand(largeFileTarget?.path); showLargeFileModal = false" 
            class="flex items-center gap-1.5 px-4 py-2 bg-indigo-600 hover:bg-indigo-500 text-white font-semibold rounded-xl shadow-sm cursor-pointer"
          >
            <Copy class="w-3.5 h-3.5" />
            <span>复制编辑命令</span>
          </button>
        </div>
      </div>
    </div>

  </div>
</template>

<style scoped>
.duration-450 {
  transition-duration: 450ms;
}

@keyframes scaleIn {
  from {
    opacity: 0;
    transform: scale(0.95);
  }
  to {
    opacity: 1;
    transform: scale(1);
  }
}

.animate-scale-in {
  animation: scaleIn 0.15s cubic-bezier(0.16, 1, 0.3, 1) forwards;
}

.custom-scrollbar::-webkit-scrollbar {
  width: 5px;
  height: 5px;
}

.custom-scrollbar::-webkit-scrollbar-track {
  background: transparent;
}

.custom-scrollbar::-webkit-scrollbar-thumb {
  background: rgba(156, 163, 175, 0.3);
  border-radius: 4px;
}

.custom-scrollbar::-webkit-scrollbar-thumb:hover {
  background: rgba(156, 163, 175, 0.5);
}

.no-scrollbar::-webkit-scrollbar {
  display: none;
}
.no-scrollbar {
  -ms-overflow-style: none;
  scrollbar-width: none;
}
</style>
