<script setup lang="ts">
import { onMounted, onUnmounted, shallowRef } from 'vue'
import type { GuardState } from '../views/cloudGuard'
import request from '../api/request'
const notice = shallowRef('')
let timer: number
async function check() {
  if (document.hidden || !localStorage.getItem('admin_token')) return
  try {
    const s = await request.get('/admin/cloud-guard') as unknown as GuardState
    notice.value = s.config.notify ? (s.risk || (s.wait_seconds > 0 ? '近期访问连续异常，后台任务正在冷却' : '')) : ''
  } catch { notice.value = '' }
}
onMounted(() => { check(); timer = window.setInterval(check, 60000) })
onUnmounted(() => window.clearInterval(timer))
</script>
<template>
  <el-alert v-if="notice" type="warning" show-icon :closable="false" style="margin-bottom: 12px">
    <template #title>115 后台任务暂停 · {{ notice }}　<router-link to="/cloud-guard">查看保护中心</router-link></template>
  </el-alert>
</template>
