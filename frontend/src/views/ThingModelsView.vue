<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { iotApi, type FunctionSpec, type InstanceRule, type Product, type ThingModelDetail } from '../api/iot'

const route = useRoute()
const products = ref<Product[]>([])
const selectedId = ref<number | null>(null)
const detail = ref<ThingModelDetail | null>(null)
const error = ref('')
const loading = ref(false)

const selectedProduct = computed(() => products.value.find((p) => p.id === selectedId.value) ?? null)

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
  if (!fn.valueSource) return '—'
  return fn.paramKey ? `${fn.valueSource}（${fn.paramKey}）` : fn.valueSource
}

function refsText(refs?: { ref: string; required?: boolean }[]) {
  if (!refs || refs.length === 0) return '—'
  return refs.map((p) => (p.required ? `${p.ref}（必填）` : p.ref)).join('、')
}

async function loadDetail() {
  if (selectedId.value === null) {
    detail.value = null
    return
  }
  loading.value = true
  error.value = ''
  try {
    const res = await iotApi.getProductThingModel(selectedId.value)
    detail.value = res.model
  } catch (e) {
    detail.value = null
    error.value = e instanceof Error ? e.message : '加载失败'
  } finally {
    loading.value = false
  }
}

async function loadProducts() {
  try {
    const res = await iotApi.listProducts()
    products.value = res.products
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

watch(selectedId, loadDetail)

onMounted(async () => {
  await loadProducts()
  await loadDetail()
})
</script>

<template>
  <section class="panel">
    <h1>物模型</h1>
    <p class="hint">
      产品与物模型一对一：每个产品拥有自己的物模型（创建产品时从内置模板复制），产品编码即物模型 ID。这里查看所选产品的模块、遥测、属性、服务与事件定义。
    </p>

    <div class="form-row">
      <label class="field">
        <span>选择产品</span>
        <select v-model="selectedId">
          <option v-for="p in products" :key="p.id" :value="p.id">{{ p.name }}（{{ p.code }}）</option>
        </select>
      </label>
    </div>

    <p v-if="error" class="error">{{ error }}</p>
    <p v-else-if="loading" class="muted">加载中…</p>
    <p v-else-if="products.length === 0" class="muted">暂无产品，请先到「产品」页创建。</p>

    <template v-if="detail">
      <h2>{{ selectedProduct?.name || label(detail.name) }} 的物模型（{{ detail.id }}）</h2>
      <p class="hint">
        来源模板：{{ label(detail.name) }} · 版本 {{ detail.revision }}<template v-if="detail.description"> · {{ detail.description }}</template>
      </p>

      <template v-if="detail.productParams && detail.productParams.length > 0">
        <h4>产品参数 productParams</h4>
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
      </template>

      <template v-if="detail.actionCard && detail.actionCard.actions.length > 0">
        <h4>动作卡片 actionCard</h4>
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
      </template>

      <div v-for="mod in detail.modules" :key="mod.moduleId" class="model-module">
        <h3>
          {{ label(mod.name) }}（{{ mod.moduleId }}）
          <span class="muted"> · 实例 {{ instanceText(mod.instances) }}</span>
        </h3>
        <p class="hint">
          展开实例：{{ (mod.expandedInstances ?? []).join('、') || '（无，检查产品参数）' }}
        </p>
        <p v-if="mod.description" class="hint">{{ mod.description }}</p>

        <template v-if="mod.telemetry && mod.telemetry.length > 0">
          <h4>遥测 telemetry</h4>
          <table class="table">
            <thead>
              <tr>
                <th>名称</th>
                <th>标识符</th>
                <th>数据类型</th>
                <th>单位</th>
                <th>来源</th>
                <th>历史策略</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="f in mod.telemetry" :key="f.identifier">
                <td>{{ label(f.name) }}</td>
                <td>{{ f.identifier }}</td>
                <td>{{ f.dataType }}</td>
                <td>{{ f.unit || '—' }}</td>
                <td>{{ f.sourceMode || '—' }}</td>
                <td>{{ historyText(f) }}</td>
              </tr>
            </tbody>
          </table>
        </template>

        <template v-if="mod.properties && mod.properties.length > 0">
          <h4>属性 properties</h4>
          <table class="table">
            <thead>
              <tr>
                <th>名称</th>
                <th>标识符</th>
                <th>数据类型</th>
                <th>单位</th>
                <th>取值来源</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="f in mod.properties" :key="f.identifier">
                <td>{{ label(f.name) }}</td>
                <td>{{ f.identifier }}</td>
                <td>{{ f.dataType }}</td>
                <td>{{ f.unit || '—' }}</td>
                <td>{{ sourceText(f) }}</td>
              </tr>
            </tbody>
          </table>
        </template>

        <template v-if="mod.services && mod.services.length > 0">
          <h4>服务 services</h4>
          <table class="table">
            <thead>
              <tr>
                <th>名称</th>
                <th>标识符</th>
                <th>调用方式</th>
                <th>输入参数</th>
                <th>输出参数</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="f in mod.services" :key="f.identifier">
                <td>{{ label(f.name) }}</td>
                <td>{{ f.identifier }}</td>
                <td>{{ f.callType }}</td>
                <td>{{ refsText(f.input) }}</td>
                <td>{{ refsText(f.output) }}</td>
              </tr>
            </tbody>
          </table>
        </template>

        <template v-if="mod.events && mod.events.length > 0">
          <h4>事件 events</h4>
          <table class="table">
            <thead>
              <tr>
                <th>名称</th>
                <th>标识符</th>
                <th>级别</th>
                <th>参数</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="f in mod.events" :key="f.identifier">
                <td>{{ label(f.name) }}</td>
                <td>{{ f.identifier }}</td>
                <td>{{ f.type }}</td>
                <td>{{ refsText(f.params) }}</td>
              </tr>
            </tbody>
          </table>
        </template>
      </div>
    </template>
  </section>
</template>
