<script setup>
import { computed, ref } from 'vue'
import { useRouter } from 'vue-router'
import { FolderOpened, Key, Link, MapLocation, Picture, Search, TopRight } from '@element-plus/icons-vue'
import WorkspacePinDialog from '../components/base/WorkspacePinDialog.vue'
import { pinnedLinks, pinned, setPinned } from '../components/base/workspacePins'
import Layout from '../components/Layout.vue'

const router = useRouter()
const pinsDialog = ref(null)

const ed2kToolHref = computed(() => router.resolve('/toolbox/ed2k').href)
const archiveImportHref = computed(() => router.resolve('/toolbox/archive-import').href)
const imageWorkbenchHref = computed(() => router.resolve('/toolbox/image-workbench').href)
const orphanFilesHref = computed(() => router.resolve('/toolbox/orphan-files').href)
const passwordVaultHref = computed(() => router.resolve('/toolbox/password-vault').href)
const chinaMapHref = computed(() => router.resolve('/toolbox/china-map').href)
</script>

<template>
  <Layout>
    <div class="page-shell toolbox-page" data-density="form">
      <div class="tool-catalogue work-columns">
        <div class="work-stack">
          <h2>媒体处理</h2>
          <p class="page-context-note">工具会在独立标签页打开，并保持当前管理端上下文。</p>

          <div class="tool-menu-grid" aria-label="工具箱菜单">
              <a class="tool-menu-item" :href="ed2kToolHref" target="_blank" rel="noopener noreferrer">
                <span class="tool-menu-item__icon">
                  <el-icon><Link /></el-icon>
                </span>
                <span class="tool-menu-item__content">
                  <strong>ED2K 链接生成器</strong>
                  <span>把多行 ED2K 文本转换为可点击链接。</span>
                </span>
                <span class="tool-menu-item__meta">
                  <el-icon><TopRight /></el-icon>
                  <span>新标签页打开</span>
                </span>
              </a>
              <a class="tool-menu-item" :href="archiveImportHref" target="_blank" rel="noopener noreferrer">
                <span class="tool-menu-item__icon">
                  <el-icon><FolderOpened /></el-icon>
                </span>
                <span class="tool-menu-item__content">
                  <strong>压缩包导入</strong>
                  <span>管理员上传 zip、rar、7z 压缩包后解包审核并导入媒体。</span>
                </span>
                <span class="tool-menu-item__meta">
                  <el-icon><TopRight /></el-icon>
                  <span>新标签页打开</span>
                </span>
              </a>
              <a class="tool-menu-item" :href="imageWorkbenchHref" target="_blank" rel="noopener noreferrer">
                <span class="tool-menu-item__icon">
                  <el-icon><Picture /></el-icon>
                </span>
                <span class="tool-menu-item__content">
                  <strong>图像生成工作台</strong>
                  <span>基于提示词和参考图生成、编辑、保存创作结果。</span>
                </span>
                <span class="tool-menu-item__meta">
                  <el-icon><TopRight /></el-icon>
                  <span>新标签页打开</span>
                </span>
              </a>
          </div>
          <h2>维护与查询</h2>
          <div class="tool-menu-grid" aria-label="维护与查询">
            <a class="tool-menu-item" :href="orphanFilesHref" target="_blank" rel="noopener noreferrer">
              <span class="tool-menu-item__icon">
                <el-icon><Search /></el-icon>
              </span>
              <span class="tool-menu-item__content">
                <strong>孤儿文件扫描</strong>
                <span>盘点存储目录中的未引用持久文件，并按扫描结果统一处理。</span>
              </span>
              <span class="tool-menu-item__meta">
                <el-icon><TopRight /></el-icon>
                <span>新标签页打开</span>
              </span>
            </a>
            <a class="tool-menu-item" :href="passwordVaultHref" target="_blank" rel="noopener noreferrer">
              <span class="tool-menu-item__icon">
                <el-icon><Key /></el-icon>
              </span>
              <span class="tool-menu-item__content">
                <strong>密码管理</strong>
                <span>记录外部服务、网站和设备的账号密码。</span>
              </span>
              <span class="tool-menu-item__meta">
                <el-icon><TopRight /></el-icon>
                <span>新标签页打开</span>
              </span>
            </a>
            <a class="tool-menu-item" :href="chinaMapHref" target="_blank" rel="noopener noreferrer">
              <span class="tool-menu-item__icon">
                <el-icon><MapLocation /></el-icon>
              </span>
              <span class="tool-menu-item__content">
                <strong>中国行政区划地图</strong>
                <span>逐级浏览省级、地级与县级行政区边界。</span>
              </span>
              <span class="tool-menu-item__meta">
                <el-icon><TopRight /></el-icon>
                <span>新标签页打开</span>
              </span>
            </a>
          </div>
        </div>
        <aside class="work-stack">
          <header class="pins-heading">
            <h2>常用入口</h2>
            <el-button text @click="pinsDialog.open()">编辑常用入口</el-button>
          </header>
          <div v-if="pinnedLinks.length" class="tool-links">
            <div v-for="item in pinnedLinks" :key="item.path">
              <RouterLink :to="item.path">{{ item.label }}<small>{{ item.groupLabel }}</small></RouterLink>
              <el-button @click="setPinned(pinned.filter(path => path !== item.path))">取消固定</el-button>
            </div>
          </div>
          <p v-else class="work-caption">还没有常用入口，可在此添加常用页面。</p>
        </aside>
      </div>
      <WorkspacePinDialog ref="pinsDialog" />
    </div>
  </Layout>
