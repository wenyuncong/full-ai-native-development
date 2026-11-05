import { ref, reactive, computed } from 'vue'

// 读取点号路径的嵌套字段（如 "row.a.b"）。
function getField(row, path) {
  if (path == null || path === '') return undefined
  if (!path.includes('.')) return row[path]
  return path.split('.').reduce((acc, key) => (acc == null ? undefined : acc[key]), row)
}

function toText(value) {
  if (value == null) return ''
  if (typeof value === 'object') return JSON.stringify(value)
  return String(value)
}

/**
 * 客户端表格：核心治理端点返回全量列表（audit 仅 limit），在前端完成
 * 关键字筛选、下拉筛选、分页与汇总。
 *
 * @param source Ref/Computed，全量行数组
 * @param options.keywordFields 关键字匹配的字段路径数组
 * @param options.selectFilters 下拉筛选定义：[{ key, field, options, match }]
 *        key 为响应式筛选键，field 为行字段，match 默认为精确相等，
 *        传 'includes' 时做包含匹配。
 * @param options.pageSize 初始每页条数
 * @param options.summaryFn 可选，(filteredRows) => 汇总对象
 */
export function useClientTable(source, options = {}) {
  const {
    pageSize = 20,
    keywordFields = [],
    selectFilters = [],
    summaryFn = null
  } = options

  const allRows = computed(() => source.value || [])
  const keyword = ref('')
  const selected = reactive({})
  for (const f of selectFilters) selected[f.key] = ''

  const page = ref(1)
  const size = ref(pageSize)

  const filtered = computed(() => {
    const kw = keyword.value.trim().toLowerCase()
    return allRows.value.filter((row) => {
      if (kw) {
        const hit = keywordFields.some((f) =>
          toText(getField(row, f)).toLowerCase().includes(kw))
        if (!hit) return false
      }
      for (const f of selectFilters) {
        const wanted = selected[f.key]
        if (wanted === '' || wanted == null) continue
        const cell = getField(row, f.field)
        if (f.match === 'includes') {
          if (!toText(cell).includes(wanted)) return false
        } else if (cell !== wanted) {
          return false
        }
      }
      return true
    })
  })

  const total = computed(() => filtered.value.length)

  const pagedRows = computed(() => {
    const start = (page.value - 1) * size.value
    return filtered.value.slice(start, start + size.value)
  })

  const summary = computed(() =>
    (summaryFn ? summaryFn(filtered.value) : { total: total.value }))

  // 条件栏的查询/回车：筛选本身是响应式的，这里负责回到第一页。
  function search() { page.value = 1 }

  function reset() {
    keyword.value = ''
    for (const f of selectFilters) selected[f.key] = ''
    page.value = 1
  }

  function handlePageChange(p) { page.value = p }

  function handleSizeChange(s) {
    size.value = s
    page.value = 1
  }

  return {
    keyword, selected, page, size,
    allRows, filtered, pagedRows, total, summary,
    search, reset, handlePageChange, handleSizeChange
  }
}
