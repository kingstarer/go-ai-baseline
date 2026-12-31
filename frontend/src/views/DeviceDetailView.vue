<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import { hasPermission } from '../api/auth'
import { ApiError, errorText } from '../api/http'
import {
  iotApi, type Adapter, type AttributeValue, type Capability, type DesiredValue, type Device,
  type FunctionSpec, type ModelCategory, type ModuleDetail, type Observation, type ServiceCall,
  type ServiceRequest, type TelemetrySpec, type TelemetryValue, type ThingModelDetail,
} from '../api/iot'
import DeviceDiagnostics from '../components/DeviceDiagnostics.vue'
import DeviceTimeline from '../components/DeviceTimeline.vue'
import ModelValueInput from '../components/ModelValueInput.vue'
import { parseValue, valueDraft, type ValueDraft, type ValueField } from '../modelValues'
import { adapterLabel, displayValue, formatTime, lifecycleLabel, modelLabel, onlineLabel } from '../presentation'
import { callLabel, outcomeLabel, propertySource, reasonLabel, reporterLabel, sourceLabel, syncLabel } from '../runtimeLabels'

interface ModelPoint { moduleInstance: string; module: ModuleDetail; definition: FunctionSpec }
interface PropertyEdit { point: AttributeValue; field: ValueField; expectedVersion: number }

type Panel = 'live' | 'config' | 'services' | 'history' | 'events' | 'simulate'
const tabs: { key: Panel; label: string }[] = [
  { key: 'live', label: '实时数据' }, { key: 'config', label: '配置' }, { key: 'services', label: '服务与回执' },
  { key: 'history', label: '遥测历史' }, { key: 'events', label: '事件' }, { key: 'simulate', label: '模拟' },
]

const props = defineProps<{ id: string }>()
const router = useRouter()
const canMaintain = computed(() => hasPermission('iot:write'))
const canOperate = computed(() => hasPermission('iot:service:call'))
const panel = ref<Panel>('live')
const device = ref<Device | null>(null)
const model = ref<ThingModelDetail | null>(null)
const adapters = ref<Adapter[]>([])
const attributes = ref<AttributeValue[]>([])
const capabilities = ref<Capability[]>([])
const latest = ref<TelemetryValue[]>([])
const telemetryModule = ref('')
const desired = ref<DesiredValue[]>([])
const calls = ref<ServiceCall[]>([])
const observation = ref<Observation | null>(null)
const error = ref('')
const notice = ref('')
const busy = ref(false)
const loading = ref(true)
const archiveOpen = ref(false)
const archiveForm = reactive({ name: '', lifecycleState: 1 })
const propertyEdit = ref<PropertyEdit | null>(null)
const propertyDraft = ref<ValueDraft>('')
const serviceChoice = ref('')
const serviceDrafts = reactive<Record<string, ValueDraft>>({})
const requestNo = ref(newRequestNo())
const timeoutMs = ref<number | ''>('')
const lastUnconfirmed = ref<ServiceRequest | null>(null)
const openCall = ref<ServiceCall | null>(null)
const simulateChoice = ref('normal')
const manualDrafts = reactive<Record<string, ValueDraft>>({})

function pointKey(moduleInstance: string, identifier: string) {
  return moduleInstance + '.' + identifier
}

