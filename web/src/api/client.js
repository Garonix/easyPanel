const API_BASE = '/api'
const TOKEN_KEY = 'easypanel_token'

// Auth Token Management
export function getAuthToken() {
  return localStorage.getItem(TOKEN_KEY) || ''
}

export function setAuthToken(token) {
  if (token) {
    localStorage.setItem(TOKEN_KEY, token)
  } else {
    localStorage.removeItem(TOKEN_KEY)
  }
}

export function clearAuthToken() {
  localStorage.removeItem(TOKEN_KEY)
}

// Unified API fetcher with token injection & 401 handling
export async function apiFetch(url, options = {}) {
  const token = getAuthToken()
  const headers = { ...(options.headers || {}) }

  if (token && !headers['Authorization']) {
    headers['Authorization'] = `Bearer ${token}`
  }

  const res = await fetch(url, { ...options, headers })

  if (res.status === 401) {
    clearAuthToken()
    window.dispatchEvent(new CustomEvent('easypanel_unauthorized'))
  }

  return res
}

// Auth APIs
export async function fetchAuthStatus() {
  const res = await apiFetch(`${API_BASE}/auth/status`)
  if (!res.ok) throw new Error('获取认证状态失败')
  return res.json()
}

export async function login(arg1, arg2 = false, arg3 = false) {
  let password = arg1
  let remember = arg2
  let username = ''
  if (typeof arg2 === 'string') {
    username = arg1
    password = arg2
    remember = arg3
  }
  const res = await fetch(`${API_BASE}/auth/login`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ username, password, remember })
  })
  const data = await res.json()
  if (!res.ok) throw new Error(data.error || '登录失败')
  if (data.token) {
    setAuthToken(data.token)
  }
  return data
}

export async function logout() {
  try {
    await apiFetch(`${API_BASE}/auth/logout`, { method: 'POST' })
  } catch (e) {}
  clearAuthToken()
}

export async function updatePassword(oldPassword, newPassword) {
  const res = await apiFetch(`${API_BASE}/auth/password`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ oldPassword, newPassword })
  })
  const data = await res.json()
  if (!res.ok) throw new Error(data.error || '修改密码失败')
  if (data.token) setAuthToken(data.token)
  return data
}

export async function toggleAuth(enabled, password = '') {
  const res = await apiFetch(`${API_BASE}/auth/toggle`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ enabled, password })
  })
  const data = await res.json()
  if (!res.ok) throw new Error(data.error || '切换安全访问失败')
  if (data.token) setAuthToken(data.token)
  return data
}

// System APIs
export async function fetchOverview() {
  const res = await apiFetch(`${API_BASE}/system/overview`)
  if (!res.ok) throw new Error('Failed to fetch system overview')
  return res.json()
}

export function listenSystemStream(onData, onError) {
  const token = getAuthToken()
  const url = token ? `${API_BASE}/system/stream?token=${encodeURIComponent(token)}` : `${API_BASE}/system/stream`
  const evtSource = new EventSource(url)
  evtSource.onmessage = (event) => {
    try {
      const data = JSON.parse(event.data)
      onData(data)
    } catch (e) {
      console.error('Failed to parse SSE data', e)
    }
  }
  evtSource.onerror = (err) => {
    if (onError) onError(err)
  }
  return () => evtSource.close()
}

export async function fetchPorts() {
  const res = await apiFetch(`${API_BASE}/ports`)
  if (!res.ok) throw new Error('Failed to fetch ports')
  return res.json()
}

export async function findAvailablePort(start = 9000, end = 9100) {
  const res = await apiFetch(`${API_BASE}/ports/find-available?start=${start}&end=${end}`)
  if (!res.ok) throw new Error('Failed to find available port')
  return res.json()
}

