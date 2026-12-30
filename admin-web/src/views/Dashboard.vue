<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import * as echarts from 'echarts'
import { ArrowRight, Film, FolderOpened, List, Picture, Refresh, Upload, User } from '@element-plus/icons-vue'
import StudioOverview from '../components/StudioOverview.vue'
import { appearance } from '../components/adminAppearance'
import Layout from '../components/Layout.vue'
import SectionCard from '../components/base/SectionCard.vue'
import EmptyState from '../components/base/EmptyState.vue'
import MetricStrip from '../components/base/MetricStrip.vue'
import { getAdminStats } from '../api/admin'
import { buildDashboardMetricGroups, dashboardQuickActions } from './dashboard.helpers'

const stats = ref(null)
const loading = ref(false)
const errorMessage = ref('')
const chartRef = ref(null)
const metricIcons = { today: Upload, queue: List, disk: FolderOpened, users: User }
const actionIcons = { '/upload': Upload, '/tasks': List, '/videos': Film, '/images': Picture }
let chart = null
let chartObserver

const trendPoints = computed(() => {
  const points = stats.value?.weekly_upload_trend
  return Array.isArray(points) ? points : []
})
const trendAriaLabel = computed(() => {
  const detail = trendPoints.value.map((item) => `${item.day}：${item.count}`).join('；')
  return detail ? `近 7 天视频新增趋势：${detail}` : '近 7 天视频新增趋势：暂无数据'
})

const metricGroups = computed(() => buildDashboardMetricGroups(stats.value || {}))

function resolveColor(token) {
  if (typeof window === 'undefined' || !document?.documentElement) return ''
  const value = getComputedStyle(document.documentElement).getPropertyValue(token).trim()
  return value || ''
}

function withAlpha(color, alpha) {
  const normalized = String(color || '').trim()
  const alphaValue = Math.max(0, Math.min(1, Number(alpha)))
  if (normalized.startsWith('#')) {
    const hex = normalized.slice(1)
    const pairs =
      hex.length === 3
        ? hex.split('').map((ch) => ch + ch)
        : hex.length === 6
          ? [hex.slice(0, 2), hex.slice(2, 4), hex.slice(4, 6)]
          : null
    if (pairs) {
      const [r, g, b] = pairs.map((part) => Number.parseInt(part, 16))
      return `rgba(${r}, ${g}, ${b}, ${alphaValue})`
    }
  }
  const rgbMatch = normalized.match(/^rgb\(\s*([0-9]+)\s*,\s*([0-9]+)\s*,\s*([0-9]+)\s*\)$/i)
  if (rgbMatch) {
    const [, r, g, b] = rgbMatch
    return `rgba(${r}, ${g}, ${b}, ${alphaValue})`
  }
  return normalized
}

function prefersReducedMotion() {
  return typeof window !== 'undefined'
    && typeof window.matchMedia === 'function'
    && window.matchMedia('(prefers-reduced-motion: reduce)').matches
}

function renderChart() {
  const chartDom = chartRef.value
  if (chart && chart.getDom() !== chartDom) {
    disposeChart()
  }
  if (!chartDom || !trendPoints.value.length) return

  if (!chart) {
    chart = echarts.init(chartDom)
    if (typeof ResizeObserver === 'function') {
      chartObserver = new ResizeObserver(handleResize)
      chartObserver.observe(chartDom)
    } else {
      window.addEventListener('resize', handleResize)
    }
  }

  const primary = resolveColor('--primary')
  const primarySoft = resolveColor('--primary-soft')
  const textSecondary = resolveColor('--text-secondary')
  const lineSoft = resolveColor('--line-soft')

  chart.setOption({
    animation: !prefersReducedMotion(),
    grid: { left: 8, right: 16, top: 18, bottom: 8, containLabel: true },
    tooltip: {
      trigger: 'axis', confine: true, backgroundColor: resolveColor('--bg-surface'),
      borderColor: lineSoft, textStyle: { color: textSecondary }
    },
    xAxis: {
      type: 'category',
      data: trendPoints.value.map((item) => item.day),
      axisLine: { lineStyle: { color: lineSoft } },
      axisLabel: { color: textSecondary }
    },
    yAxis: {
      type: 'value',
      splitLine: { lineStyle: { color: lineSoft } },
      axisLabel: { color: textSecondary }
    },
    series: [
      {
        type: 'line',
        smooth: true,
        data: trendPoints.value.map((item) => item.count),
        symbolSize: 7,
        lineStyle: { width: 3, color: primary },
        itemStyle: { color: primary },
        areaStyle: {
          color: new echarts.graphic.LinearGradient(0, 0, 0, 1, [
            { offset: 0, color: withAlpha(primary, 0.28) },
            { offset: 1, color: withAlpha(primarySoft, 0.22) }
          ])
        }
      }
    ]
  })
}

