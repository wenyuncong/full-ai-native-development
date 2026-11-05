import { ref } from 'vue'

/**
 * 页面资源四态加载器：loading / empty / error / success
 * @param loader 异步加载函数，resolve 后 data 为空则进入 empty 态
 */
export function useAsyncState(loader, { immediate = true } = {}) {
  const state = ref('idle') // idle | loading | empty | error | success
  const data = ref(null)
  const error = ref(null)

  async function load() {
    state.value = 'loading'
    error.value = null
    try {
      const result = await loader()
      data.value = result
      state.value = isEmpty(result) ? 'empty' : 'success'
      return result
    } catch (err) {
      error.value = err
      state.value = 'error'
      return null
    }
  }

  function retry() {
    return load()
  }

  if (immediate) load()

  return { state, data, error, load, retry }
}

function isEmpty(result) {
  if (result === null || result === undefined) return true
  if (Array.isArray(result)) return result.length === 0
  if (typeof result === 'object') {
    if (Array.isArray(result.list) || Array.isArray(result.items)) {
      return (result.list || result.items).length === 0
    }
    return Object.keys(result).length === 0
  }
  return false
}

/**
 * 分页表格加载器：兼容契约分页响应 {list,total,page,pageSize} 与核心接口 {items}
 * @param loader ({page,pageSize,...filters}) => 归一化后的 {list,total}
 */
export function usePagedList(loader, { pageSize = 20, autoLoad = true } = {}) {
  const loading = ref(false)
  const error = ref(null)
  const list = ref([])
  const total = ref(0)
  const page = ref(1)
  const size = ref(pageSize)
  const filters = ref({})

  async function fetchData() {
    loading.value = true
    error.value = null
    try {
      const result = await loader({ page: page.value, pageSize: size.value, ...filters.value })
      const normalized = result && typeof result === 'object' && 'list' in result
        ? result
        : { list: Array.isArray(result) ? result : [], total: Array.isArray(result) ? result.length : 0 }
      list.value = normalized.list || []
      total.value = normalized.total ?? list.value.length
      return normalized
    } catch (err) {
      error.value = err
      list.value = []
      total.value = 0
      return null
    } finally {
      loading.value = false
    }
  }

  function handlePageChange(p) {
    page.value = p
    return fetchData()
  }

  function handleSizeChange(s) {
    size.value = s
    page.value = 1
    return fetchData()
  }

  function search(newFilters = {}) {
    filters.value = { ...newFilters }
    page.value = 1
    return fetchData()
  }

  function reset() {
    filters.value = {}
    page.value = 1
    return fetchData()
  }

  if (autoLoad) fetchData()

  return {
    loading, error, list, total, page, size, filters,
    fetchData, handlePageChange, handleSizeChange, search, reset
  }
}
