<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { errorText } from '../api/http'
import { iotApi, type DeviceEvent, type TelemetryHistoryQuery, type TelemetryHistoryResult, type TelemetrySpec } from '../api/iot'
import { displayValue, formatTime, modelLabel } from '../presentation'
import { reporterLabel, sourceLabel } from '../runtimeLabels'

const props = defineProps<{
  id: string
  kind: 'history' | 'events'
  specs: TelemetrySpec[]
  pointLabel: (category: 'events', moduleInstance: string, identifier: string) => string
}>()

function localInput(time: number) {
  const date = new Date(time)
  const local = time - date.getTimezoneOffset() * 60_000
  return new Date(local).toISOString().slice(0, 23)
}

const now = Date.now()
const from = ref(localInput(now - 3_600_000))
const to = ref(localInput(now))
const limit = ref<'' | NonNullable<TelemetryHistoryQuery['interval']>>('')
const telemetry = computed(() => props.specs.filter((item) => item.historyMode !== 0))
const choice = ref(telemetry.value[0] ? pointKey(telemetry.value[0]) : '')
const history = ref<TelemetryHistoryResult | null>(null)
const events = ref<DeviceEvent[]>([])
const loading = ref(false)
const queried = ref(false)
const error = ref('')

function pointKey(item: TelemetrySpec) {
  return item.moduleInstance + '.' + item.identifier
}

async function load(toNow = false) {
  if (loading.value) return
  if (toNow) to.value = localInput(Date.now())
  const start = new Date(from.value)
  const end = new Date(to.value)
  error.value = ''
  queried.value = false
  history.value = null
  events.value = []
  if (!Number.isFinite(start.getTime()) || !Number.isFinite(end.getTime()) || start >= end) {
    error.value = '请选择正确的查询时间范围，结束时间需晚于开始时间。'
    return
  }
  const range = { from: start.toISOString(), to: end.toISOString() }
  loading.value = true
  try {
    if (props.kind === 'events') {
      events.value = (await iotApi.listEvents(props.id, range)).events ?? []
    } else {
      const spec = telemetry.value.find((item) => pointKey(item) === choice.value)
      if (!spec) return
      history.value = await iotApi.listTelemetryHistory(props.id, {
        ...range, moduleInstance: spec.moduleInstance, identifier: spec.identifier, interval: limit.value || undefined,
      })
    }
    queried.value = true
  } catch (err) {
    error.value = errorText(err)
  } finally {
    loading.value = false
  }
}

function metric(value?: number) {
  return value === undefined ? '—' : String(Number(value.toFixed(3)))
}

onMounted(() => load())
</script>

<template>
  <section class="panel">
    <div class="section-heading"><h2>{{ kind === 'events' ? '设备事件' : '遥测历史' }}</h2></div>
    <p v-if="kind === 'history' && !telemetry.length" class="empty">当前物模型没有启用历史记录的遥测项。</p>
    <template v-else>
      <form class="filterbar" @submit.prevent="load()">
        <label v-if="kind === 'history'" class="field-stack"><span>遥测项</span><select v-model="choice" :disabled="loading" required><option v-for="item in telemetry" :key="pointKey(item)" :value="pointKey(item)">{{ modelLabel(item.name) }}（{{ item.moduleInstance }}）</option></select></label>
        <label class="field-stack"><span>开始时间</span><input v-model="from" type="datetime-local" step="0.001" :disabled="loading" required /></label>
        <label class="field-stack"><span>结束时间</span><input v-model="to" type="datetime-local" step="0.001" :disabled="loading" required /></label>
        <label v-if="kind === 'history'" class="field-stack"><span>采样粒度</span><select v-model="limit" :disabled="loading"><option value="">自动</option><option value="raw">原始</option><option value="5m">5 分钟</option><option value="1h">1 小时</option><option value="1d">1 天</option></select></label>
        <div class="actions"><button class="primary" type="submit" :disabled="loading">查询</button><button type="button" :disabled="loading" @click="load(true)">查询至现在</button></div>
      </form>
      <p class="hint">按本地时间查询，范围最多 31 天。</p>
      <p v-if="error" class="error" role="alert">{{ error }}</p>
      <p v-if="loading" class="empty" role="status">查询中…</p>
      <p v-else-if="queried && (kind === 'events' ? !events.length : !history?.points?.length)" class="empty">该时段暂无{{ kind === 'events' ? '事件' : '历史点' }}。</p>
      <div v-else-if="kind === 'events' && events.length" class="table-scroll">
        <table class="table"><thead><tr><th>事件 / 实例</th><th>级别</th><th>参数</th><th>来源</th><th>观测时间</th><th>接收时间</th></tr></thead><tbody>
          <tr v-for="event in events" :key="event.id"><td><strong>{{ pointLabel('events', event.moduleInstance, event.identifier) }}</strong><small class="cell-note">{{ event.moduleInstance }}.{{ event.identifier }}</small></td><td>{{ event.eventType }}</td><td><code>{{ displayValue(event.params) }}</code></td><td>{{ sourceLabel(event.source) }}<small class="cell-note">{{ reporterLabel(event.reporter) }}</small></td><td>{{ formatTime(event.observedAt) }}</td><td>{{ formatTime(event.receivedAt ?? event.createTime) }}</td></tr>
        </tbody></table>
      </div>
      <div v-else-if="history?.points?.length" class="table-scroll">
        <p class="hint">共 {{ history.points.length }} 点 · {{ history.moduleInstance }}.{{ history.identifier }} · {{ history.interval }}</p>
        <table class="table"><thead><tr><th>时间</th><th v-if="history.interval === 'raw'">观测值 {{ history.unit }}</th><th v-else>均值 / 最小 / 最大 {{ history.unit }}</th><th v-if="history.interval === 'raw'">来源 / 主体</th></tr></thead><tbody>
          <tr v-for="point in history.points" :key="point.t"><td>{{ formatTime(point.t) }}</td><td>{{ history.interval === 'raw' ? displayValue(point.value) : [metric(point.avg), metric(point.min), metric(point.max)].join(' / ') }}</td><td v-if="history.interval === 'raw'">{{ sourceLabel(point.source) }} / {{ reporterLabel(point.reporter) }}</td></tr>
        </tbody></table>
      </div>
    </template>
  </section>
</template>
