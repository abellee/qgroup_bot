<script setup>
import { onMounted, ref } from 'vue'
import { api } from '@/api'

const emit = defineEmits(['signed-out'])
const rows = ref([])
const total = ref(0)
const page = ref(1)
const busy = ref(false)
const error = ref('')
const generated = ref('')

function failed(e) {
  if (e.status === 401) emit('signed-out')
  error.value = e.message || '请求失败'
}

async function load(target = page.value) {
  busy.value = true
  error.value = ''
  try {
    const data = await api.bindingCodes(target)
    rows.value = data.items || []
    page.value = data.page
    total.value = data.total
  } catch (e) { failed(e) } finally { busy.value = false }
}

async function create() {
  busy.value = true
  error.value = ''
  generated.value = ''
  try {
    const data = await api.createBindingCode()
    generated.value = data.code
    await load(1)
  } catch (e) { failed(e) } finally { busy.value = false }
}

function time(value) {
  return new Date(value * 1000).toLocaleString('zh-CN', { timeZone: 'Asia/Shanghai', hour12: false })
}

onMounted(() => load())
</script>

<template>
  <div class="page-head">
    <h1>QQ 绑定</h1>
    <span class="badge">共 {{ total }} 条</span>
    <div class="spacer"></div>
    <button class="plain" :disabled="busy" @click="load()">刷新</button>
    <button :disabled="busy" @click="create">生成绑定码</button>
  </div>
  <p v-if="error" class="msg err" role="alert">{{ error }}</p>
  <div v-if="generated" class="card pad binding-generated" role="status">
    <label>新绑定码<input :value="generated" readonly aria-label="新绑定码" @focus="$event.target.select()"></label>
    <p class="hint">仅显示这一次，请复制并发给用户。24 小时内有效，只能使用一次。用户在机器人私聊中点击“绑定账号”，再输入此码。</p>
  </div>
  <p class="hint">无需选择后台账号。使用后会记录对应的 QQ 用户标识。</p>
  <div v-if="!busy && !rows.length" class="card empty">暂无绑定码</div>
  <ul v-else class="rows card" aria-label="绑定码记录">
    <li v-for="row in rows" :key="row.id">
      <div class="row-main">
        <div class="row-title">{{ row.hint }} <span class="badge" :class="row.bound_at ? 'on' : 'off'">{{ row.bound_at ? '已绑定' : row.expires_at <= Date.now() / 1000 ? '已过期' : '待使用' }}</span></div>
        <div v-if="row.user_openid" class="row-sub">QQ 用户标识：{{ row.user_openid }}</div>
        <div class="row-meta">生成于 {{ time(row.created_at) }}</div>
      </div>
      <div class="row-meta">{{ row.bound_at ? '绑定于 ' + time(row.bound_at) : '有效期至 ' + time(row.expires_at) }}（北京时间）</div>
    </li>
  </ul>
  <div class="page-pagination">
    <button class="plain small" :disabled="busy || page <= 1" @click="load(page - 1)">上一页</button>
    <span>第 {{ page }} / {{ Math.max(1, Math.ceil(total / 50)) }} 页</span>
    <button class="plain small" :disabled="busy || page * 50 >= total" @click="load(page + 1)">下一页</button>
  </div>
</template>