const points = computed(() => {
  const groups: Record<ModelCategory, ModelPoint[]> = { properties: [], telemetry: [], services: [], events: [] }
  for (const module of model.value?.modules ?? []) {
    for (const moduleInstance of module.expandedInstances ?? []) {
      for (const category of Object.keys(groups) as ModelCategory[]) {
        for (const definition of module[category] ?? []) groups[category].push({ moduleInstance, module, definition })
      }
    }
  }
  return groups
})
const capabilityMap = computed(() => new Map(capabilities.value.map((item) => [item.category + '/' + pointKey(item.moduleInstance, item.identifier), item])))
const latestMap = computed(() => new Map(latest.value.map((item) => [pointKey(item.moduleInstance, item.identifier), item])))
const desiredMap = computed(() => new Map(desired.value.map((item) => [pointKey(item.moduleInstance, item.identifier), item])))
const propertyRows = computed(() => attributes.value.map((point) => ({
  point, desired: desiredMap.value.get(pointKey(point.moduleInstance, point.identifier)),
  capability: capability('properties', point.moduleInstance, point.identifier),
})))
const telemetryModules = computed(() => Array.from(new Set(points.value.telemetry.map(({ moduleInstance }) => moduleInstance))))
const liveRows = computed(() => points.value.telemetry.filter(({ moduleInstance }) => !telemetryModule.value || moduleInstance === telemetryModule.value).map((point) => ({
  point, value: latestMap.value.get(pointKey(point.moduleInstance, point.definition.identifier)),
})))
const historySpecs = computed<TelemetrySpec[]>(() => points.value.telemetry.map(({ definition, moduleInstance }) => ({
  moduleInstance, identifier: definition.identifier, name: definition.name, unit: definition.unit,
  dataType: definition.dataType ?? 'text', historyMode: definition.history?.mode ?? 0,
})))
const refreshCapability = computed(() => capability('device', '', 'refresh'))
const syncCapability = computed(() => capability('device', '', 'sync_desired'))
const simulateCapability = computed(() => capability('device', '', 'simulate'))
const manualPoints = computed(() => points.value.telemetry.filter(({ moduleInstance, definition }) =>
  capability('telemetry', moduleInstance, definition.identifier)?.allowed))
const services = computed(() => points.value.services.map((point) => ({
  point, key: pointKey(point.moduleInstance, point.definition.identifier),
  capability: capability('services', point.moduleInstance, point.definition.identifier),
})))
const selectedService = computed(() => services.value.find((item) => item.key === serviceChoice.value))
const serviceFields = computed(() => {
  const point = selectedService.value?.point
  if (!point) return []
  return (point.definition.input ?? []).map((ref) => ({
    ref: ref.ref, required: ref.required ?? false,
    field: fieldOf(point.module.fields?.[ref.ref] ?? { name: { 'zh-CN': ref.ref }, dataType: 'text' }, point.module),
  }))
})

function capability(category: Capability['category'], moduleInstance: string, identifier: string) {
  return capabilityMap.value.get(category + '/' + pointKey(moduleInstance, identifier))
}

function fieldOf(field: { dataType?: string; name: ValueField['name']; unit?: string; specs?: ValueField['specs'] }, module?: ModuleDetail): ValueField {
  return {
    ...field, dataType: field.dataType ?? 'text',
    options: field.specs?.ref ? module?.enums?.[field.specs.ref] : undefined,
  }
}

function pointLabel(category: ModelCategory, moduleInstance: string, identifier: string) {
  const point = points.value[category].find((item) => item.moduleInstance === moduleInstance && item.definition.identifier === identifier)
  return modelLabel(point?.definition.name) || identifier
}

function capabilityText(item?: Capability) {
  if (item?.allowed) return '可操作'
  return item?.reason ? reasonLabel(item.reason) : '当前不可操作'
}

async function readPanels() {
  const [detail, attr, shadow, list] = await Promise.all([
    iotApi.getDevice(props.id), iotApi.getAttributes(props.id), iotApi.listDesired(props.id), iotApi.listServiceCalls(props.id),
  ])
  device.value = detail.device
  latest.value = detail.latestTelemetry ?? []
  attributes.value = (attr.attributes ?? []).filter((row) => !row.category || row.category === 'properties')
  capabilities.value = attr.capabilities ?? []
  desired.value = shadow.desired ?? []
  calls.value = list.calls ?? []
  const selectedCallId = openCall.value?.id
  if (selectedCallId) openCall.value = calls.value.find((call) => call.id === selectedCallId) ?? openCall.value
}

async function load() {
  loading.value = true
  error.value = ''
  try {
    const [, result] = await Promise.all([readPanels(), iotApi.listAdapters()])
    adapters.value = result.adapters ?? []
    if (device.value) model.value = (await iotApi.getProductThingModel(device.value.productId)).model
  } catch (err) {
    error.value = errorText(err, '无法加载设备')
  } finally {
    loading.value = false
  }
}

