<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { hasPermission } from '../api/auth'
import { errorText } from '../api/http'
import { iotApi, type Adapter, type ModelSummary, type Product, type ProductParamDef } from '../api/iot'
import ModelValueInput from '../components/ModelValueInput.vue'
import { parseValue, valueDraft, type ValueDraft } from '../modelValues'
import { adapterLabel, displayValue, modelLabel } from '../presentation'

const canMaintain = computed(() => hasPermission('iot:write'))
const products = ref<Product[]>([])
const templates = ref<ModelSummary[]>([])
const adapters = ref<Adapter[]>([])
const error = ref('')
const notice = ref('')
const busy = ref(false)
const loading = ref(true)
const formOpen = ref(false)
const form = reactive({ code: '', name: '', templateId: '', adapterCode: '', description: '' })
const drafts = reactive<Record<string, ValueDraft>>({})
const editing = ref<Product | null>(null)
const editParams = ref<ProductParamDef[]>([])
const editDrafts = reactive<Record<string, ValueDraft>>({})
const editForm = reactive({ name: '', description: '' })
let editRequest = 0

const selectedTemplate = computed(() => templates.value.find((item) => item.id === form.templateId))
const createParams = computed(() => selectedTemplate.value?.productParams ?? [])

function resetDrafts(target: Record<string, ValueDraft>, definitions: ProductParamDef[], values?: Record<string, unknown>) {
  for (const key of Object.keys(target)) delete target[key]
  for (const definition of definitions) {
    target[definition.key] = valueDraft(values ? values[definition.key] : definition.default)
  }
}

watch(createParams, (definitions) => resetDrafts(drafts, definitions))

function collectParams(definitions: ProductParamDef[], values: Record<string, ValueDraft>) {
  const pairs = definitions.map((definition) => [definition.key, parseValue(values[definition.key], definition, false)] as const)
  return Object.fromEntries(pairs.filter(([, value]) => value !== undefined))
}

async function load() {
  error.value = ''
  loading.value = true
  try {
    const [t, a, p] = await Promise.all([
      canMaintain.value ? iotApi.listThingModelTemplates() : null,
      iotApi.listAdapters(), iotApi.listProducts(),
    ])
    templates.value = t?.templates ?? []
    adapters.value = a.adapters ?? []
    products.value = p.products ?? []
  } catch (err) {
    error.value = errorText(err, '无法加载产品')
  } finally {
    loading.value = false
  }
}

function startCreate() {
  stopEdit()
  error.value = ''
  notice.value = ''
  Object.assign(form, { code: '', name: '', description: '', templateId: templates.value[0]?.id ?? '', adapterCode: adapters.value[0]?.code ?? '' })
  resetDrafts(drafts, createParams.value)
  formOpen.value = true
}

async function startEdit(product: Product) {
  formOpen.value = false
  notice.value = ''
  error.value = ''
  editing.value = null
  busy.value = true
  const request = ++editRequest
  try {
    const { model } = await iotApi.getProductThingModel(product.id)
    if (request !== editRequest) return
    editParams.value = model.productParams ?? []
    editForm.name = product.name
    editForm.description = product.description
    resetDrafts(editDrafts, editParams.value, product.params ?? {})
    editing.value = product
  } catch (err) {
    error.value = errorText(err)
  } finally {
    busy.value = false
  }
}

function stopEdit() {
  editRequest += 1
  editing.value = null
}

async function mutate(action: () => Promise<void>, message: string) {
  if (!canMaintain.value || busy.value) return
  busy.value = true
  error.value = ''
  notice.value = ''
  try {
    await action()
    notice.value = message
    products.value = (await iotApi.listProducts()).products ?? []
  } catch (err) {
    error.value = errorText(err)
  } finally {
    busy.value = false
  }
}

async function submit() {
  await mutate(async () => {
    await iotApi.createProduct({ ...form, code: form.code.trim(), name: form.name.trim(), params: collectParams(createParams.value, drafts) })
    formOpen.value = false
  }, '产品已创建')
}

async function save() {
  const product = editing.value
  if (!product) return
  await mutate(async () => {
    await iotApi.updateProduct(product.id, { ...editForm, name: editForm.name.trim(), params: collectParams(editParams.value, editDrafts) })
    stopEdit()
  }, '产品已保存')
}

