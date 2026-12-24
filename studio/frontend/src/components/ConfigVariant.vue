<script setup lang="ts">
import { computed } from "vue";
import { asMap, asString, setOptional, type ConfigMap } from "../configModel";

const props = defineProps<{ draft: ConfigMap }>();
const safety = computed(() => asMap(props.draft.safety));
const recovery = computed(() => asMap(safety.value.recovery));

const recoveryFields = [
  { key: "max_offline_ms", label: "最长离线时间 (ms)", min: 1, max: 600000, hint: "默认 2000" },
  { key: "drain_cycles", label: "重启前等待周期数", min: 1, max: 65534, hint: "默认 5" }
];

function setNumber(key: string, event: Event): void {
  const raw = (event.target as HTMLInputElement).value;
  setOptional(recovery.value, key, raw ? Number(raw) : undefined);
  setOptional(safety.value, "recovery", Object.keys(recovery.value).length ? recovery.value : undefined);
}

const issues = computed(() => {
  const messages: string[] = [];
  if (!Object.keys(recovery.value).length) return messages;
  for (const field of recoveryFields) {
    const value = recovery.value[field.key];
    if (value === undefined) continue;
    if (typeof value !== "number" || !Number.isInteger(value) || value < field.min || value > field.max) {
      messages.push(`${field.label} 必须是 ${field.min} 到 ${field.max} 之间的整数`);
    }
  }
  return messages;
});
</script>

<template>
  <div class="config-section">
    <header class="config-section-head">
      <h2>安全与恢复</h2>
    </header>
    <div class="config-grid">
      <div v-for="field in recoveryFields" :key="field.key" class="config-field">
        <label :for="field.key">{{ field.label }}</label>
        <input
          :id="field.key"
          type="number"
          :min="field.min"
          :max="field.max"
          :placeholder="field.hint"
          :value="asString(recovery[field.key])"
          @input="setNumber(field.key, $event)"
        />
      </div>
    </div>
    <p v-for="issue in issues" :key="issue" class="config-problem">{{ issue }}</p>
  </div>
</template>
