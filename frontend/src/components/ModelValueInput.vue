<script setup lang="ts">
import { computed } from 'vue'
import type { ValueDraft, ValueField } from '../modelValues'
import { modelLabel } from '../presentation'

const props = defineProps<{ field: ValueField; required?: boolean; disabled?: boolean }>()
const model = defineModel<ValueDraft>()
const text = computed({
  get: () => String(model.value ?? ''),
  set: (value: string) => { model.value = value },
})
const numeric = computed(() => ['float', 'double', 'int32', 'int64', 'enum', 'date'].includes(props.field.dataType))
const decimal = computed(() => props.field.dataType === 'float' || props.field.dataType === 'double')
</script>

<template>
  <label class="field-stack">
    <span>{{ modelLabel(field.name) }}<template v-if="field.unit">（{{ field.unit }}）</template><span v-if="required" class="required-mark"> *</span></span>
    <select v-if="field.dataType === 'bool'" v-model="model" :required="required" :disabled="disabled">
      <option value="">请选择</option><option :value="true">是</option><option :value="false">否</option>
    </select>
    <select v-else-if="field.dataType === 'enum' && field.options?.length" v-model="model" :required="required" :disabled="disabled">
      <option value="">请选择</option><option v-for="item in field.options" :key="item.value" :value="item.value">{{ modelLabel(item.name) }}（{{ item.value }}）</option>
    </select>
    <textarea v-else-if="field.dataType === 'struct' || field.dataType === 'array'" v-model="text" rows="2" :placeholder="field.dataType === 'struct' ? '{}' : '[]'" :required="required" :disabled="disabled"></textarea>
    <input v-else-if="numeric" v-model.number="model" type="number" :min="field.specs?.min" :max="field.specs?.max" :step="decimal ? 'any' : 1" :placeholder="field.dataType === 'date' ? '毫秒时间戳' : undefined" :required="required" :disabled="disabled" />
    <input v-else v-model="model" type="text" :minlength="field.specs?.minLength" :maxlength="field.specs?.maxLength" :required="required" :disabled="disabled" />
  </label>
</template>
