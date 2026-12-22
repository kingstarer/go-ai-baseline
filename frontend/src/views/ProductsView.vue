<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { iotApi, type ModelSummary, type Product } from '../api/iot'

const products = ref<Product[]>([])
const templates = ref<ModelSummary[]>([])
const error = ref('')
const notice = ref('')
const busy = ref(false)
const form = reactive({ code: '', name: '', templateId: '', description: '', paramsJson: '' })
const editingId = ref<number | null>(null)
const editForm = reactive({ name: '', description: '', paramsJson: '' })

const selectedTemplate = computed(() => templates.value.find((t) => t.id === form.templateId) ?? null)

function parseParamsJson(raw: string): Record<string, unknown> {
  const text = raw.trim()
  if (!text) return {}
  const parsed: unknown = JSON.parse(text)
  if (parsed === null || typeof parsed !== 'object' || Array.isArray(parsed)) {
    throw new Error('产品参数必须是 JSON 对象，如 {"outputCount": 2}')
  }
  return parsed as Record<string, unknown>
}

function label(name: Record<string, string>) {
  return name['zh-CN'] || name.en || Object.values(name)[0] || ''
}

const templateOptions = computed(() => templates.value.map((m) => ({ id: m.id, text: label(m.name) })))

async function load() {
  error.value = ''
  try {
    const [t, p] = await Promise.all([iotApi.listThingModelTemplates(), iotApi.listProducts()])
    templates.value = t.templates
    products.value = p.products
    if (!form.templateId && templates.value.length > 0) {
      form.templateId = templates.value[0].id
    }
  } catch (e) {
    error.value = e instanceof Error ? e.message : '加载失败'
  }
}

async function submit() {
  busy.value = true
  error.value = ''
  notice.value = ''
  try {
    let params: Record<string, unknown>
    try {
      params = parseParamsJson(form.paramsJson)
    } catch (e) {
      error.value = e instanceof Error ? e.message : '产品参数 JSON 不合法'
      return
    }
    await iotApi.createProduct({
      code: form.code,
      name: form.name,
      templateId: form.templateId,
      description: form.description,
      params,
    })
    form.code = ''
    form.name = ''
    form.description = ''
    form.paramsJson = ''
    await load()
    notice.value = '产品已创建'
  } catch (e) {
    error.value = e instanceof Error ? e.message : '创建失败'
  } finally {
    busy.value = false
  }
}

function startEdit(p: Product) {
  editingId.value = p.id
  editForm.name = p.name
  editForm.description = p.description
  editForm.paramsJson = JSON.stringify(p.params ?? {})
  notice.value = ''
}

function cancelEdit() {
  editingId.value = null
}

async function saveEdit(p: Product) {
  error.value = ''
  notice.value = ''
  if (!editForm.name.trim()) {
    error.value = '产品名称不能为空'
    return
  }
  let params: Record<string, unknown>
  try {
    params = parseParamsJson(editForm.paramsJson)
  } catch (e) {
    error.value = e instanceof Error ? e.message : '产品参数 JSON 不合法'
    return
  }
  busy.value = true
  try {
    const res = await iotApi.updateProduct(p.id, {
      name: editForm.name,
      description: editForm.description,
      params,
    })
    editingId.value = null
    await load()
    notice.value = `已保存产品「${res.product.name}」`
  } catch (e) {
    error.value = e instanceof Error ? e.message : '保存失败'
  } finally {
    busy.value = false
  }
}

async function removeProduct(p: Product) {
  error.value = ''
  notice.value = ''
  if (!window.confirm(`确认删除产品「${p.name}」？其物模型会一并删除。`)) return
  busy.value = true
  try {
    await iotApi.deleteProduct(p.id)
    if (editingId.value === p.id) editingId.value = null
    await load()
    notice.value = `已删除产品「${p.name}」`
  } catch (e) {
    error.value = e instanceof Error ? e.message : '删除失败'
  } finally {
    busy.value = false
  }
}

onMounted(load)
</script>

<template>
  <section class="panel">
    <h1>产品</h1>
    <p class="hint">
      产品与物模型一对一：每个产品拥有自己的物模型（创建时从内置模板复制，产品编码即物模型 ID），可到
      <RouterLink to="/thing-models">物模型</RouterLink> 页查看。设备挂在产品下；产品下仍有设备时不能删除。
    </p>

    <form class="form-row" @submit.prevent="submit">
      <input v-model="form.code" placeholder="编码，如 sensor-01" required />
      <input v-model="form.name" placeholder="名称" required />
      <select v-model="form.templateId" required>
        <option v-for="m in templateOptions" :key="m.id" :value="m.id">{{ m.text }}（{{ m.id }}）</option>
      </select>
      <input v-model="form.description" placeholder="描述（可选）" />
      <input
        v-model="form.paramsJson"
        class="param-input"
        placeholder="产品参数 JSON（可选）"
        title='例：{"outputCount": 2, "mediaFormats": ["mp4", "jpg"]}'
      />
      <button type="submit" :disabled="busy">创建产品</button>
    </form>
    <p class="hint">
      产品参数留空时按模板默认值；示例：<code>{"outputCount": 2, "mediaFormats": ["mp4", "jpg"]}</code>
    </p>
    <p v-if="selectedTemplate && selectedTemplate.productParams.length > 0" class="hint">
      模板产品参数：
      <span v-for="param in selectedTemplate.productParams" :key="param.key">
        {{ param.key }}（{{ param.dataType }}<template v-if="param.required">，必填</template
        ><template v-if="param.default !== undefined">，默认 {{ JSON.stringify(param.default) }}</template
        >）
      </span>
    </p>
    <p class="hint">「物模型模板」仅用于初始化，创建后该产品拥有独立的物模型定义；产品参数按模板 productParams 校验并补默认值。</p>

    <p v-if="error" class="error">{{ error }}</p>
    <p v-if="notice" class="notice">{{ notice }}</p>

    <table class="table">
      <thead>
        <tr>
          <th>ID</th>
          <th>编码</th>
          <th>名称</th>
          <th>物模型</th>
          <th>产品参数</th>
          <th>描述</th>
          <th>操作</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="p in products" :key="p.id">
          <td>{{ p.id }}</td>
          <td>{{ p.code }}</td>
          <template v-if="editingId === p.id">
            <td><input v-model="editForm.name" placeholder="名称" /></td>
            <td>
              {{ p.modelId }} <span class="muted">（不可改）</span>
            </td>
            <td><input v-model="editForm.paramsJson" placeholder="产品参数 JSON" title='例：{"outputCount": 2}' /></td>
            <td><input v-model="editForm.description" placeholder="描述（可选）" /></td>
            <td>
              <div class="row-actions">
                <button type="button" :disabled="busy" @click="saveEdit(p)">保存</button>
                <button type="button" @click="cancelEdit">取消</button>
              </div>
            </td>
          </template>
          <template v-else>
            <td>{{ p.name }}</td>
            <td>
              <RouterLink :to="{ path: '/thing-models', query: { product: String(p.id) } }">
                {{ p.modelId }}
              </RouterLink>
            </td>
            <td>{{ JSON.stringify(p.params ?? {}) }}</td>
            <td>{{ p.description || '—' }}</td>
            <td>
              <div class="row-actions">
                <button type="button" @click="startEdit(p)">编辑</button>
                <button type="button" class="danger" :disabled="busy" @click="removeProduct(p)">删除</button>
              </div>
            </td>
          </template>
        </tr>
        <tr v-if="products.length === 0">
          <td colspan="7" class="muted">暂无产品</td>
        </tr>
      </tbody>
    </table>
  </section>
</template>