</template>

<style scoped>
.toolbox-page {
  display: grid;
  min-width: 0;
  gap: var(--space-4);
  overflow-x: clip;
}

.tool-menu-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: var(--space-3);
}

.tool-menu-item {
  display: grid;
  grid-template-columns: 1fr auto;
  grid-template-rows: auto minmax(0, 1fr);
  align-items: start;
  gap: var(--space-3);
  min-width: 0;
  min-height: 44px;
  padding: var(--space-5);
  border: 1px solid var(--line-soft);
  border-radius: 8px;
  box-shadow: none;
  color: var(--text-primary);
  background: var(--bg-surface);
  text-decoration: none;
  transition: border-color var(--motion-duration-base) var(--motion-easing-standard),
    box-shadow var(--motion-duration-base) var(--motion-easing-standard),
    background-color var(--motion-duration-base) var(--motion-easing-standard);
}

.tool-menu-item:hover,
.tool-menu-item:focus-visible {
  border-color: var(--line-strong);
  background: var(--bg-surface);
  box-shadow: var(--shadow-tier);
}

.tool-menu-item:focus-visible {
  outline: 3px solid var(--line-focus);
  outline-offset: 2px;
}

.tool-menu-item__icon {
  display: grid;
  width: calc(var(--space-8) + var(--space-2));
  height: calc(var(--space-8) + var(--space-2));
  place-items: center;
  border: 1px solid var(--line-soft);
  border-radius: var(--radius-md);
  color: var(--text-primary);
  background: var(--bg-surface-strong);
  font-size: var(--text-h1);
}

.tool-menu-item__content {
  grid-column: 1 / -1;
  grid-row: 2;
  display: grid;
  gap: var(--space-1);
  min-width: 0;
}

.tool-menu-item__content strong {
  overflow: hidden;
  font-size: var(--text-body);
  line-height: var(--leading-body);
  font-weight: 600;
}

.tool-menu-item__content span {
  overflow-wrap: anywhere;
  color: var(--text-secondary);
  font-size: var(--text-small);
  line-height: var(--leading-small);
}

.tool-menu-item__meta {
  grid-column: 2;
  grid-row: 1;
  align-self: start;
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  color: var(--text-muted);
  font-size: var(--text-caption);
  line-height: var(--leading-caption);
}

.tool-menu-item__icon { color: var(--primary-text); background: var(--selection-bg); border: none; }
.tool-menu-item:nth-child(3n+1) .tool-menu-item__icon { color: var(--info-600); background: var(--info-surface); }
.tool-menu-item:nth-child(3n) .tool-menu-item__icon { color: var(--success-600); background: var(--success-surface); }
h2 { margin: 0; font-size: 18px; }
.pins-heading, .tool-links > div { display: flex; align-items: center; justify-content: space-between; gap: 10px; }
.pins-heading { margin-top: 12px; }
.tool-links { background: var(--bg-surface); border-radius: var(--radius-md); border: 1px solid var(--line-soft); padding-inline: var(--space-5); }
.tool-links > div + div { border-top: 1px solid var(--line-soft); }
.tool-links a { color: var(--text-primary); text-decoration: none; padding-block: 14px; flex: 1; }
.tool-links a:hover { color: var(--primary-text); }
.tool-links small { display: block; margin-top: 4px; color: var(--text-muted); }

@media (max-width: 64rem) {
  .tool-menu-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 48rem) {
  .tool-menu-grid {
    grid-template-columns: 1fr;
  }
}

.tool-catalogue h2 { margin:0; font-size:var(--text-h2); }
.tool-catalogue .tool-menu-grid { grid-template-columns:minmax(0,1fr); }
.tool-catalogue .tool-menu-item { grid-template-rows:auto; display:grid; grid-template-columns:auto minmax(0,1fr) auto; align-items:center; gap:16px; min-height:0; padding:16px; }
.tool-catalogue .tool-menu-item__meta { grid-column:3; margin:0; }
.tool-catalogue .tool-menu-item__content { grid-row:1; grid-column:2; min-width:0; }
@media(max-width:48rem) {
  .tool-catalogue .tool-menu-item { gap:8px; padding:12px; }
  .tool-catalogue .tool-menu-item__meta > span { display:none; }
}
</style>
