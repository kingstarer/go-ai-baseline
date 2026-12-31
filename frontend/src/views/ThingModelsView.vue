<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { hasPermission } from '../api/auth'
import { propertySource } from '../runtimeLabels'
import {
  iotApi,
  type FunctionSpec,
  type I18n,
  type InstanceRule,
  type ParamRef,
  type Product,
  type Specs,
  type ThingModelDetail,
  type ThingModelEditInput,
  type ThingModelNodeKind,
} from '../api/iot'

const route = useRoute()
const canMaintain = computed(() => hasPermission('iot:write'))
let detailRequest = 0
const products = ref<Product[]>([])
const selectedId = ref<number | null>(null)
const detail = ref<ThingModelDetail | null>(null)
const error = ref('')
const notice = ref('')
const loading = ref(false)
const busy = ref(false)
const activePanel = ref<'rename' | 'addModule' | 'addFunction' | null>(null)

const renameForm = reactive({
  kind: 'module' as ThingModelNodeKind,
  moduleId: '',
  identifier: '',
  zh: '',
  en: '',
  th: '',
})
const moduleForm = reactive({
  moduleId: '',
  zh: '',
  en: '',
  th: '',
  description: '',
  instancesKind: 'SINGLE' as 'SINGLE' | 'PRODUCT_COUNT',
  countSource: '',
  min: 1,
  max: '',
})
const fnForm = reactive({
  kind: 'property' as 'property' | 'telemetry' | 'service' | 'event',
  moduleId: '',
  identifier: '',
  zh: '',
  en: '',
  th: '',
  dataType: 'text',
  unit: '',
  sourceMode: 'device_only',
  valueSource: 'device_report',
  accessMode: 'readOnly' as 'readOnly' | 'readWrite',
  paramKey: '',
  specsJson: '',
  historyMode: 0,
  intervalSeconds: 300,
  callType: 'async',
  inputRefs: '',
  outputRefs: '',
  type: 'info',
  paramsRefs: '',
})

const selectedProduct = computed(() => products.value.find((p) => p.id === selectedId.value) ?? null)
const int32Params = computed(() => (detail.value?.productParams ?? []).filter((p) => p.dataType === 'int32'))

function label(name?: Record<string, string>) {
  if (!name) return ''
  return name['zh-CN'] || name.en || Object.values(name)[0] || ''
}

function historyText(fn: FunctionSpec) {
  if (!fn.history || fn.history.mode === 0) return '不记录'
  if (fn.history.mode === 1) return '值变化时记录'
  if (fn.history.mode === 2) return `每 ${fn.history.intervalSeconds} 秒记录`
  return `mode ${fn.history.mode}`
}

function instanceText(rule?: InstanceRule) {
  if (!rule) return '—'
  if (rule.kind !== 'PRODUCT_COUNT') return rule.kind
  const parts = [rule.kind, `min ${rule.min ?? '—'}`]
  if (rule.max !== undefined) parts.push(`max ${rule.max}`)
  if (rule.countSource) parts.push(`计数参数 ${rule.countSource}`)
  return parts.join(' · ')
}

function sourceText(fn: FunctionSpec) {
  const source = propertySource(fn.valueSource)
  return fn.paramKey ? source + '（' + fn.paramKey + '）' : source
}

function refsText(refs?: { ref: string; required?: boolean }[]) {
  if (!refs || refs.length === 0) return '—'
  return refs.map((p) => (p.required ? `${p.ref}（必填）` : p.ref)).join('、')
}

function originOf(origin?: string) {
  return origin === 'custom' ? 'custom' : 'standard'
}

function originText(origin?: string) {
  return originOf(origin) === 'custom' ? '自定义' : '标准'
}

function originClass(origin?: string) {
  return originOf(origin) === 'custom' ? 'origin-custom' : 'origin-standard'
}

function buildName(zh: string, en: string, th: string): I18n | null {
  const zhText = zh.trim()
  if (!zhText) {
    error.value = '中文名称不能为空'
    return null
  }
  return { 'zh-CN': zhText, en: en.trim() || zhText, th: th.trim() || zhText }
}