function showPanel(next: Panel) {
  panel.value = next
  error.value = ''
  notice.value = ''
}

async function run(action: () => Promise<void>, reload = true) {
  if (busy.value) return
  busy.value = true
  error.value = ''
  notice.value = ''
  try {
    await action()
    if (reload) await readPanels()
  } catch (err) {
    error.value = errorText(err)
  } finally {
    busy.value = false
  }
}

function collect() {
  if (!refreshCapability.value?.allowed) return
  return run(async () => {
    observation.value = null
    observation.value = (await iotApi.refreshDevice(props.id)).observation
  })
}

function synchronize() {
  if (!syncCapability.value?.allowed) return
  return run(async () => {
    observation.value = null
    observation.value = (await iotApi.syncDesired(props.id)).observation
  })
}

function simulate() {
  if (!simulateCapability.value?.allowed) return
  return run(async () => {
    observation.value = null
    observation.value = (await iotApi.simulate(props.id, simulateChoice.value)).observation
  })
}

function reportManual() {
  if (!canMaintain.value || device.value?.adapterCode !== 'manual') return
  return run(async () => {
    const items = manualPoints.value.flatMap(({ module, definition, moduleInstance }) => {
      const value = parseValue(manualDrafts[pointKey(moduleInstance, definition.identifier)], fieldOf(definition, module), false)
      return value === undefined ? [] : [{ moduleInstance, identifier: definition.identifier, value }]
    })
    if (!items.length) throw new Error('请填写至少一项遥测值。')
    const result = await iotApi.reportTelemetry(props.id, items)
    notice.value = '已保存 ' + result.stored + ' 项遥测'
    for (const key of Object.keys(manualDrafts)) delete manualDrafts[key]
  })
}

function startProperty(point: AttributeValue, current?: DesiredValue) {
  const definition = points.value.properties.find((item) => item.moduleInstance === point.moduleInstance && item.definition.identifier === point.identifier)
  const field = fieldOf(definition?.definition ?? point, definition?.module)
  propertyDraft.value = valueDraft(current?.value ?? point.value)
  propertyEdit.value = { point, field, expectedVersion: current?.desiredVersion ?? 0 }
}

function saveProperty() {
  const edit = propertyEdit.value
  if (!edit || !capability('properties', edit.point.moduleInstance, edit.point.identifier)?.allowed) return
  return run(async () => {
    const value = parseValue(propertyDraft.value, edit.field, true)
    try {
      const result = await iotApi.setDesired(props.id, edit.point.moduleInstance, edit.point.identifier, value, edit.expectedVersion)
      propertyEdit.value = null
      notice.value = '期望值已保存 · v' + result.desired.desiredVersion + ' · ' + syncLabel(result.desired.syncState)
    } catch (err) {
      if (err instanceof ApiError && err.status === 409) {
        await readPanels()
        throw new Error(err.message + '。已重新读取配置，请取消编辑后选择最新版本。')
      }
      throw err
    }
  })
}

function newRequestNo() {
  return 'web-' + Array.from(crypto.getRandomValues(new Uint8Array(12)), (part) => part.toString(16).padStart(2, '0')).join('')
}

watch(serviceChoice, () => {
  for (const key of Object.keys(serviceDrafts)) delete serviceDrafts[key]
  requestNo.value = newRequestNo()
  lastUnconfirmed.value = null
  timeoutMs.value = ''
})

function resetRequest() {
  requestNo.value = newRequestNo()
  lastUnconfirmed.value = null
}

function submitService(retry = false) {
  const service = selectedService.value
  if (!service?.capability?.allowed) return
  return run(async () => {
    const input = Object.fromEntries(serviceFields.value.map(({ ref, field, required }) => [ref, parseValue(serviceDrafts[ref], field, required)])
      .filter(([, value]) => value !== undefined))
    const body = retry ? lastUnconfirmed.value : { requestNo: requestNo.value.trim(), input, timeoutMs: timeoutMs.value || undefined }
    if (!body?.requestNo) throw new Error('请求号不能为空。')
    try {
      const result = await iotApi.callService(props.id, service.point.moduleInstance, service.point.definition.identifier, body)
      openCall.value = result.call
      resetRequest()
    } catch (err) {
      if (!(err instanceof ApiError) || err.status >= 500) lastUnconfirmed.value = body
      throw err
    }
  })
}

