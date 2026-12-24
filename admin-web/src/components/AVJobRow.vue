<script setup>
import { computed, ref } from 'vue'
import { ArrowDown, RefreshRight } from '@element-plus/icons-vue'

const props = defineProps({
  job: { type: Object, required: true },
  singleModeLabel: String,
  busy: Boolean,
})
defineEmits(['retry', 'review'])
const expanded = ref(false)
const tones = {
  已确认: 'success', 成功: 'success', 失败: 'danger', 部分成功: 'warning', 待人工确认: 'warning', 没有匹配: 'warning',
  执行中: 'active',
}
const results = computed(() => props.job.message?.split(' · ').filter(Boolean) || [])
const canRetry = computed(() => ['失败', '部分成功', '没有匹配'].includes(props.job.state))
const retryLabel = computed(() => props.job.mode === 'fc2_missing' ? '重试 FC2 补抓' : '重试未成功来源')
</script>

<template>
  <article>
    <div class="job" :class="{ retryable: canRetry }">
      <button class="toggle" :aria-expanded="expanded" @click="expanded = !expanded">
        <span class="state" :class="tones[job.state]">{{ job.state }}</span>
        <span class="info">
          <strong :title="job.title">{{ job.title || job.video }}</strong>
          <span v-if="singleModeLabel || job.site" class="meta">
            {{ [singleModeLabel, job.site].filter(Boolean).join(' · ') }}
            <template v-if="singleModeLabel"> · 批次 <code>{{ job.batch.slice(0, 8) }}</code></template>
          </span>
        </span>
        <el-icon><ArrowDown /></el-icon>
      </button>
      <el-button v-if="canRetry"
        class="retry" text :icon="RefreshRight" :disabled="busy" :title="retryLabel" :aria-label="retryLabel"
        @click="$emit('retry')">重试</el-button>
    </div>
    <div v-if="job.date_review" class="date-review">
      <span>{{ job.date_review === '待选择' ? '发行日期不一致' : '已确认 ' + job.date_review }}</span>
      <el-button type="primary" plain :disabled="busy" @click="$emit('review')">
        {{ job.date_review === '待选择' ? '选择发行日期' : '查看选择' }}
      </el-button>
    </div>
    <div v-if="expanded" class="detail">
      <ul v-if="results.length">
        <li v-for="(result, index) in results" :key="index">{{ result }}</li>
      </ul>
      <span v-else>{{ ['等待', '执行中'].includes(job.state) ? '任务结束后可查看来源结果。' : '暂无详细信息' }}</span>
      <p v-if="!job.date_review && ['待人工确认', '没有匹配'].includes(job.state)">
        <router-link :to="{ path: '/av-scrape', query: { video_id: job.video } }">打开手动刮削，核对候选</router-link>
      </p>
      <p v-if="!job.date_review && /人工确认|发行信息冲突/.test(job.message)">请在共享发行资料的来源历史中核对候选。</p>
      <p v-if="/需要登录|需要年龄验证|需要人机验证|会话不可用/.test(job.message)">
        请在 <router-link to="/av-scrape">AV 刮削配置</router-link> 的“站点与会话”中核对访问状态。JavDB 和 JavBus 可更新会话后重试。
      </p>
      <p v-else-if="/地区限制|访问受限/.test(job.message)">请核对站点服务范围、访问权限及请求频率。</p>
    </div>
  </article>
</template>

<style scoped>
article + article { border-top: 1px solid var(--line-soft); }
.job { position: relative; }
.toggle {
  display: grid;
  grid-template-columns: 88px minmax(0, 1fr) auto;
  align-items: center;
  gap: 12px;
  width: 100%;
  padding: 14px 8px;
  background: none;
  border: 0;
  border-radius: var(--radius-sm);
  font: inherit;
  text-align: left;
  line-height: 1.5;
  color: var(--text-muted);
  cursor: pointer;
}
.toggle:hover, .toggle[aria-expanded=true], .detail { background: var(--bg-surface-muted); }
.toggle[aria-expanded=true] { border-radius: var(--radius-sm) var(--radius-sm) 0 0; }
.toggle[aria-expanded=true] .el-icon { transform: rotate(180deg); }
.state {
  justify-self: start;
  font-size: var(--text-caption);
  font-weight: 600;
  border-radius: var(--radius-full);
  padding: 4px 10px;
  color: var(--info-600);
  background: var(--bg-surface-strong);
}
.success { color: var(--success-600); background: var(--success-surface); }
.warning { color: var(--warning-600); background: var(--warning-surface); }
.danger { color: var(--danger-600); background: var(--danger-surface); }
.active { color: var(--primary-text); background: var(--primary-soft); }
.info { overflow-wrap: anywhere; }
.info strong { display: block; color: var(--text-primary); font-weight: 600; }
.toggle[aria-expanded=false] strong { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.meta { display: block; margin-top: 4px; font-size: var(--text-caption); }
.meta code { font-family: var(--font-mono); }
.retryable .info { padding-right: 76px; }
.retry { position: absolute; top: 50%; right: 28px; transform: translateY(-50%); }
.date-review {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px 12px;
  padding: 0 8px 12px;
  color: var(--text-secondary);
  font-size: var(--text-small);
}
.detail {
  padding: 0 16px 14px;
  margin-bottom: 12px;
  border-radius: 0 0 var(--radius-sm) var(--radius-sm);
  color: var(--text-secondary);
  font-size: var(--text-small);
  line-height: 1.65;
  overflow-wrap: anywhere;
}
.detail ul {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 210px), 1fr));
  gap: 6px 20px;
  margin: 0;
  padding: 12px 0 0 16px;
  border-top: 1px solid var(--line-soft);
}
.detail li::marker { color: var(--text-muted); }
.detail p { margin: 8px 0 0; color: var(--warning-600); }
.detail a { color: inherit; text-decoration: underline; }
@media (max-width: 540px) {
  .toggle { grid-template-columns: 1fr auto; gap: 8px; }
  .info { grid-row: 2; grid-column: 1 / -1; }
  .retryable .info { padding-right: 0; }
  .retry { min-height: 40px; top: 7px; transform: none; }
}
</style>
