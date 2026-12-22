<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import {
  iotApi,
  type Device,
  type TelemetryHistoryPoint,
  type TelemetryHistoryQuery,
  type TelemetrySpec,
  type TelemetryValue,
  type ThingModelDetail,
} from '../api/iot'

const props = defineProps<{ id: string }>()
const router = useRouter()

const device = ref<Device | null>(null)
const latest = ref<TelemetryValue[]>([])
const historyItems = ref<TelemetryHistoryPoint[]>([])
const historyMeta = ref<{ interval: string; dataType: string; unit?: string } | null>(null)
const modelDetail = ref<ThingModelDetail | null>(null)
const error = ref('')
const notice = ref('')
const busy = ref(false)
const inputs = reactive<Record<string, string | boolean>>({})
const edit = reactive({ name: '', lifecycleState: 1 })
const historyFilter = ref('')
const historyFrom = ref('')
const historyTo = ref('')
const historyInterval = ref<'' | 'raw' | '5m' | '1h' | '1d'>('')

function label(name: Record<string, string>) {
  return name['zh-CN'] || name.en || Object.values(name)[0] || ''
}

function specKey(s: TelemetrySpec) {
  return `${s.moduleInstance}.${s.identifier}`
}

// 由产品自有物模型按实例规则展开可上报的遥测项：SINGLE 实例名即 moduleId，
// PRODUCT_COUNT 由后端按产品参数展开为 output:1..N（见 expandedInstances）。
const specs = computed<TelemetrySpec[]>(() => {
  const detail = modelDetail.value
  if (!detail) return []
  const out: TelemetrySpec[] = []
  for (const mod of detail.modules) {
    for (const instance of mod.expandedInstances ?? []) {
      for (const t of mod.telemetry ?? []) {
        if (!t.dataType) continue
        out.push({
          moduleInstance: instance,
          identifier: t.identifier,
          name: t.name,
          dataType: t.dataType,
          unit: t.unit,
          historyMode: t.history?.mode ?? 0,
        })
      }
    }
  }
  return out
})

function specLabel(s: TelemetrySpec) {
  const text = label(s.name)
  return s.moduleInstance.includes(':') ? `${text}（${s.moduleInstance}）` : text
}

function initInputs() {
  for (const s of specs.value) {
    if (inputs[specKey(s)] === undefined) {
      inputs[specKey(s)] = s.dataType === 'bool' ? false : ''
    }
  }
}

