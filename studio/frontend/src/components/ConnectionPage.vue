<script setup lang="ts">
import { computed } from "vue";
import {
  baudrate,
  connect,
  competitionTargets,
  debugInfo,
  demoMode,
  disconnect,
  formatId,
  ports,
  project,
  refreshPorts,
  selectedPort,
  setDemo,
  switchDebugTarget,
  status
} from "../studio";

const flagLabels: { key: string; label: string }[] = [
  { key: "enabled", label: "Debug" },
  { key: "log", label: "日志" },
  { key: "telemetry", label: "遥测" },
  { key: "vartable", label: "VarTable" }
];

const diagnostics = computed(() => [
  { label: "收到字节", value: status.value.receivedBytes.toLocaleString() },
  { label: "CRC 错误", value: String(status.value.parserErrors) },
  { label: "丢弃帧", value: String(status.value.droppedFrames) },
  { label: "上次发送", value: `${status.value.lastSendMs} ms` }
]);
</script>

<template>
  <section class="page">
    <header class="page-head">
      <h1>连接</h1>
      <div class="page-tools">
        <span class="badge" :class="{ online: status.connected }">{{ status.connected ? "已连接" : "未连接" }}</span>
      </div>
    </header>

    <div class="panels">
      <article class="panel-card wide">
        <h2>调试目标</h2>
        <div class="form-row">
          <select title="调试目标" :value="project.debugTarget" :disabled="!competitionTargets.length" @change="switchDebugTarget">
            <option value="">未选择</option>
            <option v-for="target in competitionTargets" :key="target.name" :value="target.name">{{ target.name }} · {{ target.config }}</option>
          </select>
        </div>
        <p v-if="!competitionTargets.length" class="hint">此工程只有 Bench 目标，无法使用 Debug 串口、变量读写或演示模式。</p>
      </article>

      <template v-if="project.debugTarget">
      <article class="panel-card">
        <h2>串口</h2>
        <div class="form-row">
          <select v-model="selectedPort" :disabled="status.connected || demoMode" :title="project.configuredPort ? `配置默认：${project.configuredPort}` : '串口'">
            <option value="" disabled>选择串口</option>
            <option v-for="port in ports" :key="port.path" :value="port.path">{{ port.path }}</option>
          </select>
          <input v-model.number="baudrate" type="number" class="baud" :disabled="status.connected || demoMode" :title="`配置默认：${project.configuredBaudrate} baud`" />
        </div>
        <div class="form-row">
          <button v-if="!status.connected" class="primary" @click="connect">连接</button>
          <button v-else @click="disconnect">断开</button>
          <button class="ghost" @click="refreshPorts" :disabled="status.connected">刷新端口</button>
        </div>
      </article>

      <article class="panel-card">
        <h2>演示模式</h2>
        <div class="form-row">
          <label class="inline">
            <input type="checkbox" :checked="demoMode" @change="setDemo(($event.target as HTMLInputElement).checked)" />
            模拟 50 Hz 遥测（无硬件调试）
          </label>
        </div>
      </article>

      <article class="panel-card">
        <h2>链路诊断</h2>
        <dl class="diagnostics">
          <div v-for="item in diagnostics" :key="item.label">
            <dt>{{ item.label }}</dt>
            <dd>{{ item.value }}</dd>
          </div>
        </dl>
      </article>

      <article class="panel-card wide">
        <h2>Debug 配置</h2>
        <div class="form-row">
          <span
            v-for="flag in flagLabels"
            :key="flag.key"
            class="flag"
            :class="{ on: debugInfo?.flags?.[flag.key] }"
          >{{ flag.label }}</span>
          <span class="muted">debug.port：{{ debugInfo?.debugPort || "—" }}</span>
        </div>
        <table class="message-table">
          <thead>
            <tr><th>消息</th><th>ID</th></tr>
          </thead>
          <tbody>
            <tr v-for="message in debugInfo?.messages ?? []" :key="message.name">
              <td>{{ message.name }}</td>
              <td>{{ formatId(message.id) }}</td>
            </tr>
          </tbody>
        </table>
        <div class="form-row">
          <span class="muted">遥测字段：</span>
          <span v-for="field in debugInfo?.telemetryFields ?? []" :key="field" class="field-chip">{{ field }}</span>
          <span v-if="(debugInfo?.telemetryFields ?? []).length === 0" class="muted">未配置</span>
        </div>
      </article>
      </template>
    </div>
  </section>
</template>