export function getTerminalWsUrl(type = 'host', containerId = '') {
  const loc = window.location
  const protocol = loc.protocol === 'https:' ? 'wss:' : 'ws:'
  const token = getAuthToken()
  const qToken = token ? `token=${encodeURIComponent(token)}` : ''

  if (type === 'container') {
    const sep = qToken ? `&${qToken}` : ''
    return `${protocol}//${loc.host}/api/docker/container/exec/ws?id=${containerId}${sep}`
  }
  return qToken ? `${protocol}//${loc.host}/api/terminal/ws?${qToken}` : `${protocol}//${loc.host}/api/terminal/ws`
}

export async function killProcess(pid, force = false) {
  const res = await apiFetch(`${API_BASE}/process/kill`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ pid: Number(pid), force })
  })
  const data = await res.json()
  if (!res.ok) throw new Error(data.error || 'Failed to kill process')
  return data
}

export async function fetchProcesses(sort = 'mem', limit = 100) {
  const res = await apiFetch(`${API_BASE}/processes?sort=${sort}&limit=${limit}`)
  if (!res.ok) throw new Error('Failed to fetch processes')
  return res.json()
}

export async function fetchProcessInspect(pid) {
  const res = await apiFetch(`${API_BASE}/process/inspect?pid=${pid}`)
  if (!res.ok) throw new Error('Failed to inspect process')
  return res.json()
}

export async function fetchDockerOverview() {
  const res = await apiFetch(`${API_BASE}/docker/overview`)
  if (!res.ok) throw new Error('Failed to fetch Docker info')
  return res.json()
}

export async function containerAction(id, action) {
  const res = await apiFetch(`${API_BASE}/docker/container/action`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ id, action })
  })
  const data = await res.json()
  if (!res.ok) throw new Error(data.error || `Failed to ${action} container`)
  return data
}

export async function stackAction(name, action) {
  const res = await apiFetch(`${API_BASE}/docker/stack/action`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ name, action })
  })
  const data = await res.json()
  if (!res.ok) throw new Error(data.error || `Failed to ${action} stack`)
  return data
}

export async function fetchScanPaths() {
  const res = await apiFetch(`${API_BASE}/docker/scan-paths`)
  if (!res.ok) throw new Error('Failed to fetch scan paths')
  return res.json()
}

export async function saveScanPaths(paths) {
  const res = await apiFetch(`${API_BASE}/docker/scan-paths`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ paths })
  })
  const data = await res.json()
  if (!res.ok) throw new Error(data.error || 'Failed to save scan paths')
  return data
}

export async function fetchContainerLogs(id, tail = 150) {
  const res = await apiFetch(`${API_BASE}/docker/container/logs?id=${id}&tail=${tail}`)
  if (!res.ok) throw new Error('Failed to fetch container logs')
  return res.json()
}

export function streamContainerLogs(id, tail = 200, onLine, onError) {
  const token = getAuthToken()
  let url = `${API_BASE}/docker/container/logs?id=${id}&tail=${tail}&stream=true`
  if (token) url += `&token=${encodeURIComponent(token)}`

  const evtSource = new EventSource(url)
  evtSource.onmessage = (event) => {
    try {
      const data = JSON.parse(event.data)
      if (data.line !== undefined) onLine(data.line)
    } catch (e) {
      console.error('Failed to parse log line', e)
    }
  }
  evtSource.onerror = (err) => {
    if (onError) onError(err)
  }
  return () => evtSource.close()
}

// Helpers
export function formatBytes(bytes, decimals = 1) {
  if (!bytes || bytes === 0) return '0 B'
  const k = 1024
  const dm = decimals < 0 ? 0 : decimals
  const sizes = ['B', 'KB', 'MB', 'GB', 'TB']
  const i = Math.floor(Math.log(bytes) / Math.log(k))
  return parseFloat((bytes / Math.pow(k, i)).toFixed(dm)) + ' ' + sizes[i]
}

export function formatRate(bytesPerSec) {
  if (!bytesPerSec || bytesPerSec <= 0) return '0 B/s'
  return formatBytes(bytesPerSec, 1) + '/s'
}

