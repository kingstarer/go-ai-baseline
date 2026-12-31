<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { hasPermission } from '../api/auth'
import { errorText } from '../api/http'
import { iotApi, type Adapter, type DeviceNode, type Product } from '../api/iot'
import { adapterLabel, lifecycleLabel, onlineLabel } from '../presentation'

interface TreeRow { device: DeviceNode; depth: number }

const canMaintain = computed(() => hasPermission('iot:write'))
const tree = ref<DeviceNode[]>([])
const products = ref<Product[]>([])
const adapters = ref<Adapter[]>([])
const error = ref('')
const notice = ref('')
const busy = ref(false)
const loading = ref(true)
const search = ref('')
const collapsed = reactive(new Set<number>())
const creating = ref(false)
const editing = ref<DeviceNode | null>(null)
const form = reactive({ productId: null as number | null, parentId: null as number | null, name: '', sn: '' })
const edit = reactive({ name: '', lifecycleState: 1 })

function flatten(nodes: DeviceNode[], depth: number, visibleOnly: boolean): TreeRow[] {
  return nodes.flatMap((device) => {
    const children = visibleOnly && collapsed.has(device.id) ? [] : (device.children ?? [])
    return [{ device, depth }, ...flatten(children, depth + 1, visibleOnly)]
  })
}

const allRows = computed(() => flatten(tree.value, 0, false))
const rows = computed(() => {
  const query = search.value.trim().toLowerCase()
  if (!query) return flatten(tree.value, 0, true)
  return allRows.value.filter(({ device }) => [device.name, device.sn, device.productName, adapterLabel(device.adapterCode, adapters.value)]
    .some((value) => value?.toLowerCase().includes(query)))
})
const selectedProduct = computed(() => products.value.find((p) => p.id === form.productId))
const parents = computed(() => allRows.value.map(({ device }) => device)
  .filter((device) => device.adapterCode === selectedProduct.value?.adapterCode))
const onlineCount = computed(() => allRows.value.filter(({ device }) => device.online === true).length)

watch(parents, (options) => {
  if (form.parentId !== null && !options.some(({ id }) => id === form.parentId)) form.parentId = null
})

async function readTree() {
  const result = await iotApi.getDeviceTree()
  tree.value = result.tree ?? []
}

async function load() {
  loading.value = true
  error.value = ''
  try {
    const [, adapterList, productList] = await Promise.all([
      readTree(), iotApi.listAdapters(), canMaintain.value ? iotApi.listProducts() : null,
    ])
    adapters.value = adapterList.adapters ?? []
    products.value = productList?.products ?? []
  } catch (err) {
    error.value = errorText(err, '无法加载设备')
  } finally {
    loading.value = false
  }
}

function startCreate(parent?: DeviceNode) {
  clearFeedback()
  editing.value = null
  form.productId = parent?.productId ?? products.value[0]?.id ?? null
  form.parentId = parent?.id ?? null
  form.name = ''
  form.sn = ''
  creating.value = true
}

function clearFeedback() {
  error.value = ''
  notice.value = ''
}

function startEdit(device: DeviceNode) {
  clearFeedback()
  creating.value = false
  editing.value = device
  edit.name = device.name
  edit.lifecycleState = device.lifecycleState
}

async function mutate(action: () => Promise<void>, message: string) {
  if (busy.value) return
  clearFeedback()
  busy.value = true
  try {
    await action()
    notice.value = message
    await readTree()
  } catch (err) {
    error.value = errorText(err)
  } finally {
    busy.value = false
  }
}

async function submit() {
  if (!canMaintain.value || form.productId === null) return
  const productId = form.productId
  const parentId = form.parentId
  await mutate(async () => {
    await iotApi.createDevice({ productId, name: form.name.trim(), sn: form.sn.trim(), parentId })
    if (parentId !== null) collapsed.delete(parentId)
    search.value = ''
    creating.value = false
  }, '设备已登记')
}

async function save() {
  const current = editing.value
  if (!canMaintain.value || !current) return
  await mutate(async () => {
    await iotApi.updateDevice(current.id, { name: edit.name.trim(), lifecycleState: edit.lifecycleState })
    editing.value = null
  }, '设备信息已保存')
}

async function remove(device: DeviceNode) {
  if (!canMaintain.value || device.children?.length) return
  if (!window.confirm('确认删除「' + device.name + '」？历史遥测保留至保留期结束。')) return
  await mutate(async () => {
    await iotApi.deleteDevice(device.id)
    if (editing.value?.id === device.id) editing.value = null
  }, '设备已删除')
}

function toggleNode(id: number) {
  if (collapsed.has(id)) collapsed.delete(id)
  else collapsed.add(id)
}

onMounted(load)
</script>

