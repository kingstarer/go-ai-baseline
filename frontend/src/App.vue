<script setup lang="ts">
import { RouterLink, RouterView } from 'vue-router'
</script>

<template>
  <header class="app-header">
    <span class="brand">Go AI Baseline · IoT</span>
    <nav class="nav">
      <RouterLink to="/devices">设备</RouterLink>
      <RouterLink to="/products">产品</RouterLink>
      <RouterLink to="/thing-models">物模型</RouterLink>
    </nav>
  </header>
  <main class="app-main">
    <RouterView />
  </main>
</template>