function viewCall(call: ServiceCall) {
  openCall.value = call
  return run(async () => {
    openCall.value = (await iotApi.getServiceCall(props.id, call.id)).call
  }, false)
}

function refreshCall(call: ServiceCall) {
  if (!canOperate.value || !call.refreshAllowed) return
  return run(async () => {
    const result = await iotApi.refreshServiceCall(props.id, call.id)
    openCall.value = result.call
  })
}

function startEditDevice() {
  if (!device.value) return
  archiveForm.name = device.value.name
  archiveForm.lifecycleState = device.value.lifecycleState
  archiveOpen.value = true
}

function saveDevice() {
  if (!canMaintain.value) return
  return run(async () => {
    await iotApi.updateDevice(props.id, { name: archiveForm.name.trim(), lifecycleState: archiveForm.lifecycleState })
    archiveOpen.value = false
    notice.value = '设备信息已保存'
  })
}

function removeDevice() {
  if (!canMaintain.value || !device.value) return
  if (!window.confirm('确认删除「' + device.value.name + '」？有子设备时无法删除。')) return
  return run(async () => {
    await iotApi.deleteDevice(props.id)
    await router.push({ name: 'devices' })
  }, false)
}

const scenarios = [
  { value: 'normal', label: '常规采样' }, { value: 'reject', label: '拒绝下一次控制或配置' },
  { value: 'accept_only', label: '下次调用仅受理，常规采样后可取回' }, { value: 'delay', label: '延迟下一笔回执' },
  { value: 'replay', label: '重放上次报告' }, { value: 'old_sample', label: '旧样本迟到' },
  { value: 'query_failed', label: '采集失败' }, { value: 'unknown_unit', label: '无效采样单位' },
  { value: 'offline', label: '设备离线' }, { value: 'truncated', label: '在线名单截断' },
  { value: 'removed', label: '远端设备移除' }, { value: 'fault', label: '产生新故障' },
  { value: 'old_config', label: '回送旧配置版本' },
]

onMounted(load)
</script>

