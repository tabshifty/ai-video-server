<script setup>
import request from '../api/request'
import { useFC2Check } from './fc2Check'

const { input, code, pending, message, results, check } = useFC2Check(request)
</script>

<template>
  <el-form-item label="FC2 详情检测">
    <div class="check">
      <el-input v-model="input" placeholder="FC2-PPV-123456 或商品 ID" maxlength="32" clearable
        aria-label="FC2 测试番号" :disabled="pending" @keydown.enter.prevent="check">
        <template #append>
          <el-button :disabled="!code || pending" :loading="pending" @click="check">检测全部</el-button>
        </template>
      </el-input>
      <small v-if="input.trim() && !code">请输入一个完整的 FC2 番号或 5 至 9 位商品 ID。</small>
      <small v-else>按已保存的 FC2 顺序检测启用站点，实际查询影片详情，不修改媒体库。</small>
      <div role="status">
        <span v-if="pending">正在逐站核对 {{ code }} 的资料…</span>
        <span v-else-if="message">{{ message }}</span>
        <template v-else-if="results.length">
          <strong>{{ code }}</strong> · 共检测 {{ results.length }} 个站点
          <div v-for="row in results" :key="row.site" class="result">
            <strong>{{ row.site }}</strong>
            <el-tag size="small" :type="row.status === '成功' ? 'success' : 'warning'">{{ row.status }}</el-tag>
            <small>{{ row.elapsed_ms }} 毫秒</small>
            <div v-if="row.fields?.length" class="fields">已获取 {{ row.fields.join('、') }}</div>
          </div>
        </template>
      </div>
    </div>
  </el-form-item>
</template>

<style scoped>
.check {
  display: grid;
  width: 100%;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-2);
  line-height: 1.6;
}
.result {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-1) var(--space-2);
  margin-top: var(--space-2);
  padding-top: var(--space-2);
  border-top: 1px solid var(--el-border-color-lighter);
}
.fields { flex-basis: 100%; }
</style>
