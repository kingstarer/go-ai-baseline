<script setup lang="ts">
import { ref, watch } from 'vue'
import { RouterLink, RouterView, useRoute, useRouter } from 'vue-router'
import { currentProfile, currentSessionVersion, hasPermission, logout, roleLabel } from './api/auth'

const route = useRoute()
const router = useRouter()
const leaving = ref(false)

watch(currentProfile, (profile) => {
  if (!profile && route.name && route.name !== 'login') void router.replace({ name: 'login' })
})

async function signOut() {
  leaving.value = true
  try {
    await logout()
  } finally {
    leaving.value = false
  }
}
</script>

<template>
  <header v-if="currentProfile" class="app-header">
    <div class="header-inner">
      <div class="brand"><span class="brand-mark" aria-hidden="true"><i></i><i></i><i></i><i></i></span><span>IoT 控制台</span></div>
      <nav v-if="hasPermission('iot:read')" class="nav" aria-label="工作台导航">
        <RouterLink to="/devices" :class="{ 'nav-active': route.name === 'device-detail' }">设备</RouterLink>
        <RouterLink to="/products">产品</RouterLink>
        <RouterLink to="/thing-models">物模型</RouterLink>
      </nav>
      <div class="account">
        <div class="account-name"><strong>{{ currentProfile.username }}</strong><span>租户 {{ currentProfile.tenantId }} · {{ (currentProfile.roles ?? []).map(roleLabel).join('、') || '无角色' }}</span></div>
        <button type="button" class="logout" :disabled="leaving" @click="signOut">退出</button>
      </div>
    </div>
  </header>
  <main class="app-main" :class="{ 'login-main': !currentProfile }">
    <p v-if="currentProfile && !hasPermission('iot:read')" class="error" role="alert">当前账号缺少查看设备、产品和物模型的权限。</p>
    <RouterView
      v-else-if="(currentProfile && route.name !== 'login') || route.name === 'login'"
      :key="currentSessionVersion + ':' + route.path"
    />
  </main>
</template>