async function load() {
  loading.value = true
  errorMessage.value = ''
  try {
    const nextStats = await getAdminStats()
    stats.value = nextStats
  } catch (error) {
    errorMessage.value = error?.message || '加载仪表盘失败'
  } finally {
    loading.value = false
  }
}

function handleResize() {
  chart?.resize()
}

onMounted(load)

watch([chartRef, trendPoints, appearance], renderChart, { flush: 'post' })

function disposeChart() {
  chartObserver?.disconnect()
  chartObserver = undefined
  window.removeEventListener('resize', handleResize)
  chart?.dispose()
  chart = null
}

onBeforeUnmount(disposeChart)

const showAnalysis = ref(false)
</script>

<template>
  <Layout>
    <template #header-actions>
      <el-button :icon="Refresh" :loading="loading" @click="load" aria-label="刷新工作台" title="刷新工作台" />
      <el-button type="primary" :icon="Upload" @click="$router.push('/upload')">上传视频</el-button>
    </template>

    <div class="page-shell dashboard-page" data-density="compact">
      <el-alert v-if="errorMessage" type="error" :closable="false" :title="errorMessage">
        <template #default><el-button link type="primary" @click="load">重试</el-button></template>
      </el-alert>

      <div v-if="loading && !stats" class="dashboard-loading" role="status" aria-live="polite">
        <span class="dashboard-sr-only">正在加载仪表盘…</span>
        <el-skeleton :rows="7" animated />
      </div>

      <template v-else-if="stats">
        <StudioOverview :stats="stats" />
        <div class="overview-analysis">
          <button type="button" class="analysis-toggle" :aria-expanded="showAnalysis" @click="showAnalysis = !showAnalysis">
            <strong>运行分析</strong><span>内容库存 · 近 7 天趋势 · 后台队列</span>
            <b>{{ showAnalysis ? '收起' : '展开' }}</b>
          </button>
          <div v-if="showAnalysis" class="work-stack">
            <MetricStrip :items="metricGroups.runtime" aria-label="运行摘要">
              <template #icon="{ item }">
                <el-icon class="runtime-icon" aria-hidden="true"><component :is="metricIcons[item.key]" /></el-icon>
              </template>
            </MetricStrip>
            <p class="page-context-note">今日新增按数据库当天创建的视频记录统计。后台队列含等待、执行、重试和定时任务，任务监控仅列转码记录。读数不可用时显示“—”。</p>

            <div class="dashboard-workspace">
              <div class="dashboard-workspace__main">
                <section class="dashboard-section" aria-label="内容库存">
                  <div class="dashboard-section__head">
                    <h2>内容库存</h2>
                  </div>
                  <MetricStrip :items="metricGroups.inventory" aria-label="内容库存" />
                </section>

                <SectionCard dense>
                  <template #title>近 7 天视频新增趋势</template>
                  <template #description>按天统计新增视频数量，单位为条</template>
                  <div
                    v-if="trendPoints.length"
                    ref="chartRef"
                    class="trend-chart"
                    role="img"
                    :aria-label="trendAriaLabel"
                  />
                  <EmptyState
                    v-else
                    title="暂无趋势数据"
                    description="后端暂未返回最近 7 天视频新增趋势"
                  />
                </SectionCard>
              </div>

              <nav class="dashboard-quick-actions" aria-label="常用入口">
                <div class="dashboard-quick-actions__head">
                  <h2>常用入口</h2>
                </div>
                <RouterLink
                  v-for="item in dashboardQuickActions"
                  :key="item.path"
                  :to="item.path"
                >
                  <el-icon aria-hidden="true"><component :is="actionIcons[item.path]" /></el-icon>
                  {{ item.label }}
                  <el-icon class="quick-arrow" aria-hidden="true"><ArrowRight /></el-icon>
                </RouterLink>
              </nav>
            </div>
          </div>
        </div>
      </template>
    </div>
  </Layout>