<template>
  <div class="page-stack">
    <RouterLink class="back-link" :to="{ name: 'devices' }">← 返回设备树</RouterLink>
    <p v-if="loading" class="panel empty" role="status">正在加载设备…</p>
    <template v-else-if="device">
      <header class="page-heading detail-heading">
        <div>
          <h1>{{ device.name }}</h1>
          <p><code>{{ device.sn }}</code> <span aria-hidden="true">·</span> {{ adapterLabel(device.adapterCode, adapters) }} <span aria-hidden="true">·</span> {{ lifecycleLabel(device.lifecycleState) }}</p>
        </div>
        <div class="actions">
          <span class="badge" :class="device.online === true ? 'badge-good' : device.online === false ? 'badge-bad' : ''">{{ onlineLabel(device.online) }}</span>
          <button v-if="canOperate && refreshCapability?.supported" class="primary" type="button" :disabled="busy || !refreshCapability.allowed" :title="capabilityText(refreshCapability)" @click="collect">主动采集</button>
          <button v-if="canMaintain" type="button" :disabled="busy" @click="startEditDevice">编辑设备</button>
        </div>
      </header>
      <div class="device-links">
        <span>产品 <RouterLink :to="{ name: 'thing-models', query: { product: device.productId } }">{{ device.productName || device.modelId || device.productId }}</RouterLink></span>
        <RouterLink v-if="device.parentId" :to="{ name: 'device-detail', params: { id: device.parentId } }">父设备 #{{ device.parentId }}</RouterLink>
        <span v-if="device.rootId === device.id">通讯根设备</span>
        <RouterLink v-else :to="{ name: 'device-detail', params: { id: device.rootId } }">通讯根 #{{ device.rootId }}</RouterLink>
      </div>
      <form v-if="archiveOpen && canMaintain" class="panel edit-card" @submit.prevent="saveDevice">
        <div class="section-heading"><h2>编辑设备档案</h2><button type="button" :disabled="busy" @click="archiveOpen = false">取消</button></div>
        <div class="form-grid">
          <label class="field-stack"><span>名称</span><input v-model="archiveForm.name" required /></label>
          <label class="field-stack"><span>生命周期</span><select v-model="archiveForm.lifecycleState"><option :value="1">启用</option><option :value="2">停用</option></select></label>
        </div>
        <div class="actions"><button type="submit" class="primary" :disabled="busy">保存档案</button><button type="button" class="danger" :disabled="busy" @click="removeDevice">删除设备</button></div>
      </form>
      <nav class="panel-nav" aria-label="设备详情">
        <template v-for="tab in tabs" :key="tab.key">
          <button v-if="tab.key !== 'simulate' || canMaintain" type="button" :aria-pressed="panel === tab.key" :disabled="busy" @click="showPanel(tab.key)">{{ tab.label }}</button>
        </template>
      </nav>
      <p v-if="notice" class="notice" role="status">{{ notice }}</p>
      <section v-if="observation" class="observation" :class="observation.outcome === 'complete' ? 'observation-good' : 'observation-warning'" aria-label="本轮观测结果">
        <div class="section-heading"><h2>{{ outcomeLabel(observation.outcome) }}</h2><span>更新 {{ observation.updated }} 项</span></div>
        <ul v-if="observation.issues?.length"><li v-for="(issue, index) in observation.issues" :key="index">{{ [issue.moduleInstance, issue.identifier].filter(Boolean).join('.') }} {{ reasonLabel(issue.reasonCode) }}</li></ul>
        <DeviceDiagnostics v-if="observation.diagnostic" :diagnostic="observation.diagnostic" />
      </section>
      <section v-if="panel === 'live'" class="panel">
        <div class="section-heading">
          <div><h2>最新遥测</h2><p class="hint">数据以设备最后一次已保存的观测为准。</p></div>
          <div class="actions">
            <select v-if="telemetryModules.length > 1" v-model="telemetryModule" aria-label="遥测模块实例">
              <option value="">全部模块实例</option>
              <option v-for="instance in telemetryModules" :key="instance" :value="instance">{{ instance }}</option>
            </select>
            <button type="button" :disabled="busy" @click="run(readPanels, false)">读取已存数据</button>
          </div>
        </div>
        <p v-if="refreshCapability?.reason === 'adapter_unavailable' || (refreshCapability?.supported && !refreshCapability.allowed)" class="hint">主动采集：{{ capabilityText(refreshCapability) }}</p>
        <p v-if="!liveRows.length" class="empty">当前物模型没有遥测项。</p>
        <div v-else class="table-scroll">
          <table class="table"><thead><tr><th>遥测 / 实例</th><th>实际值</th><th>来源 / 主体</th><th>观测时间</th><th>接收时间</th></tr></thead><tbody>
            <tr v-for="{ point, value } in liveRows" :key="pointKey(point.moduleInstance, point.definition.identifier)">
              <td><strong>{{ modelLabel(point.definition.name) }}</strong><small class="cell-note">{{ point.moduleInstance }}.{{ point.definition.identifier }}</small></td>
              <td><strong v-if="value?.value !== null && value?.value !== undefined" class="read-value">{{ displayValue(value.value) }} <small>{{ point.definition.unit }}</small></strong><span v-else class="muted">暂无观测</span></td>
              <td>{{ sourceLabel(value?.source) }} / {{ reporterLabel(value?.reporter) }}</td><td>{{ formatTime(value?.observedAt) }}</td><td>{{ formatTime(value?.receivedAt) }}</td>
            </tr>
          </tbody></table>
        </div>
        <details v-if="propertyRows.length" class="detail-disclosure">
          <summary>设备属性</summary>
          <div class="table-scroll">
            <table class="table"><thead><tr><th>属性 / 实例</th><th>当前值</th><th>取值来源</th><th>访问模式</th><th>观测时间</th></tr></thead><tbody>
              <tr v-for="{ point } in propertyRows" :key="pointKey(point.moduleInstance, point.identifier)"><td><strong>{{ modelLabel(point.name) }}</strong><small class="cell-note">{{ point.moduleInstance }}.{{ point.identifier }}</small></td><td>{{ displayValue(point.value) }} {{ point.value == null ? '' : point.unit }}</td><td>{{ propertySource(point.valueSource) }}<small v-if="point.source" class="cell-note">{{ sourceLabel(point.source) }} / {{ reporterLabel(point.reporter) }}</small></td><td>{{ point.accessMode === 'readWrite' ? '读写' : '只读' }}</td><td>{{ formatTime(point.observedAt) }}</td></tr>
            </tbody></table>
          </div>
        </details>
      </section>
      <section v-if="panel === 'config'" class="panel">
        <div class="section-heading"><div><h2>设备配置</h2><p class="hint">保存期望值后点击同步配置。设备回报的版本和值都匹配时显示已同步。</p></div><button v-if="syncCapability?.supported && canOperate" class="primary" type="button" :disabled="busy || !syncCapability.allowed || !desired.length" :title="capabilityText(syncCapability)" @click="synchronize">同步配置</button></div>
        <p v-if="syncCapability?.supported && !syncCapability.allowed" class="hint">同步配置：{{ capabilityText(syncCapability) }}</p>
        <form v-if="propertyEdit" class="edit-panel" @submit.prevent="saveProperty">
          <h3>设置 {{ modelLabel(propertyEdit.point.name) }}（{{ propertyEdit.point.moduleInstance }}）</h3>
          <p class="hint">按版本 v{{ propertyEdit.expectedVersion }} 保存。</p>
          <div class="filterbar"><ModelValueInput v-model="propertyDraft" :field="propertyEdit.field" required :disabled="busy" /><div class="actions"><button type="submit" class="primary" :disabled="busy">保存期望值</button><button type="button" :disabled="busy" @click="propertyEdit = null">取消</button></div></div>
        </form>
        <p v-if="!propertyRows.length" class="empty">当前设备没有属性。</p>
        <div v-else class="table-scroll">
          <table class="table"><thead><tr><th>属性 / 实例</th><th>当前值</th><th>期望值 / 版本</th><th>同步状态</th><th>操作</th></tr></thead><tbody>
            <tr v-for="row in propertyRows" :key="pointKey(row.point.moduleInstance, row.point.identifier)">
              <td><strong>{{ modelLabel(row.point.name) }}</strong><small class="cell-note">{{ row.point.moduleInstance }}.{{ row.point.identifier }}</small></td>
              <td>{{ displayValue(row.point.value) }} {{ row.point.value == null ? '' : row.point.unit }}<small v-if="row.point.observedAt" class="cell-note">{{ formatTime(row.point.observedAt) }}</small></td>
              <td v-if="row.desired">{{ displayValue(row.desired.value) }} {{ row.point.unit }}<small class="cell-note">v{{ row.desired.desiredVersion }}</small></td><td v-else>—</td>
              <td><template v-if="row.point.accessMode === 'readWrite'"><span class="badge" :class="row.desired?.syncState === 2 ? 'badge-good' : row.desired?.syncState === 3 ? 'badge-bad' : ''">{{ syncLabel(row.desired?.syncState) }}</span><small v-if="row.desired?.syncReason" class="cell-note">{{ reasonLabel(row.desired.syncReason) }}</small><small v-if="row.desired?.syncedAt" class="cell-note">{{ formatTime(row.desired.syncedAt) }}</small></template><template v-else>—</template></td>
              <td><span v-if="row.point.accessMode !== 'readWrite'" class="muted">只读</span><button v-else-if="row.capability?.allowed" type="button" :disabled="busy" @click="startProperty(row.point, row.desired)">设置期望值</button><span v-else class="muted">{{ capabilityText(row.capability) }}</span></td>
            </tr>
          </tbody></table>
        </div>
      </section>
      <template v-if="panel === 'services'">
        <section class="panel">
          <div class="section-heading"><h2>设备服务</h2></div>
          <p v-if="!services.length" class="empty">当前物模型没有服务。</p>
          <template v-else>
            <label class="field-stack service-select"><span>服务与模块实例</span><select v-model="serviceChoice" :disabled="busy || !!lastUnconfirmed"><option value="">选择服务</option><option v-for="item in services" :key="item.key" :value="item.key">{{ modelLabel(item.point.definition.name) }}（{{ item.key }}）{{ item.capability?.allowed ? '' : ' · ' + capabilityText(item.capability) }}</option></select></label>
            <p v-if="selectedService && !selectedService.capability?.allowed" class="hint">{{ capabilityText(selectedService.capability) }}</p>
            <form v-else-if="selectedService" class="service-form" @submit.prevent="submitService()">
              <div class="form-grid">
                <ModelValueInput v-for="item in serviceFields" :key="item.ref" v-model="serviceDrafts[item.ref]" :field="item.field" :required="item.required" :disabled="busy || !!lastUnconfirmed" />
                <label class="field-stack"><span>请求号</span><input v-model="requestNo" :disabled="busy || !!lastUnconfirmed" required /></label>
              </div>
              <details class="request-options"><summary>调用选项</summary><label class="field-stack"><span>超时上限（毫秒）</span><input v-model.number="timeoutMs" min="1" max="300000" step="1" type="number" placeholder="默认 30000" :disabled="busy || !!lastUnconfirmed" /></label></details>
              <div v-if="lastUnconfirmed" class="actions"><button type="button" class="primary" :disabled="busy" @click="submitService(true)">沿用请求号查询或重试</button><button type="button" :disabled="busy" @click="resetRequest">改用新请求号</button></div>
              <button v-else type="submit" class="primary" :disabled="busy">执行服务</button>
              <p v-if="lastUnconfirmed" class="hint">结果尚未确认。沿用原请求号可避免重复执行。</p>
            </form>
          </template>
        </section>
        <section class="panel">
          <div class="section-heading"><h2>调用记录</h2><button type="button" :disabled="busy" @click="run(readPanels, false)">刷新列表</button></div>
          <div v-if="openCall" class="call-detail">
            <div class="section-heading"><div><h3>{{ pointLabel('services', openCall.moduleInstance, openCall.identifier) }} · {{ openCall.moduleInstance }}</h3><span class="badge" :class="openCall.status === 'success' ? 'badge-good' : openCall.status === 'failed' ? 'badge-bad' : 'badge-wait'">{{ callLabel(openCall.status, openCall.errorCode) }}</span></div><div class="actions"><button v-if="canOperate && openCall.refreshAllowed" class="primary" type="button" :disabled="busy" @click="refreshCall(openCall)">取回回执</button><button type="button" :disabled="busy" @click="viewCall(openCall)">读取记录</button><button type="button" :disabled="busy" @click="openCall = null">关闭</button></div></div>
            <p v-if="openCall.status === 'accepted' || openCall.status === 'success'" class="hint">设备实际值见「实时数据」，支持主动查询的设备可在取回回执后主动采集。</p>
            <p v-if="openCall.status === 'timeout'" class="hint">原调用的执行结果未知，可继续查同一笔回执。</p>
            <p v-if="openCall.errorCode || openCall.errorMessage" class="inline-error">{{ openCall.errorCode ? reasonLabel(openCall.errorCode) : openCall.errorMessage }} <code v-if="openCall.errorCode">{{ openCall.errorCode }}</code></p>
            <dl class="record-meta"><div><dt>请求号</dt><dd>{{ openCall.requestNo }}</dd></div><div><dt>关联号</dt><dd>{{ openCall.correlationId || '—' }}</dd></div><div><dt>开始时间</dt><dd>{{ formatTime(openCall.startedAt) }}</dd></div><div v-if="openCall.sentAt"><dt>发送时间</dt><dd>{{ formatTime(openCall.sentAt) }}</dd></div><div v-if="openCall.finishedAt"><dt>完成时间</dt><dd>{{ formatTime(openCall.finishedAt) }}</dd></div><div v-if="openCall.timedOutAt"><dt>曾超时</dt><dd>{{ formatTime(openCall.timedOutAt) }}</dd></div></dl>
            <div class="split-code"><div><strong>标准输入</strong><pre>{{ JSON.stringify(openCall.input, null, 2) }}</pre></div><div v-if="openCall.result"><strong>标准结果</strong><pre>{{ JSON.stringify(openCall.result, null, 2) }}</pre></div></div>
            <DeviceDiagnostics v-if="openCall.diagnostic" :diagnostic="openCall.diagnostic" />
          </div>
          <p v-if="!calls.length" class="empty">暂无调用记录。</p>
          <div v-else class="table-scroll">
            <table class="table"><thead><tr><th>服务 / 实例</th><th>状态</th><th>请求号</th><th>开始时间</th><th>操作</th></tr></thead><tbody>
              <tr v-for="call in calls" :key="call.id"><td><strong>{{ pointLabel('services', call.moduleInstance, call.identifier) }}</strong><small class="cell-note">{{ call.moduleInstance }}.{{ call.identifier }}</small></td><td><span class="badge" :class="call.status === 'success' ? 'badge-good' : call.status === 'failed' ? 'badge-bad' : 'badge-wait'">{{ callLabel(call.status, call.errorCode) }}</span><small v-if="call.errorCode" class="cell-note">{{ reasonLabel(call.errorCode) }}</small></td><td><code>{{ call.requestNo }}</code></td><td>{{ formatTime(call.startedAt) }}</td><td><div class="row-actions"><button type="button" :disabled="busy" @click="viewCall(call)">详情</button><button v-if="canOperate && call.refreshAllowed" type="button" :disabled="busy" @click="refreshCall(call)">取回回执</button></div></td></tr>
            </tbody></table>
          </div>
        </section>
      </template>
      <DeviceTimeline v-if="panel === 'history' || panel === 'events'" :key="panel" :id="props.id" :kind="panel" :specs="historySpecs" :point-label="pointLabel" />
      <section v-if="panel === 'simulate' && canMaintain" class="panel">
        <div class="section-heading"><h2>{{ device.adapterCode === 'manual' ? '手工录入遥测' : '模拟情景' }}</h2></div>
        <template v-if="device.adapterCode === 'manual'">
          <p v-if="!manualPoints.length" class="empty">当前设备没有可录入的遥测项。</p>
          <form v-else class="edit-card" @submit.prevent="reportManual">
            <p class="hint">仅保存已填写的值。平台记录录入来源及时间。</p>
            <div class="form-grid">
              <ModelValueInput v-for="{ module, moduleInstance, definition } in manualPoints" :key="pointKey(moduleInstance, definition.identifier)" v-model="manualDrafts[pointKey(moduleInstance, definition.identifier)]" :field="fieldOf({ ...definition, name: { 'zh-CN': modelLabel(definition.name) + ' · ' + moduleInstance } }, module)" :disabled="busy" />
            </div>
            <button class="primary" type="submit" :disabled="busy">保存遥测</button>
          </form>
        </template>
        <p v-else-if="!simulateCapability?.allowed" class="empty">{{ capabilityText(simulateCapability) }}</p>
        <form v-else class="filterbar" @submit.prevent="simulate">
          <label class="field-stack"><span>选择情景</span><select v-model="simulateChoice" :disabled="busy"><option v-for="scenario in scenarios" :key="scenario.value" :value="scenario.value">{{ scenario.label }}</option></select></label>
          <button class="primary" type="submit" :disabled="busy">运行情景</button>
        </form>
        <p v-if="simulateCapability?.allowed" class="hint">重放和旧样本需要已有观测，回送旧配置需要已应用的配置。适用情景以当前设备接入能力为准。</p>
      </section>
    </template>
    <button v-else type="button" class="retry-load" @click="load">重新加载</button>
    <p v-if="error" class="error device-error" role="alert">{{ error }}</p>
  </div>
</template>
