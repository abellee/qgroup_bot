<script setup>
import { onMounted, ref } from 'vue'
import { api } from '@/api'

const emit = defineEmits(['signed-out'])
const rows = ref([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(50)
const loading = ref(false)
const error = ref('')

async function load(target = page.value) {
  loading.value = true
  error.value = ''
  try {
    const data = await api.membershipEvents(target)
    rows.value = data.items || []
    total.value = data.total
    page.value = data.page
    pageSize.value = data.page_size
  } catch (e) {
    if (e.status === 401) emit('signed-out')
    error.value = e.message || '读取失败'
  } finally {
    loading.value = false
  }
}

function time(timestamp) {
  return new Date(timestamp * 1000).toLocaleString('zh-CN', { timeZone: 'Asia/Shanghai', hour12: false })
}

onMounted(() => load())
</script>

<template>
  <div class="page-head">
    <h1>入退群记录</h1>
    <span class="badge">共 {{ total }} 条</span>
    <div class="spacer"></div>
    <button class="plain" :disabled="loading" @click="load()">刷新</button>
  </div>
  <p v-if="error" class="msg err" role="alert">{{ error }}</p>
  <p v-if="loading" role="status">正在读取…</p>
  <div v-else-if="!rows.length && !error" class="card empty">暂无入退群记录</div>
  <ul v-else class="rows card" aria-label="入退群记录">
    <li v-for="row in rows" :key="row.event_id">
      <div class="row-main">
        <span class="badge" :class="row.present ? 'on' : 'warn'">{{ row.present ? '入群' : '退群' }}</span>
        <div class="row-sub">群标识：{{ row.group_openid }}</div>
        <div class="row-sub">成员标识：{{ row.member_openid }}</div>
        <details v-if="row.callback" class="callback-details">
          <summary>完整回调 JSON</summary>
          <pre>{{ JSON.stringify(row.callback, null, 2) }}</pre>
        </details>
        <div v-else class="row-meta">旧记录未保存完整回调</div>
      </div>
      <div class="row-meta">{{ time(row.timestamp) }}（北京时间）</div>
    </li>
  </ul>
  <div class="page-pagination">
    <button class="plain small" :disabled="loading || page <= 1" @click="load(page - 1)">上一页</button>
    <span>第 {{ page }} / {{ Math.max(1, Math.ceil(total / pageSize)) }} 页</span>
    <button class="plain small" :disabled="loading || page * pageSize >= total" @click="load(page + 1)">下一页</button>
  </div>
</template>