function parseSpecs(raw: string): Specs | undefined {
  const text = raw.trim()
  if (!text) return undefined
  let parsed: unknown
  try {
    parsed = JSON.parse(text)
  } catch {
    throw new Error('specs 需要合法 JSON')
  }
  if (parsed === null || typeof parsed !== 'object' || Array.isArray(parsed)) {
    throw new Error('specs 需要 JSON 对象')
  }
  return parsed as Specs
}

function parseRefs(raw: string): ParamRef[] | undefined {
  const refs = raw
    .split(/[,，\s]+/)
    .map((s) => s.trim())
    .filter(Boolean)
    .map((ref) => ({ ref, required: false }))
  return refs.length > 0 ? refs : undefined
}

async function loadDetail() {
  const request = ++detailRequest
  if (selectedId.value === null) {
    detail.value = null
    loading.value = false
    return
  }
  detail.value = null
  loading.value = true
  error.value = ''
  notice.value = ''
  activePanel.value = null
  try {
    const res = await iotApi.getProductThingModel(selectedId.value)
    if (detailRequest === request) detail.value = res.model
  } catch (e) {
    if (detailRequest !== request) return
    detail.value = null
    error.value = e instanceof Error ? e.message : '加载失败'
  } finally {
    if (detailRequest === request) loading.value = false
  }
}

async function loadProducts() {
  try {
    const res = await iotApi.listProducts()
    products.value = res.products ?? []
    const queryId = typeof route.query.product === 'string' ? Number(route.query.product) : NaN
    if (selectedId.value === null || !products.value.some((p) => p.id === selectedId.value)) {
      if (products.value.some((p) => p.id === queryId)) {
        selectedId.value = queryId
      } else {
        selectedId.value = products.value[0]?.id ?? null
      }
    }
  } catch (e) {
    error.value = e instanceof Error ? e.message : '加载失败'
  }
}

function startRename(kind: ThingModelNodeKind, moduleId: string, identifier: string, name?: Record<string, string>) {
  renameForm.kind = kind
  renameForm.moduleId = moduleId
  renameForm.identifier = identifier
  renameForm.zh = name?.['zh-CN'] || name?.en || ''
  renameForm.en = name?.en || ''
  renameForm.th = name?.th || ''
  activePanel.value = 'rename'
  error.value = ''
  notice.value = ''
}

function startAddModule() {
  moduleForm.moduleId = ''
  moduleForm.zh = ''
  moduleForm.en = ''
  moduleForm.th = ''
  moduleForm.description = ''
  moduleForm.instancesKind = 'SINGLE'
  moduleForm.countSource = int32Params.value[0]?.key ?? ''
  moduleForm.min = 1
  moduleForm.max = ''
  activePanel.value = 'addModule'
  error.value = ''
  notice.value = ''
}

function startAddFunction() {
  const firstModule = detail.value?.modules[0]?.moduleId ?? ''
  fnForm.kind = 'property'
  fnForm.moduleId = firstModule
  fnForm.identifier = ''
  fnForm.zh = ''
  fnForm.en = ''
  fnForm.th = ''
  fnForm.dataType = 'text'
  fnForm.unit = ''
  fnForm.sourceMode = 'device_only'
  fnForm.valueSource = 'device_report'
  fnForm.accessMode = 'readOnly'
  fnForm.paramKey = ''
  fnForm.specsJson = ''
  fnForm.historyMode = 0
  fnForm.intervalSeconds = 300
  fnForm.callType = 'async'
  fnForm.inputRefs = ''
  fnForm.outputRefs = ''
  fnForm.type = 'info'
  fnForm.paramsRefs = ''
  activePanel.value = 'addFunction'
  error.value = ''
  notice.value = ''
}

async function submitEdit(body: ThingModelEditInput, success: string) {
  if (!canMaintain.value || busy.value || selectedId.value === null) return
  busy.value = true
  error.value = ''
  notice.value = ''
  try {
    const res = await iotApi.editProductThingModel(selectedId.value, body)
    detail.value = res.model
    activePanel.value = null
    notice.value = success
  } catch (e) {
    error.value = e instanceof Error ? e.message : '保存失败'
  } finally {
    busy.value = false
  }
}