export function formatUptime(seconds) {
  if (!seconds) return '-'
  const days = Math.floor(seconds / (24 * 3600))
  const hours = Math.floor((seconds % (24 * 3600)) / 3600)
  const minutes = Math.floor((seconds % 3600) / 60)
  if (days > 0) return `${days}天 ${hours}小时`
  if (hours > 0) return `${hours}小时 ${minutes}分`
  return `${minutes}分钟`
}

// Settings API
export async function fetchSettings() {
  const res = await apiFetch(`${API_BASE}/system/settings`)
  if (!res.ok) throw new Error('Failed to fetch settings')
  return res.json()
}

export async function checkPortAvailability(port) {
  const res = await apiFetch(`${API_BASE}/system/settings/check-port?port=${port}`)
  if (!res.ok) throw new Error('Failed to check port')
  return res.json()
}

export async function updatePanelPort(port) {
  const res = await apiFetch(`${API_BASE}/system/settings/port`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ port: Number(port) })
  })
  const data = await res.json()
  if (!res.ok) throw new Error(data.error || 'Failed to update port')
  return data
}

// File Manager API
export async function fetchFileList(path = '/') {
  const res = await apiFetch(`${API_BASE}/files/list?path=${encodeURIComponent(path)}`)
  const data = await res.json()
  if (!res.ok) throw new Error(data.error || 'Failed to fetch directory')
  return data
}

export async function readFileContent(path) {
  const res = await apiFetch(`${API_BASE}/files/read?path=${encodeURIComponent(path)}`)
  const data = await res.json()
  if (!res.ok) {
    const err = new Error(data.message || data.error || 'Failed to read file')
    err.status = res.status
    err.payload = data
    throw err
  }
  return data
}

export async function saveFileContent(path, content) {
  const res = await apiFetch(`${API_BASE}/files/save`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ path, content })
  })
  const data = await res.json()
  if (!res.ok) throw new Error(data.error || 'Failed to save file')
  return data
}

export async function createFileItem(path, isDir = false) {
  const res = await apiFetch(`${API_BASE}/files/create`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ path, isDir })
  })
  const data = await res.json()
  if (!res.ok) throw new Error(data.error || 'Failed to create item')
  return data
}

export async function renameFileItem(oldPath, newPath) {
  const res = await apiFetch(`${API_BASE}/files/rename`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ oldPath, newPath })
  })
  const data = await res.json()
  if (!res.ok) throw new Error(data.error || 'Failed to rename item')
  return data
}

export async function deleteFileItems(paths) {
  const res = await apiFetch(`${API_BASE}/files/delete`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ paths: Array.isArray(paths) ? paths : [paths] })
  })
  const data = await res.json()
  if (!res.ok) throw new Error(data.error || 'Failed to delete items')
  return data
}

export async function chmodFileItem(path, mode) {
  const res = await apiFetch(`${API_BASE}/files/chmod`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ path, mode })
  })
  const data = await res.json()
  if (!res.ok) throw new Error(data.error || 'Failed to update permissions')
  return data
}

export async function chownFileItem(path, uid, gid) {
  const res = await apiFetch(`${API_BASE}/files/chown`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ path, uid: Number(uid), gid: Number(gid) })
  })
  const data = await res.json()
  if (!res.ok) throw new Error(data.error || 'Failed to update owner')
  return data
}

export async function uploadFileItem(dir, file) {
  const formData = new FormData()
  formData.append('dir', dir)
  formData.append('file', file)
  const res = await apiFetch(`${API_BASE}/files/upload`, {
    method: 'POST',
    body: formData
  })
  const data = await res.json()
  if (!res.ok) throw new Error(data.error || 'Failed to upload file')
  return data
}

export function getRawFileUrl(path) {
  const token = getAuthToken()
  let url = `${API_BASE}/files/raw?path=${encodeURIComponent(path)}`
  if (token) url += `&token=${encodeURIComponent(token)}`
  return url
}