// datetime-local 用本地时间字符串，提交前转 RFC3339（UTC）。
function toLocalInput(d: Date) {
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`
}

// 默认选中第一个会记录历史的遥测项，时间窗为最近 1 小时（raw 上限 1 天）。
function initHistory() {
  if (!historyFilter.value) {
    const first = specs.value.find((s) => s.historyMode !== 0) ?? specs.value[0]
    historyFilter.value = first ? specKey(first) : ''
  }
  if (!historyFrom.value || !historyTo.value) {
    const now = new Date()
    historyTo.value = toLocalInput(now)
    historyFrom.value = toLocalInput(new Date(now.getTime() - 3600_000))
  }
}

async function loadHistory() {
  const s = specs.value.find((x) => specKey(x) === historyFilter.value)
  if (!s || !historyFrom.value || !historyTo.value) {
    historyItems.value = []
    historyMeta.value = null
    return
  }
  const query: TelemetryHistoryQuery = {
    moduleInstance: s.moduleInstance,
    identifier: s.identifier,
    from: new Date(historyFrom.value).toISOString(),
    to: new Date(historyTo.value).toISOString(),
    interval: historyInterval.value || undefined,
  }
  try {
    const res = await iotApi.listTelemetryHistory(props.id, query)
    historyItems.value = res.points
    historyMeta.value = { interval: res.interval, dataType: res.dataType, unit: res.unit }
    error.value = ''
  } catch (e) {
    historyItems.value = []
    historyMeta.value = null
    error.value = e instanceof Error ? e.message : '历史加载失败'
  }
}

async function load() {
  error.value = ''
  try {
    const res = await iotApi.getDevice(props.id)
    device.value = res.device
    latest.value = res.latestTelemetry
    edit.name = res.device.name
    edit.lifecycleState = res.device.lifecycleState
    const modelRes = await iotApi.getProductThingModel(res.device.productId)
    modelDetail.value = modelRes.model
    initInputs()
    initHistory()
  } catch (e) {
    error.value = e instanceof Error ? e.message : '加载失败'
  }
}

watch(specs, () => {
  initInputs()
  initHistory()
})
watch([historyFilter, historyFrom, historyTo, historyInterval], loadHistory)

async function saveDevice() {
  error.value = ''
  notice.value = ''
  if (!edit.name.trim()) {
    error.value = '设备名称不能为空'
    return
  }
  busy.value = true
  try {
    const res = await iotApi.updateDevice(props.id, {
      name: edit.name,
      lifecycleState: edit.lifecycleState,
    })
    device.value = res.device
    edit.name = res.device.name
    edit.lifecycleState = res.device.lifecycleState
    notice.value = '设备信息已保存'
  } catch (e) {
    error.value = e instanceof Error ? e.message : '保存失败'
  } finally {
    busy.value = false
  }
}

async function removeDevice() {
  error.value = ''
  notice.value = ''
  const current = device.value?.name ?? edit.name
  if (!window.confirm(`确认删除设备「${current}」？设备与最新值会删除，历史记录保留至保留期结束。`)) return
  busy.value = true
  try {
    await iotApi.deleteDevice(props.id)
    await router.push('/devices')
  } catch (e) {
    error.value = e instanceof Error ? e.message : '删除失败'
  } finally {
    busy.value = false
  }
}

async function submitReport() {
  error.value = ''
  notice.value = ''
  const items: { moduleInstance: string; identifier: string; value: unknown }[] = []

  for (const s of specs.value) {
    const raw = inputs[specKey(s)]
    if (s.dataType === 'bool') {
      items.push({ moduleInstance: s.moduleInstance, identifier: s.identifier, value: Boolean(raw) })
      continue
    }
    if (raw === undefined || raw === '') continue

    if (s.dataType === 'double' || s.dataType === 'float') {
      const n = Number(raw)
      if (!Number.isFinite(n)) {
        error.value = `${label(s.name)} 需要数字`
        return
      }
      items.push({ moduleInstance: s.moduleInstance, identifier: s.identifier, value: n })
    } else if (
      s.dataType === 'int32' ||
      s.dataType === 'int64' ||
      s.dataType === 'enum' ||
      s.dataType === 'date'
    ) {
      // enum 用枚举整数值；date 用毫秒时间戳。
      const n = Number(raw)
      if (!Number.isInteger(n)) {
        error.value = `${label(s.name)} 需要整数`
        return
      }
      items.push({ moduleInstance: s.moduleInstance, identifier: s.identifier, value: n })
    } else if (s.dataType === 'struct' || s.dataType === 'array') {
      let parsed: unknown
      try {
        parsed = JSON.parse(String(raw))
      } catch {
        error.value = `${label(s.name)} 需要合法 JSON`
        return
      }
      if (s.dataType === 'struct' && (typeof parsed !== 'object' || parsed === null || Array.isArray(parsed))) {
        error.value = `${label(s.name)} 需要 JSON 对象`
        return
      }
      if (s.dataType === 'array' && !Array.isArray(parsed)) {
        error.value = `${label(s.name)} 需要 JSON 数组`
        return
      }
      items.push({ moduleInstance: s.moduleInstance, identifier: s.identifier, value: parsed })
    } else {
      items.push({ moduleInstance: s.moduleInstance, identifier: s.identifier, value: String(raw) })
    }
  }

  if (items.length === 0) {
    error.value = '请至少填写一项遥测'
    return
  }

  busy.value = true
  try {
    const res = await iotApi.reportTelemetry(props.id, items)
    await load()
    notice.value = `已写入 ${res.stored} 项遥测`
  } catch (e) {
    error.value = e instanceof Error ? e.message : '上报失败'
  } finally {
    busy.value = false
  }
}

function telemetryLabel(moduleInstance: string, identifier: string): string {
  const s = specs.value.find((x) => x.moduleInstance === moduleInstance && x.identifier === identifier)
  if (!s) return `${moduleInstance}.${identifier}`
  const text = label(s.name)
  return moduleInstance.includes(':') ? `${text}（${moduleInstance}.${identifier}）` : `${text}（${identifier}）`
}

function displayValue(v: unknown): string {
  return typeof v === 'object' && v !== null ? JSON.stringify(v) : String(v)
}

function formatTime(t: string): string {
  const d = new Date(t)
  return Number.isNaN(d.getTime()) ? t : d.toLocaleString('zh-CN', { hour12: false })
}

function formatMillis(t: number): string {
  return formatTime(new Date(t).toISOString())
}

function historyValue(p: TelemetryHistoryPoint): string {
  if (p.value !== undefined) return displayValue(p.value)
  const num = (n?: number) => (n === undefined ? '-' : String(Number(n.toFixed(3))))
  return `均值 ${num(p.avg)}（最小 ${num(p.min)} ~ 最大 ${num(p.max)}）`
}

onMounted(load)
</script>

<template>
  <section class="panel">
    <p><RouterLink to="/devices">← 返回设备列表</RouterLink></p>

    <template v-if="device">
      <h1>{{ device.name }}</h1>
      <p class="hint">
        SN {{ device.sn }} · 产品 {{ device.productName }} · 物模型
        <RouterLink :to="{ path: '/thing-models', query: { product: String(device.productId) } }">
          {{ device.modelId }}
        </RouterLink>
        · root_did {{ device.rootId }}
      </p>

      <h2>设备信息</h2>
      <form class="form-row" @submit.prevent="saveDevice">
        <input v-model="edit.name" placeholder="设备名称" required />
        <select v-model.number="edit.lifecycleState" aria-label="生命周期状态">
          <option :value="1">启用</option>
          <option :value="2">停用</option>
        </select>
        <button type="submit" :disabled="busy">保存</button>
        <button type="button" class="danger" :disabled="busy" @click="removeDevice">删除设备</button>
      </form>

      <h2>最新遥测</h2>
      <table class="table">
        <thead>
          <tr>
            <th>遥测项</th>
            <th>值</th>
            <th>观测时间</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="v in latest" :key="`${v.moduleInstance}.${v.identifier}`">
            <td>{{ telemetryLabel(v.moduleInstance, v.identifier) }}</td>
            <td>{{ displayValue(v.value) }}</td>
            <td>{{ formatTime(v.observedAt) }}</td>
          </tr>
          <tr v-if="latest.length === 0">
            <td colspan="3" class="muted">暂无上报数据</td>
          </tr>
        </tbody>
      </table>

      <h2>历史遥测</h2>
      <div class="form-row">
        <label class="field">
          <span>遥测项</span>
          <select v-model="historyFilter">
            <option v-for="s in specs" :key="specKey(s)" :value="specKey(s)">
              {{ specLabel(s) }}（{{ s.identifier }}）
            </option>
          </select>
        </label>
        <label class="field">
          <span>开始</span>
          <input type="datetime-local" v-model="historyFrom" />
        </label>
        <label class="field">
          <span>结束</span>
          <input type="datetime-local" v-model="historyTo" />
        </label>
        <label class="field">
          <span>粒度</span>
          <select v-model="historyInterval">
            <option value="">自动</option>
            <option value="raw">原始点</option>
            <option value="5m">5 分钟</option>
            <option value="1h">1 小时</option>
            <option value="1d">1 天</option>
          </select>
        </label>
        <button type="button" :disabled="busy" @click="loadHistory">查询</button>
      </div>
      <p class="muted">
        时间跨度不超过 31 天，原始点跨度不超过 1 天，非数值遥测只能用原始点；仅 history.mode 非 0 的遥测项会记录。
        <template v-if="historyMeta">
          当前粒度 {{ historyMeta.interval }}，共 {{ historyItems.length }} 点<template v-if="historyMeta.unit">，单位 {{ historyMeta.unit }}</template>。
        </template>
      </p>
      <table class="table">
        <thead>
          <tr>
            <th>时间</th>
            <th>值</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="(p, idx) in historyItems" :key="`${p.t}.${idx}`">
            <td>{{ formatMillis(p.t) }}</td>
            <td>{{ historyValue(p) }}</td>
          </tr>
          <tr v-if="historyItems.length === 0">
            <td colspan="2" class="muted">该时间范围内暂无历史记录</td>
          </tr>
        </tbody>
      </table>

      <h2>模拟上报</h2>
      <p class="hint">按产品物模型的可上报遥测项生成一次上报（等价于设备侧调上报接口）。</p>
      <form class="form-row" @submit.prevent="submitReport">
        <label v-for="s in specs" :key="specKey(s)" class="field">
          <span>{{ specLabel(s) }}（{{ s.dataType }}<template v-if="s.unit">，{{ s.unit }}</template>）</span>
          <input v-if="s.dataType === 'bool'" type="checkbox" v-model="inputs[specKey(s)]" />
          <input v-else-if="s.dataType === 'double' || s.dataType === 'float'" type="number" step="any" v-model="inputs[specKey(s)]" />
          <input
            v-else-if="s.dataType === 'int32' || s.dataType === 'int64' || s.dataType === 'enum' || s.dataType === 'date'"
            type="number"
            step="1"
            v-model="inputs[specKey(s)]"
          />
          <input
            v-else-if="s.dataType === 'struct' || s.dataType === 'array'"
            type="text"
            :placeholder="s.dataType === 'struct' ? 'JSON 对象' : 'JSON 数组'"
            v-model="inputs[specKey(s)]"
          />
          <input v-else type="text" v-model="inputs[specKey(s)]" />
        </label>
        <button type="submit" :disabled="busy">上报</button>
      </form>

      <p v-if="error" class="error">{{ error }}</p>
      <p v-if="notice" class="notice">{{ notice }}</p>
    </template>

    <p v-else-if="error" class="error">{{ error }}</p>
    <p v-else class="muted">加载中…</p>
  </section>
</template>