<template>
  <div class="page-stack">
    <div class="page-heading">
      <div><h1>设备</h1><p>按通讯关系查看设备、接入方式与最后观测状态。</p></div>
      <button v-if="canMaintain" class="primary" type="button" :disabled="loading || busy" @click="startCreate()">登记设备</button>
    </div>
    <div v-if="!loading && tree.length" class="metrics" aria-label="设备统计">
      <div><span>全部设备</span><strong>{{ allRows.length }}</strong></div>
      <div><span>通讯根</span><strong>{{ tree.length }}</strong></div>
      <div><span>已观测在线</span><strong>{{ onlineCount }}</strong></div>
    </div>
    <form v-if="creating && canMaintain" class="panel edit-card" @submit.prevent="submit">
      <div class="section-heading"><h2>登记设备</h2><button type="button" :disabled="busy" @click="creating = false">取消</button></div>
      <p v-if="!products.length" class="hint">请先在 <RouterLink to="/products">产品</RouterLink> 页创建产品。</p>
      <div v-else class="form-grid">
        <label class="field-stack"><span>名称</span><input v-model="form.name" required /></label>
        <label class="field-stack"><span>序列号 SN</span><input v-model="form.sn" required /></label>
        <label class="field-stack">
          <span>所属产品</span>
          <select v-model="form.productId" required>
            <option v-for="p in products" :key="p.id" :value="p.id">{{ p.name }}（{{ p.code }}）</option>
          </select>
        </label>
        <label class="field-stack">
          <span>父设备</span>
          <select v-model="form.parentId">
            <option :value="null">无 · 登记为通讯根</option>
            <option v-for="parent in parents" :key="parent.id" :value="parent.id">{{ parent.name }}（{{ parent.sn }}）</option>
          </select>
          <small>候选仅包含采用同一接入方式的设备。父子关系登记后固定。</small>
        </label>
      </div>
      <button v-if="products.length" class="primary" type="submit" :disabled="busy">保存设备</button>
    </form>
    <form v-if="editing && canMaintain" class="panel edit-card" @submit.prevent="save">
      <div class="section-heading"><h2>编辑 {{ editing.name }}</h2><button type="button" :disabled="busy" @click="editing = null">取消</button></div>
      <div class="form-grid">
        <label class="field-stack"><span>名称</span><input v-model="edit.name" required /></label>
        <label class="field-stack"><span>生命周期</span><select v-model="edit.lifecycleState"><option :value="1">启用</option><option :value="2">停用</option></select></label>
      </div>
      <button class="primary" type="submit" :disabled="busy">保存设备信息</button>
    </form>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <p v-if="notice" class="notice" role="status">{{ notice }}</p>
    <section class="panel">
      <div class="section-heading">
        <h2>设备树</h2>
        <div class="actions"><input v-model="search" type="search" aria-label="查找设备" placeholder="搜索名称、SN 或产品" /><button type="button" :disabled="loading || busy" @click="load">刷新列表</button></div>
      </div>
      <p v-if="loading" class="empty" role="status">正在加载设备…</p>
      <p v-else-if="!rows.length && !error" class="empty">{{ search ? '没有符合条件的设备' : '暂无设备' }}</p>
      <div v-else-if="rows.length" class="table-scroll">
        <table class="table">
          <thead><tr><th>设备 / SN</th><th>产品</th><th>接入</th><th>生命周期</th><th>连接状态</th><th v-if="canMaintain">操作</th></tr></thead>
          <tbody>
            <tr v-for="{ device, depth } in rows" :key="device.id">
              <td>
                <div class="row-actions tree-name" :style="{ '--depth': Math.min(depth, 6) }">
                  <button v-if="device.children?.length && !search.trim()" class="tree-toggle" type="button" :aria-expanded="!collapsed.has(device.id)" :aria-label="(collapsed.has(device.id) ? '展开 ' : '折叠 ') + device.name" @click="toggleNode(device.id)">{{ collapsed.has(device.id) ? '▸' : '▾' }}</button>
                  <span v-else class="tree-toggle-space" aria-hidden="true"></span>
                  <div><RouterLink class="item-link" :to="{ name: 'device-detail', params: { id: device.id } }">{{ device.name }}</RouterLink><small class="cell-note">{{ device.sn }}</small></div>
                </div>
              </td>
              <td><RouterLink :to="{ name: 'thing-models', query: { product: device.productId } }">{{ device.productName || device.modelId || device.productId }}</RouterLink></td>
              <td>{{ adapterLabel(device.adapterCode, adapters) }}</td>
              <td>{{ lifecycleLabel(device.lifecycleState) }}</td>
              <td><span class="badge" :class="device.online === true ? 'badge-good' : device.online === false ? 'badge-bad' : ''">{{ onlineLabel(device.online) }}</span></td>
              <td v-if="canMaintain">
                <div class="row-actions">
                  <button type="button" :disabled="busy" @click="startEdit(device)">编辑</button>
                  <button type="button" :disabled="busy" @click="startCreate(device)">登记子设备</button>
                  <button v-if="!device.children?.length" class="danger" type="button" :disabled="busy" @click="remove(device)">删除</button>
                  <small v-else class="muted">有子设备</small>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>
  </div>
</template>