async function saveRename() {
  const name = buildName(renameForm.zh, renameForm.en, renameForm.th)
  if (!name) return
  const body: ThingModelEditInput = {
    op: 'rename',
    kind: renameForm.kind,
    moduleId: renameForm.moduleId,
    name,
  }
  if (renameForm.kind !== 'module') body.identifier = renameForm.identifier
  await submitEdit(body, '显示名称已保存')
}

async function submitAddModule() {
  const name = buildName(moduleForm.zh, moduleForm.en, moduleForm.th)
  if (!name) return
  let instances: InstanceRule
  if (moduleForm.instancesKind === 'PRODUCT_COUNT') {
    if (!moduleForm.countSource) {
      error.value = 'PRODUCT_COUNT 需要选择计数参数'
      return
    }
    const min = Number(moduleForm.min)
    if (!Number.isInteger(min) || min < 1) {
      error.value = 'min 需要大于等于 1 的整数'
      return
    }
    instances = { kind: 'PRODUCT_COUNT', countSource: moduleForm.countSource, min }
    if (moduleForm.max.trim() !== '') {
      const max = Number(moduleForm.max)
      if (!Number.isInteger(max)) {
        error.value = 'max 需要整数'
        return
      }
      instances.max = max
    }
  } else {
    instances = { kind: 'SINGLE' }
  }
  await submitEdit(
    {
      op: 'add',
      kind: 'module',
      moduleId: moduleForm.moduleId.trim(),
      name,
      description: moduleForm.description.trim() || undefined,
      instances,
    },
    '自定义模块已新增',
  )
}

async function submitAddFunction() {
  const name = buildName(fnForm.zh, fnForm.en, fnForm.th)
  if (!name) return
  if (!fnForm.moduleId || !fnForm.identifier.trim()) {
    error.value = '模块与标识符不能为空'
    return
  }
  const body: ThingModelEditInput = {
    op: 'add',
    kind: fnForm.kind,
    moduleId: fnForm.moduleId,
    identifier: fnForm.identifier.trim(),
    name,
  }
  try {
    if (fnForm.kind === 'property' || fnForm.kind === 'telemetry') {
      body.dataType = fnForm.dataType
      body.unit = fnForm.unit || undefined
      body.sourceMode = fnForm.sourceMode
      body.specs = parseSpecs(fnForm.specsJson)
      if (fnForm.kind === 'property') {
        body.valueSource = fnForm.valueSource
        body.accessMode = fnForm.valueSource === 'device_report' ? fnForm.accessMode : 'readOnly'
        if (body.accessMode === 'readWrite') body.writeMode = 'desired'
        if (fnForm.valueSource === 'product_params') body.paramKey = fnForm.paramKey.trim()
      } else {
        body.history = { mode: Number(fnForm.historyMode) }
        if (Number(fnForm.historyMode) === 2) body.history.intervalSeconds = Number(fnForm.intervalSeconds)
      }
    } else if (fnForm.kind === 'service') {
      body.callType = fnForm.callType
      body.input = parseRefs(fnForm.inputRefs)
      body.output = parseRefs(fnForm.outputRefs)
    } else {
      body.type = fnForm.type
      body.params = parseRefs(fnForm.paramsRefs)
    }
  } catch (e) {
    error.value = e instanceof Error ? e.message : '参数不合法'
    return
  }
  await submitEdit(body, '自定义功能已新增')
}

async function resetModel() {
  if (!canMaintain.value || busy.value || selectedId.value === null) return
  if (!window.confirm('确认恢复为标准模板？产品自定义的模块、功能与改名都会清除。')) return
  busy.value = true
  error.value = ''
  notice.value = ''
  try {
    const res = await iotApi.resetProductThingModel(selectedId.value)
    detail.value = res.model
    activePanel.value = null
    notice.value = '已恢复标准模板'
  } catch (e) {
    error.value = e instanceof Error ? e.message : '恢复失败'
  } finally {
    busy.value = false
  }
}

watch(selectedId, loadDetail)

onMounted(loadProducts)
</script>

