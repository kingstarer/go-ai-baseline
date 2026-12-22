<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { iotApi, type Device, type Product } from '../api/iot'

const devices = ref<Device[]>([])
const products = ref<Product[]>([])
const error = ref('')
const notice = ref('')
const busy = ref(false)
const form = reactive<{ productId: number | null; name: string; sn: string }>({
  productId: null,
  name: '',
  sn: '',
})

function productLabel(p: Product) {
  return `${p.name}（${p.code}）`
}

function stateLabel(state: number) {
  if (state === 1) return '启用'
  if (state === 2) return '停用'
  return `状态 ${state}`
}

async function load() {
  error.value = ''
  try {
    const [d, p] = await Promise.all([iotApi.listDevices(), iotApi.listProducts()])
    devices.value = d.devices
    products.value = p.products
    if (form.productId === null && products.value.length > 0) {
      form.productId = products.value[0].id
    }
  } catch (e) {
    error.value = e instanceof Error ? e.message : '加载失败'
  }
}

async function submit() {
  if (form.productId === null) {
    error.value = '请先创建产品'
    return
  }
  busy.value = true
  error.value = ''
  notice.value = ''
  try {
    await iotApi.createDevice({ productId: form.productId, name: form.name, sn: form.sn })
    form.name = ''
    form.sn = ''
    await load()
    notice.value = '设备已登记'
  } catch (e) {
    error.value = e instanceof Error ? e.message : '创建失败'
  } finally {
    busy.value = false
  }
}

async function removeDevice(d: Device) {
  error.value = ''
  notice.value = ''
  if (!window.confirm(`确认删除设备「${d.name}」（SN ${d.sn}）？相关遥测记录会一并删除。`)) return
  busy.value = true
  try {
    await iotApi.deleteDevice(d.id)
    await load()
    notice.value = `已删除设备「${d.name}」`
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
    <h1>设备</h1>
    <p class="hint">
      设备所属产品决定它的物模型（产品与物模型一对一）；可上报的遥测来自产品物模型定义。有子设备的设备需先删除子设备。
    </p>

    <form class="form-row" @submit.prevent="submit">
      <select v-model="form.productId" required>
        <option v-for="p in products" :key="p.id" :value="p.id">{{ productLabel(p) }}</option>
      </select>
      <input v-model="form.name" placeholder="设备名称" required />
      <input v-model="form.sn" placeholder="序列号 SN" required />
      <button type="submit" :disabled="busy">登记设备</button>
    </form>

    <p v-if="error" class="error">{{ error }}</p>
    <p v-if="notice" class="notice">{{ notice }}</p>

    <table class="table">
      <thead>
        <tr>
          <th>ID</th>
          <th>名称</th>
          <th>SN</th>
          <th>产品</th>
          <th>物模型</th>
          <th>状态</th>
          <th>操作</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="d in devices" :key="d.id">
          <td>{{ d.id }}</td>
          <td>{{ d.name }}</td>
          <td>{{ d.sn }}</td>
          <td>{{ d.productName }}</td>
          <td>
            <RouterLink :to="{ path: '/thing-models', query: { product: String(d.productId) } }">
              {{ d.modelId }}
            </RouterLink>
          </td>
          <td>{{ stateLabel(d.lifecycleState) }}</td>
          <td>
            <div class="row-actions">
              <RouterLink :to="`/devices/${d.id}`">详情</RouterLink>
              <button type="button" class="danger" :disabled="busy" @click="removeDevice(d)">删除</button>
            </div>
          </td>
        </tr>
        <tr v-if="devices.length === 0">
          <td colspan="7" class="muted">暂无设备</td>
        </tr>
      </tbody>
    </table>
  </section>
</template>