</template>

<style scoped>
.dashboard-page {
  display: grid;
  gap: var(--space-4);
  padding-bottom: var(--space-1);
}

.dashboard-sr-only {
  position: absolute;
  width: 1px;
  height: 1px;
  padding: 0;
  margin: -1px;
  overflow: hidden;
  clip: rect(0, 0, 0, 0);
  white-space: nowrap;
  border: 0;
}

.dashboard-workspace {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 240px;
  gap: var(--space-4);
  min-width: 0;
}

.dashboard-workspace__main,
.dashboard-section,
.dashboard-quick-actions {
  min-width: 0;
}

.dashboard-workspace__main {
  display: grid;
  gap: var(--space-4);
}

.dashboard-section {
  display: grid;
  gap: var(--space-2);
}

.dashboard-section__head,
.dashboard-quick-actions__head {
  display: flex;
  min-width: 0;
  align-items: baseline;
  justify-content: space-between;
  gap: var(--space-3);
  flex-wrap: wrap;
}

.dashboard-section h2,
.dashboard-quick-actions h2 {
  margin: 0;
  color: var(--text-primary);
  font-size: var(--text-h2);
  line-height: var(--leading-h2);
  font-weight: 600;
}

.runtime-icon {
  color: var(--primary-text);
  font-size: 18px;
}

.quick-arrow {
  margin-left: auto;
  color: var(--text-muted);
}

.dashboard-quick-actions {
  align-self: start;
  display: grid;
  gap: var(--space-1);
  padding: var(--space-4);
  border: 1px solid var(--line-soft);
  border-radius: var(--radius-md);
  background: var(--bg-surface);
}

.dashboard-quick-actions__head {
  margin-bottom: var(--space-1);
}

.dashboard-quick-actions a {
  display: flex;
  align-items: center;
  min-width: 0;
  min-height: 44px;
  gap: var(--space-3);
  padding: var(--space-2);
  border-radius: var(--radius-sm);
  color: var(--text-secondary);
  font-size: var(--text-body);
  line-height: var(--leading-small);
  overflow-wrap: anywhere;
  text-decoration: none;
  transition: background var(--motion-duration-fast) var(--motion-easing-standard),
    color var(--motion-duration-fast) var(--motion-easing-standard);
}

.dashboard-quick-actions a:hover {
  color: var(--primary-text);
  background: var(--primary-soft);
}

.dashboard-quick-actions a:focus-visible {
  outline: 2px solid var(--line-focus);
  outline-offset: 2px;
}

.trend-chart {
  height: 240px;
}

@media (max-width: 63.9375rem) {
  .dashboard-workspace {
    grid-template-columns: minmax(0, 1fr);
  }

  .dashboard-quick-actions {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .dashboard-quick-actions__head {
    grid-column: 1 / -1;
  }

  .dashboard-quick-actions a {
    min-height: 44px;
  }
}

.analysis-toggle { border:0; border-top:1px solid var(--line-soft); padding:18px 0; margin-bottom:8px; background:none; text-align:left; width:100%; display:flex; align-items:center; gap:14px; color:var(--text-primary); cursor:pointer; }
.analysis-toggle span { color:var(--text-muted); font-size:var(--text-small); }
.analysis-toggle b { margin-left:auto; color:var(--primary-text); font-size:var(--text-small); }
@media(max-width:32rem) { .analysis-toggle span { display:none; } }
</style>
