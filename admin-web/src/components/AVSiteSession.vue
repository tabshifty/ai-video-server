<script setup>
import { onMounted } from 'vue'
import request from '../api/request'
import { useAVSession, sessionHint } from './avSiteSession'

const props = defineProps({ site: { type: String, required: true } })
const isDB = props.site === 'javdb'
const { status, cookie, code, pending, message, result, run } = useAVSession(request, props.site)
onMounted(() => run('load'))
</script>

<template>
  <el-form-item :label="isDB ? 'JavDB 登录' : 'JavBus 年龄验证'">
    <div class="session">
      <el-space wrap>
        <el-tag v-if="status.source" type="info">
          {{ { saved: '已加密保存', env: '使用环境变量', none: '未配置会话' }[status.source] }}
        </el-tag>
        <a :href="isDB ? 'https://javdb.com' : 'https://www.javbus.com'" target="_blank" rel="noopener noreferrer">
          {{ isDB ? '打开 JavDB 登录' : '打开 JavBus 完成验证' }} ↗
        </a>
      </el-space>
      <small>在官网完成操作后，打开浏览器开发者工具的“网络”，刷新页面，复制本站页面请求头中 Cookie 的值。仅在可信的管理端填写。</small>
      <el-input v-model="cookie" type="password" autocomplete="new-password" :disabled="!!pending"
        placeholder="仅粘贴 Cookie 值，不会回显" @keydown.enter.prevent="cookie.trim() && run('save')" />
      <el-space wrap>
        <el-button type="primary" plain :loading="pending === 'save'" :disabled="!!pending || !cookie.trim()" @click="run('save')">
          保存本站会话
        </el-button>
        <el-popconfirm v-if="status.source === 'saved'" :title="status.has_env ? '清除后将恢复环境变量中的会话，确认清除？' : '确认清除本站会话？'"
          width="260" confirm-button-text="清除" cancel-button-text="取消" @confirm="run('clear')">
          <template #reference><el-button :disabled="!!pending">清除会话</el-button></template>
        </el-popconfirm>
        <small>会话单独保存，立即生效。</small>
      </el-space>
      <el-input v-model="code" maxlength="100" placeholder="输入本站已收录的番号" :disabled="!!pending"
        @input="message = ''; result = null" @keydown.enter.prevent="code.trim() && !cookie && run('check')">
        <template #append>
          <el-button :disabled="!!pending || !code.trim() || !!cookie" :loading="pending === 'check'" @click="run('check')">检测详情</el-button>
        </template>
      </el-input>
      <small>检测使用已保存的会话和代理，按实际刮削流程读取详情，不写入影片资料。受限后本站自动请求暂停 5 分钟，可手动复测。</small>
      <div v-if="message" role="status">
        <strong>{{ message }}</strong> {{ result?.session }} {{ sessionHint(message) }}
        <small v-if="result"> · {{ result.mode }} · {{ result.elapsed }} 毫秒</small>
      </div>
    </div>
  </el-form-item>
</template>

<style scoped>
.session { display: grid; grid-template-columns: minmax(0, 1fr); gap: 8px; width: 100%; line-height: 1.6; }
.session small { color: var(--el-text-color-regular); }
.session a { color: var(--el-color-primary); }
</style>