export async function inspectArchive(path) {
  const res = await apiFetch(`${API_BASE}/files/archive/inspect?path=${encodeURIComponent(path)}`)
  const data = await res.json()
  if (!res.ok) throw new Error(data.error || 'Failed to inspect archive')
  return data
}

// Docker Extended APIs
export async function fetchDockerImages() {
  const res = await apiFetch(`${API_BASE}/docker/images`)
  if (!res.ok) throw new Error('Failed to fetch Docker images')
  return res.json()
}

export async function deleteDockerImage(id, force = false) {
  const res = await apiFetch(`${API_BASE}/docker/image?id=${encodeURIComponent(id)}&force=${force}`, {
    method: 'DELETE'
  })
  const data = await res.json()
  if (!res.ok) throw new Error(data.error || 'Failed to delete Docker image')
  return data
}

export async function pullDockerImage(image) {
  const res = await apiFetch(`${API_BASE}/docker/image/pull`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ image })
  })
  const data = await res.json()
  if (!res.ok) throw new Error(data.error || 'Failed to pull Docker image')
  return data
}

export async function pruneDockerImages(all = false) {
  const res = await apiFetch(`${API_BASE}/docker/images/prune?all=${all}`, {
    method: 'POST'
  })
  const data = await res.json()
  if (!res.ok) throw new Error(data.error || 'Failed to prune Docker images')
  return data
}

export async function fetchDockerVolumes() {
  const res = await apiFetch(`${API_BASE}/docker/volumes`)
  if (!res.ok) throw new Error('Failed to fetch Docker volumes')
  return res.json()
}

export async function deleteDockerVolume(name, force = false) {
  const res = await apiFetch(`${API_BASE}/docker/volume?name=${encodeURIComponent(name)}&force=${force}`, {
    method: 'DELETE'
  })
  const data = await res.json()
  if (!res.ok) throw new Error(data.error || 'Failed to delete Docker volume')
  return data
}

export async function pruneDockerVolumes() {
  const res = await apiFetch(`${API_BASE}/docker/volumes/prune`, {
    method: 'POST'
  })
  const data = await res.json()
  if (!res.ok) throw new Error(data.error || 'Failed to prune Docker volumes')
  return data
}

export async function fetchDockerNetworks() {
  const res = await apiFetch(`${API_BASE}/docker/networks`)
  if (!res.ok) throw new Error('Failed to fetch Docker networks')
  return res.json()
}

export async function deleteDockerNetwork(id) {
  const res = await apiFetch(`${API_BASE}/docker/network?id=${encodeURIComponent(id)}`, {
    method: 'DELETE'
  })
  const data = await res.json()
  if (!res.ok) throw new Error(data.error || 'Failed to delete Docker network')
  return data
}

export async function pruneDockerNetworks() {
  const res = await apiFetch(`${API_BASE}/docker/networks/prune`, {
    method: 'POST'
  })
  const data = await res.json()
  if (!res.ok) throw new Error(data.error || 'Failed to prune Docker networks')
  return data
}

export async function fetchDockerDiskUsage() {
  const res = await apiFetch(`${API_BASE}/docker/disk-usage`)
  if (!res.ok) throw new Error('Failed to fetch Docker disk usage')
  return res.json()
}

export async function pruneDockerSystem(allImages = false, volumes = false) {
  const res = await apiFetch(`${API_BASE}/docker/system/prune?all=${allImages}&volumes=${volumes}`, {
    method: 'POST'
  })
  const data = await res.json()
  if (!res.ok) throw new Error(data.error || 'Failed to prune Docker system')
  return data
}

// DevEnv & Package Hub API
export async function fetchDevEnvRuntimes() {
  const res = await apiFetch(`${API_BASE}/devenv/runtimes`)
  if (!res.ok) throw new Error('Failed to fetch fast runtimes')
  return res.json()
}