async function removeProduct(product: Product) {
  if (!window.confirm('确认删除产品「' + product.name + '」及它的物模型？')) return
  await mutate(async () => {
    await iotApi.deleteProduct(product.id)
    if (editing.value?.id === product.id) stopEdit()
  }, '产品已删除')
}

onMounted(load)
</script>

<template>
  <div class="page-stack">
    <div class="page-heading">
      <div><h1>产品</h1><p>选择物模型模板和接入方式，管理同类设备的参数。</p></div>
      <button v-if="canMaintain" type="button" class="primary" :disabled="busy || loading" @click="startCreate">创建产品</button>
    </div>
    <form v-if="formOpen && canMaintain" class="panel edit-card" @submit.prevent="submit">
      <div class="section-heading"><h2>创建产品</h2><button type="button" :disabled="busy" @click="formOpen = false">取消</button></div>
      <div class="form-grid">
        <label class="field-stack"><span>产品名称</span><input v-model="form.name" required /></label>
        <label class="field-stack"><span>产品编码</span><input v-model="form.code" placeholder="例如 sensor-01" required /></label>
        <label class="field-stack"><span>物模型模板</span><select v-model="form.templateId" required><option v-for="item in templates" :key="item.id" :value="item.id">{{ modelLabel(item.name) }}（{{ item.id }}）</option></select></label>
        <label class="field-stack"><span>接入方式</span><select v-model="form.adapterCode" required><option v-for="item in adapters" :key="item.code" :value="item.code">{{ item.name }}（{{ item.code }}）</option></select><small>创建后固定。</small></label>
        <label class="field-stack field-wide"><span>描述</span><input v-model="form.description" /></label>
      </div>
      <template v-if="createParams.length">
        <h3>产品参数</h3>
        <div class="form-grid">
          <ModelValueInput v-for="item in createParams" :key="item.key" v-model="drafts[item.key]" :field="item" :required="item.required && item.default === undefined" />
        </div>
      </template>
      <button class="primary" type="submit" :disabled="busy || !form.adapterCode || !form.templateId">保存产品</button>
    </form>
    <form v-if="editing && canMaintain" class="panel edit-card" @submit.prevent="save">
      <div class="section-heading"><h2>编辑 {{ editing.name }}</h2><button type="button" :disabled="busy" @click="stopEdit">取消</button></div>
      <p class="hint">{{ editing.code }} · {{ adapterLabel(editing.adapterCode, adapters) }}</p>
      <div class="form-grid">
        <label class="field-stack"><span>产品名称</span><input v-model="editForm.name" required /></label>
        <label class="field-stack"><span>描述</span><input v-model="editForm.description" /></label>
        <ModelValueInput v-for="item in editParams" :key="item.key" v-model="editDrafts[item.key]" :field="item" :required="item.required && item.default === undefined" />
      </div>
      <button type="submit" class="primary" :disabled="busy">保存修改</button>
    </form>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <p v-if="notice" class="notice" role="status">{{ notice }}</p>
    <section class="panel">
      <div class="section-heading"><h2>产品列表</h2><button type="button" :disabled="busy || loading" @click="load">刷新列表</button></div>
      <p v-if="loading" class="empty" role="status">正在加载产品…</p>
      <p v-else-if="!products.length && !error" class="empty">暂无产品</p>
      <div v-else-if="products.length" class="table-scroll">
        <table class="table">
          <thead><tr><th>名称 / 编码</th><th>接入</th><th>物模型</th><th>产品参数</th><th v-if="canMaintain">操作</th></tr></thead>
          <tbody>
            <tr v-for="product in products" :key="product.id">
              <td><strong>{{ product.name }}</strong><small class="cell-note">{{ product.code }}</small><small v-if="product.description" class="cell-note">{{ product.description }}</small></td>
              <td>{{ adapterLabel(product.adapterCode, adapters) }}</td>
              <td><RouterLink :to="{ name: 'thing-models', query: { product: product.id } }">{{ product.modelId }}</RouterLink></td>
              <td><template v-if="Object.keys(product.params ?? {}).length"><small v-for="(value, key) in product.params" :key="key" class="cell-note"><code>{{ key }}</code> {{ displayValue(value) }}</small></template><template v-else>—</template></td>
              <td v-if="canMaintain"><div class="row-actions"><button type="button" :disabled="busy" @click="startEdit(product)">编辑</button><button type="button" class="danger" :disabled="busy" @click="removeProduct(product)">删除</button></div></td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>
  </div>
</template>
