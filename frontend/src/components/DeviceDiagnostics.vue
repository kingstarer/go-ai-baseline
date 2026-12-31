<script setup lang="ts">
import type { Diagnostic } from '../api/iot'
import { formatTime } from '../presentation'

defineProps<{ diagnostic: Diagnostic }>()
</script>

<template>
  <details class="diagnostic">
    <summary>查看协议诊断</summary>
    <dl class="record-meta">
      <div><dt>发送次数</dt><dd>{{ diagnostic.sendCount }}</dd></div>
      <div><dt>实际执行次数</dt><dd>{{ diagnostic.executionCount }}</dd></div>
      <div><dt>配置应用次数</dt><dd>{{ diagnostic.configApplyCount }}</dd></div>
      <div v-if="diagnostic.readbackAt"><dt>设备回读时间</dt><dd>{{ formatTime(diagnostic.readbackAt) }}</dd></div>
      <div v-if="diagnostic.requestNo"><dt>请求号</dt><dd>{{ diagnostic.requestNo }}</dd></div>
      <div v-if="diagnostic.correlationId"><dt>关联号</dt><dd>{{ diagnostic.correlationId }}</dd></div>
    </dl>
    <div v-if="diagnostic.rawRequest || diagnostic.rawResponse || diagnostic.rawObservation" class="split-code">
      <div v-if="diagnostic.rawRequest"><strong>原始请求</strong><pre>{{ JSON.stringify(diagnostic.rawRequest, null, 2) }}</pre></div>
      <div v-if="diagnostic.rawResponse"><strong>原始响应</strong><pre>{{ JSON.stringify(diagnostic.rawResponse, null, 2) }}</pre></div>
      <div v-if="diagnostic.rawObservation"><strong>原始采样</strong><pre>{{ JSON.stringify(diagnostic.rawObservation, null, 2) }}</pre></div>
    </div>
  </details>
</template>