<template>
  <section class="panel">
    <h1>物模型</h1>
    <p class="hint">
      产品拥有独立的物模型快照。设备按模块实例读写属性、采集遥测并调用服务。
    </p>
    <p class="hint origin-legend">
      <span class="origin-badge origin-standard">标准</span> 来自内置标准模板，标识符不可改，可改显示名称；
      <span class="origin-badge origin-custom">自定义</span> 本产品新增。
    </p>

    <div class="form-row">
      <label class="field">
        <span>选择产品</span>
        <select v-model="selectedId" :disabled="busy">
          <option v-for="p in products" :key="p.id" :value="p.id">{{ p.name }}（{{ p.code }}）</option>
        </select>
      </label>
      <button v-if="canMaintain" type="button" :disabled="busy || !detail" @click="startAddModule">新增模块</button>
      <button v-if="canMaintain" type="button" :disabled="busy || !detail" @click="startAddFunction">新增功能</button>
      <button v-if="canMaintain" type="button" class="danger" :disabled="busy || !detail" @click="resetModel">恢复标准模板</button>
    </div>

    <p v-if="!canMaintain" class="hint">当前账号可查阅物模型，模板恢复及功能编辑由租户管理员维护。</p>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <p v-if="notice" class="notice">{{ notice }}</p>
    <p v-if="loading" class="muted">加载中…</p>
    <p v-else-if="products.length === 0" class="muted">暂无产品，请先到「产品」页创建。</p>

    <template v-if="detail">
      <h2>{{ selectedProduct?.name || label(detail.name) }} 的物模型（{{ detail.id }}）</h2>
      <p class="hint">
        来源模板：{{ detail.templateId || label(detail.name) }} · 版本 {{ detail.revision }}<template v-if="detail.description"> · {{ detail.description }}</template>
      </p>

      <div v-if="activePanel === 'rename'" class="edit-panel">
        <h4>
          改名：{{ renameForm.moduleId }}{{ renameForm.identifier ? `.${renameForm.identifier}` : '' }}（{{ renameForm.kind }}）
        </h4>
        <form class="form-row" @submit.prevent="saveRename">
          <label class="field"><span>中文名称</span><input v-model="renameForm.zh" required /></label>
          <label class="field"><span>英文名称</span><input v-model="renameForm.en" placeholder="留空同中文" /></label>
          <label class="field"><span>泰文名称</span><input v-model="renameForm.th" placeholder="留空同中文" /></label>
          <button type="submit" :disabled="busy">保存</button>
          <button type="button" @click="activePanel = null">取消</button>
        </form>
        <p class="hint">只改显示名称，模块标识与功能标识不变；标准项改名后仍为「标准」。</p>
      </div>

      <div v-if="activePanel === 'addModule'" class="edit-panel">
        <h4>新增自定义模块</h4>
        <form class="form-row" @submit.prevent="submitAddModule">
          <label class="field"><span>模块标识</span><input v-model="moduleForm.moduleId" placeholder="如 custom_sensor" required /></label>
          <label class="field"><span>中文名称</span><input v-model="moduleForm.zh" required /></label>
          <label class="field"><span>英文名称</span><input v-model="moduleForm.en" placeholder="留空同中文" /></label>
          <label class="field"><span>泰文名称</span><input v-model="moduleForm.th" placeholder="留空同中文" /></label>
          <label class="field"><span>说明</span><input v-model="moduleForm.description" placeholder="可选" /></label>
          <label class="field">
            <span>实例规则</span>
            <select v-model="moduleForm.instancesKind">
              <option value="SINGLE">SINGLE 单实例</option>
              <option value="PRODUCT_COUNT">PRODUCT_COUNT 按产品参数</option>
            </select>
          </label>
          <template v-if="moduleForm.instancesKind === 'PRODUCT_COUNT'">
            <label class="field">
              <span>计数参数</span>
              <select v-model="moduleForm.countSource">
                <option value="" disabled>选择 int32 产品参数</option>
                <option v-for="p in int32Params" :key="p.key" :value="p.key">{{ p.key }}</option>
              </select>
            </label>
            <label class="field"><span>min</span><input v-model.number="moduleForm.min" type="number" min="1" step="1" /></label>
            <label class="field"><span>max（可选）</span><input v-model="moduleForm.max" type="number" min="1" step="1" /></label>
          </template>
          <button type="submit" :disabled="busy">新增模块</button>
          <button type="button" @click="activePanel = null">取消</button>
        </form>
        <p v-if="moduleForm.instancesKind === 'PRODUCT_COUNT' && int32Params.length === 0" class="hint">
          当前模型没有 int32 产品参数，只能新增 SINGLE 模块。
        </p>
      </div>

      <div v-if="activePanel === 'addFunction'" class="edit-panel">
        <h4>新增自定义功能</h4>
        <form class="form-row" @submit.prevent="submitAddFunction">
          <label class="field">
            <span>类别</span>
            <select v-model="fnForm.kind">
              <option value="property">属性 property</option>
              <option value="telemetry">遥测 telemetry</option>
              <option value="service">服务 service</option>
              <option value="event">事件 event</option>
            </select>
          </label>
          <label class="field">
            <span>所属模块</span>
            <select v-model="fnForm.moduleId">
              <option v-for="m in detail.modules" :key="m.moduleId" :value="m.moduleId">
                {{ label(m.name) }}（{{ m.moduleId }}）
              </option>
            </select>
          </label>
          <label class="field"><span>标识符</span><input v-model="fnForm.identifier" placeholder="如 voltage" required /></label>
          <label class="field"><span>中文名称</span><input v-model="fnForm.zh" required /></label>
          <label class="field"><span>英文名称</span><input v-model="fnForm.en" placeholder="留空同中文" /></label>
          <label class="field"><span>泰文名称</span><input v-model="fnForm.th" placeholder="留空同中文" /></label>

          <template v-if="fnForm.kind === 'property' || fnForm.kind === 'telemetry'">
            <label class="field">
              <span>数据类型</span>
              <select v-model="fnForm.dataType">
                <option value="bool">bool</option>
                <option value="int32">int32</option>
                <option value="int64">int64</option>
                <option value="float">float</option>
                <option value="double">double</option>
                <option value="enum">enum</option>
                <option value="text">text</option>
                <option value="date">date</option>
                <option value="struct">struct</option>
                <option value="array">array</option>
              </select>
            </label>
            <label class="field">
              <span>单位</span>
              <select v-model="fnForm.unit">
                <option value="">无</option>
                <option value="byte">byte</option>
                <option value="ms">ms</option>
                <option value="s">s</option>
                <option value="%">%</option>
                <option value="px">px</option>
                <option value="dBm">dBm</option>
                <option value="°C">°C</option>
              </select>
            </label>
            <label class="field">
              <span>来源模式</span>
              <select v-model="fnForm.sourceMode">
                <option value="device_only">device_only</option>
                <option value="derivable">derivable</option>
              </select>
            </label>
            <label class="field">
              <span>specs JSON（可选）</span>
              <input v-model="fnForm.specsJson" placeholder="如 {&quot;min&quot;:0}" title='如 {"min":0,"max":100}' />
            </label>
            <template v-if="fnForm.kind === 'property'">
              <label class="field">
                <span>取值来源</span>
                <select v-model="fnForm.valueSource">
                  <option value="device_report">device_report</option>
                  <option value="device_registry">device_registry</option>
                  <option value="product_params">product_params</option>
                </select>
              </label>
              <label v-if="fnForm.valueSource === 'device_report'" class="field">
                <span>读写方式</span>
                <select v-model="fnForm.accessMode">
                  <option value="readOnly">只读</option>
                  <option value="readWrite">读写 · 期望值同步</option>
                </select>
              </label>
              <label v-if="fnForm.valueSource === 'product_params'" class="field">
                <span>paramKey</span>
                <select v-model="fnForm.paramKey">
                  <option value="" disabled>选择产品参数</option>
                  <option v-for="p in (detail.productParams ?? [])" :key="p.key" :value="p.key">{{ p.key }}</option>
                </select>
              </label>
            </template>
            <template v-else>
              <label class="field">
                <span>历史策略</span>
                <select v-model.number="fnForm.historyMode">
                  <option :value="0">0 不记录</option>
                  <option :value="1">1 值变化时记录</option>
                  <option :value="2">2 按间隔记录</option>
                </select>
              </label>
              <label v-if="fnForm.historyMode === 2" class="field">
                <span>间隔秒数</span>
                <input v-model.number="fnForm.intervalSeconds" type="number" min="60" max="86400" step="1" />
              </label>
            </template>
          </template>

          <template v-else-if="fnForm.kind === 'service'">
            <label class="field">
              <span>调用方式</span>
              <select v-model="fnForm.callType">
                <option value="async">async</option>
                <option value="sync">sync</option>
              </select>
            </label>
            <label class="field"><span>输入字段</span><input v-model="fnForm.inputRefs" placeholder="ref 逗号分隔" /></label>
            <label class="field"><span>输出字段</span><input v-model="fnForm.outputRefs" placeholder="ref 逗号分隔" /></label>
          </template>

          <template v-else>
            <label class="field">
              <span>事件类型</span>
              <select v-model="fnForm.type">
                <option value="info">info</option>
                <option value="alert">alert</option>
                <option value="error">error</option>
              </select>
            </label>
            <label class="field"><span>参数字段</span><input v-model="fnForm.paramsRefs" placeholder="ref 逗号分隔" /></label>
          </template>

          <button type="submit" :disabled="busy">新增功能</button>
          <button type="button" @click="activePanel = null">取消</button>
        </form>
        <p class="hint">
          specs 例：<code>{&quot;min&quot;:0,&quot;max&quot;:100}</code>；枚举属性可写 <code>{&quot;ref&quot;:&quot;枚举名&quot;}</code>（需所属模块已有该枚举）。
        </p>
      </div>

      <template v-if="detail.productParams && detail.productParams.length > 0">
        <h4>产品参数 productParams</h4>
        <div class="table-scroll model-table">
          <table class="table">
            <thead>
              <tr>
                <th>键</th>
                <th>名称</th>
                <th>数据类型</th>
                <th>必填</th>
                <th>默认值</th>
                <th>说明</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="param in detail.productParams" :key="param.key">
                <td>{{ param.key }}</td>
                <td>{{ label(param.name) }}</td>
                <td>{{ param.dataType }}<template v-if="param.unit">（{{ param.unit }}）</template></td>
                <td>{{ param.required ? '是' : '否' }}</td>
                <td>{{ param.default !== undefined ? JSON.stringify(param.default) : '—' }}</td>
                <td>{{ param.description || '—' }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </template>

      <template v-if="detail.actionCard && detail.actionCard.actions.length > 0">
        <h4>动作卡片 actionCard</h4>
        <div class="table-scroll model-table">
          <table class="table">
            <thead>
              <tr>
                <th>键</th>
                <th>名称</th>
                <th>服务</th>
                <th>优先级</th>
                <th>互斥组</th>
                <th>预设参数</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="action in detail.actionCard.actions" :key="action.key">
                <td>{{ action.key }}</td>
                <td>{{ label(action.name) }}</td>
                <td>{{ action.service }}</td>
                <td>{{ action.priority }}</td>
                <td>{{ action.exclusiveGroup || '—' }}</td>
                <td>{{ action.preset ? JSON.stringify(action.preset) : '—' }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </template>

      <div
        v-for="mod in detail.modules"
        :key="mod.moduleId"
        class="model-module"
        :class="mod.origin === 'custom' ? 'module-custom' : 'module-standard'"
      >
        <h3>
          {{ label(mod.name) }}（{{ mod.moduleId }}）
          <span class="origin-badge" :class="originClass(mod.origin)">{{ originText(mod.origin) }}</span>
          <span class="muted"> · 实例 {{ instanceText(mod.instances) }}</span>
          <button v-if="canMaintain" type="button" class="text-button" @click="startRename('module', mod.moduleId, '', mod.name)">改名</button>
        </h3>
        <p class="hint">
          展开实例：{{ (mod.expandedInstances ?? []).join('、') || '（无，检查产品参数）' }}
        </p>
        <p v-if="mod.description" class="hint">{{ mod.description }}</p>

        <template v-if="mod.telemetry && mod.telemetry.length > 0">
          <h4>遥测 telemetry</h4>
          <div class="table-scroll model-table">
            <table class="table">
              <thead>
                <tr>
                  <th>名称</th>
                  <th>标识符</th>
                  <th>数据类型</th>
                  <th>单位</th>
                  <th>来源</th>
                  <th>历史策略</th>
                  <th v-if="canMaintain">操作</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="f in mod.telemetry" :key="f.identifier">
                  <td>{{ label(f.name) }} <span class="origin-badge" :class="originClass(f.origin)">{{ originText(f.origin) }}</span></td>
                  <td>{{ f.identifier }}</td>
                  <td>{{ f.dataType }}</td>
                  <td>{{ f.unit || '—' }}</td>
                  <td>{{ f.sourceMode || '—' }}</td>
                  <td>{{ historyText(f) }}</td>
                  <td v-if="canMaintain"><div class="row-actions"><button type="button" @click="startRename('telemetry', mod.moduleId, f.identifier, f.name)">改名</button></div></td>
                </tr>
              </tbody>
            </table>
          </div>
        </template>

        <template v-if="mod.properties && mod.properties.length > 0">
          <h4>属性 properties</h4>
          <div class="table-scroll model-table">
            <table class="table">
              <thead>
                <tr>
                  <th>名称</th>
                  <th>标识符</th>
                  <th>数据类型</th>
                  <th>单位</th>
                  <th>取值来源</th>
                  <th>读写 / 写入模式</th>
                  <th v-if="canMaintain">操作</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="f in mod.properties" :key="f.identifier">
                  <td>
                    {{ label(f.name) }} <span class="origin-badge" :class="originClass(f.origin)">{{ originText(f.origin) }}</span>
                    <small class="cell-note mobile-access">{{ f.accessMode === 'readWrite' ? '读写' : '只读' }}<template v-if="f.writeMode === 'desired'"> · 期望值同步</template></small>
                  </td>
                  <td>{{ f.identifier }}</td>
                  <td>{{ f.dataType }}</td>
                  <td>{{ f.unit || '—' }}</td>
                  <td>{{ sourceText(f) }}</td>
                  <td>{{ f.accessMode === 'readWrite' ? '读写' : '只读' }}<small v-if="f.writeMode === 'desired'" class="cell-note">期望值同步</small></td>
                  <td v-if="canMaintain"><div class="row-actions"><button type="button" @click="startRename('property', mod.moduleId, f.identifier, f.name)">改名</button></div></td>
                </tr>
              </tbody>
            </table>
          </div>
        </template>

        <template v-if="mod.services && mod.services.length > 0">
          <h4>服务 services</h4>
          <div class="table-scroll model-table">
            <table class="table">
              <thead>
                <tr>
                  <th>名称</th>
                  <th>标识符</th>
                  <th>调用方式</th>
                  <th>输入参数</th>
                  <th>输出参数</th>
                  <th v-if="canMaintain">操作</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="f in mod.services" :key="f.identifier">
                  <td>{{ label(f.name) }} <span class="origin-badge" :class="originClass(f.origin)">{{ originText(f.origin) }}</span></td>
                  <td>{{ f.identifier }}</td>
                  <td>{{ f.callType }}</td>
                  <td>{{ refsText(f.input) }}</td>
                  <td>{{ refsText(f.output) }}</td>
                  <td v-if="canMaintain"><div class="row-actions"><button type="button" @click="startRename('service', mod.moduleId, f.identifier, f.name)">改名</button></div></td>
                </tr>
              </tbody>
            </table>
          </div>
        </template>

        <template v-if="mod.events && mod.events.length > 0">
          <h4>事件 events</h4>
          <div class="table-scroll model-table">
            <table class="table">
              <thead>
                <tr>
                  <th>名称</th>
                  <th>标识符</th>
                  <th>级别</th>
                  <th>参数</th>
                  <th v-if="canMaintain">操作</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="f in mod.events" :key="f.identifier">
                  <td>{{ label(f.name) }} <span class="origin-badge" :class="originClass(f.origin)">{{ originText(f.origin) }}</span></td>
                  <td>{{ f.identifier }}</td>
                  <td>{{ f.type }}</td>
                  <td>{{ refsText(f.params) }}</td>
                  <td v-if="canMaintain"><div class="row-actions"><button type="button" @click="startRename('event', mod.moduleId, f.identifier, f.name)">改名</button></div></td>
                </tr>
              </tbody>
            </table>
          </div>
        </template>
      </div>
    </template>
  </section>
</template>
