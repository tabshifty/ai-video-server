<script setup>
import { reactive, ref } from 'vue'
import { returnPath } from '../router/historyBase'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import PageHeader from '../components/base/PageHeader.vue'
import { useAuthStore } from '../stores/auth'
import brandIcon from '../assets/video-server.svg'
import AppearanceToggle from '../components/base/AppearanceToggle.vue'

const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const loading = ref(false)
const form = reactive({ username: '', password: '' })

async function submit() {
  if (loading.value) return
  loading.value = true
  try {
    await auth.login(form)
    if (!auth.isAdmin) {
      ElMessage.error('当前账号不是管理员')
      await auth.logout()
      return
    }
    ElMessage.success('登录成功')
    await router.replace(returnPath(route.query.redirect, router.resolve))
  } catch (e) {
    ElMessage.error(e.message || '登录失败')
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <main class="login-page" data-density="form">
    <div class="login-layout">
      <div class="login-signature" aria-hidden="true">
        <div class="film-frame">
          <img :src="brandIcon" alt="" />
        </div>
        <strong>Video Server</strong>
      </div>
      <section class="login-card" aria-label="管理员登录">
        <div class="login-brand">
          <img class="login-brand__mark" :src="brandIcon" alt="" />
          <div class="login-brand__copy">
            <strong>Video Server</strong>
          </div>
          <AppearanceToggle />
        </div>

        <PageHeader title="管理员登录" subtitle="请使用具有后台权限的账号继续" />

        <el-form class="login-form" label-position="top" @submit.prevent="submit">
          <el-form-item label="用户名">
            <el-input v-model="form.username" placeholder="admin" autocomplete="username" />
          </el-form-item>
          <el-form-item label="密码">
            <el-input v-model="form.password" type="password" show-password autocomplete="current-password" />
          </el-form-item>
          <el-button type="primary" :loading="loading" class="login-btn" native-type="submit">登录</el-button>
        </el-form>
      </section>
    </div>
  </main>
</template>

<style scoped>
.login-page {
  min-height: 100vh;
  min-height: 100dvh;
  min-width: 0;
  display: grid;
  align-items: center;
  overflow-x: clip;
  justify-items: center;
  grid-template-columns: minmax(0, 1fr);
  padding: var(--space-6);
  background: var(--bg-canvas);
}

.login-card {
  width: min(100%, calc(var(--space-12) * 9));
  display: grid;
  gap: var(--space-6);
  padding: var(--space-6);
  border: 1px solid var(--line-soft);
  border-radius: var(--radius-lg);
  background: var(--bg-surface);
}

.login-brand {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: var(--space-3);
}

.login-brand__mark { width: 36px; height: 32px; }

.login-brand__copy { flex: 1; min-width: 0; }
.login-brand__copy strong { color: var(--text-primary); font-size: 20px; font-weight: 650; }

.login-form :deep(.el-form-item) {
  margin-bottom: var(--space-4);
}

.login-form :deep(.el-form-item__label) {
  padding-bottom: var(--space-2);
  color: var(--text-primary);
  font-weight: 600;
}

.login-form :deep(.el-input__wrapper) {
  min-height: calc(var(--space-12) - var(--space-1));
}

.login-form :deep(.el-input__inner) {
  color: var(--text-primary);
}

.login-btn {
  width: 100%;
  min-height: calc(var(--space-12) - var(--space-1));
  margin-top: var(--space-1);
  font-weight: 600;
}

@media (max-width: 32.5rem) {
  .login-page {
    padding: var(--space-4);
  }

  .login-card {
    padding: var(--space-5);
  }
}

.login-layout { width:min(100%,840px); display:grid; grid-template-columns:minmax(0,1fr) minmax(0,1.1fr); border:1px solid var(--line-soft); border-radius:var(--radius-lg); overflow:hidden; background:var(--bg-surface); }
.login-layout .login-card { width:100%; padding:clamp(24px,4vw,48px); border:0; align-content:center; gap:18px; }
.login-signature { background:var(--bg-surface-muted); display:grid; gap:20px; place-content:center; justify-items:center; }
.login-signature strong { font-weight:600; font-size:26px; }
.film-frame { position:relative; width:200px; height:156px; display:grid; place-items:center; background:var(--bg-surface); border-radius:var(--radius-sm); border:1px solid var(--line-soft); }
.film-frame:before, .film-frame:after { position:absolute; content:""; width:166px; height:8px; border-top:8px dashed var(--line-strong); height:0; }
.film-frame:before { top:12px; }
.film-frame:after { bottom:12px; }
.film-frame img { width:84px; }
@media(min-width:48rem) {
  .login-brand .login-brand__copy, .login-brand .login-brand__mark { display:none; }
  .login-brand { justify-content:flex-end; }
}
@media(max-width:47.9375rem) {
  .login-layout { width:min(100%,430px); grid-template-columns:minmax(0,1fr); }
  .login-signature { display:none; }
}
</style>