export async function fetchDevEnvEcosystem(id, refresh = false) {
  const q = new URLSearchParams({ id })
  if (refresh) q.set('refresh', 'true')
  const res = await apiFetch(`${API_BASE}/devenv/ecosystem?${q.toString()}`)
  if (!res.ok) throw new Error(`Failed to fetch ecosystem detail for ${id}`)
  return res.json()
}

export async function fetchDevEnvOverview(refresh = false) {
  const url = refresh ? `${API_BASE}/devenv/overview?refresh=true` : `${API_BASE}/devenv/overview`
  const res = await apiFetch(url)
  if (!res.ok) throw new Error('Failed to fetch dev environment overview')
  return res.json()
}

export async function cleanDevEnvCaches(targets) {
  const res = await apiFetch(`${API_BASE}/devenv/clean`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ targets })
  })
  const data = await res.json()
  if (!res.ok) throw new Error(data.error || 'Failed to clean caches')
  return data
}

export async function removeDevEnvVersion(category, version) {
  const res = await apiFetch(`${API_BASE}/devenv/version/remove`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ category, version })
  })
  const data = await res.json()
  if (!res.ok) throw new Error(data.error || 'Failed to remove version')
  return data
}

export async function fetchCachePackages(cacheId) {
  const res = await apiFetch(`${API_BASE}/devenv/cache/packages?id=${encodeURIComponent(cacheId)}`)
  const data = await res.json()
  if (!res.ok) throw new Error(data.error || 'Failed to inspect cache packages')
  return data
}

export async function deleteCachedPackage(cacheId, path) {
  const res = await apiFetch(`${API_BASE}/devenv/cache/package/delete`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ cacheId, path })
  })
  const data = await res.json()
  if (!res.ok) throw new Error(data.error || 'Failed to delete cached package')
  return data
}

export async function useDevEnvVersion(category, version) {
  const res = await apiFetch(`${API_BASE}/devenv/version/use`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ category, version })
  })
  const data = await res.json()
  if (!res.ok) throw new Error(data.error || 'Failed to switch version')
  return data
}

export async function actionDevEnvPackage(manager, action, name) {
  const res = await apiFetch(`${API_BASE}/devenv/package/action`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ manager, action, name })
  })
  const data = await res.json()
  if (!res.ok) throw new Error(data.error || 'Failed to execute package action')
  return data
}

export async function fetchDevEnvRegistries() {
  const res = await apiFetch(`${API_BASE}/devenv/registries`)
  const data = await res.json()
  if (!res.ok) throw new Error(data.error || 'Failed to fetch registries')
  return data
}

export async function setDevEnvRegistry(category, url) {
  const res = await apiFetch(`${API_BASE}/devenv/registry/set`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ category, url })
  })
  const data = await res.json()
  if (!res.ok) throw new Error(data.error || 'Failed to set registry')
  return data
}

export async function testDevEnvRegistry(url) {
  const res = await apiFetch(`${API_BASE}/devenv/registry/test`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ url })
  })
  const data = await res.json()
  if (!res.ok) throw new Error(data.error || 'Failed to test registry latency')
  return data
}

export async function fetchDevEnvVersionMeta(category) {
  const res = await apiFetch(`${API_BASE}/devenv/version/meta?category=${encodeURIComponent(category)}`)
  const data = await res.json()
  if (!res.ok) throw new Error(data.error || 'Failed to fetch version metadata')
  return data
}

export async function installDevEnvVersion(category, version) {
  const res = await apiFetch(`${API_BASE}/devenv/version/install`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ category, version })
  })
  const data = await res.json()
  if (!res.ok) throw new Error(data.error || 'Failed to install version')
  return data
}

export async function bootstrapDevEnvToolchain(category) {
  const res = await apiFetch(`${API_BASE}/devenv/toolchain/bootstrap`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ category })
  })
  const data = await res.json()
  if (!res.ok) throw new Error(data.error || 'Failed to bootstrap toolchain')
  return data
}

