<script setup lang="ts">
import { reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { currentSessionMessage, login } from '../api/auth'
import { errorText } from '../api/http'

const router = useRouter()
const form = reactive({ tenantId: 1, username: '', password: '' })
const busy = ref(false)
const error = ref('')

async function submit() {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try {
    await login({ ...form, username: form.username.trim() })
    await router.replace({ name: 'devices' })
  } catch (err) {
    error.value = errorText(err, '登录失败')
  } finally {
    form.password = ''
    busy.value = false
  }
}
</script>

<template>
  <div class="login-layout">
    <section class="login-intro">
      <span class="login-mark brand-mark" aria-hidden="true"><i></i><i></i><i></i><i></i></span>
      <h1>IoT 设备控制台</h1>
      <p>查看设备遥测、维护产品物模型，并从调用记录追踪每次设备操作。</p>
      <details class="demo-help">
        <summary>演示账号与初始化</summary>
        <p>本地演示初始化会给租户 1、2 各准备三种身份。</p>
        <dl>
          <div><dt>admin</dt><dd>维护产品、模型、设备及模拟数据</dd></div>
          <div><dt>operator</dt><dd>采集、控制、取回回执和同步配置</dd></div>
          <div><dt>viewer</dt><dd>查看设备、数据与操作记录</dd></div>
        </dl>
        <p>使用本地启动演示时设定的 <code>APP_DEMO_PASSWORD</code>。</p>
      </details>
    </section>
    <section class="login-card panel" aria-labelledby="login-heading">
      <h2 id="login-heading">登录</h2>
      <form class="form-stack" @submit.prevent="submit">
        <label class="field-stack"><span>租户 ID</span><input v-model.number="form.tenantId" name="tenantId" type="number" min="1" step="1" required /></label>
        <label class="field-stack"><span>用户名</span><input v-model="form.username" name="username" autocomplete="username" required /></label>
        <label class="field-stack"><span>密码</span><input v-model="form.password" name="password" autocomplete="current-password" type="password" required /></label>
        <p v-if="error || currentSessionMessage" class="error" role="alert">{{ error || currentSessionMessage }}</p>
        <button class="primary" type="submit" :disabled="busy">{{ busy ? '登录中…' : '登录' }}</button>
      </form>
    </section>
  </div>
</template>
