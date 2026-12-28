import { createRouter, createWebHistory } from 'vue-router'
import { useAuthStore } from '../stores/auth'
import { resolveRouterHistoryBase } from './historyBase'
import Login from '../views/Login.vue'
import Dashboard from '../views/Dashboard.vue'
import VideoList from '../views/VideoList.vue'
import DramaManage from '../views/DramaManage.vue'
import DramaDetail from '../views/DramaDetail.vue'
import PendingDeleteShorts from '../views/PendingDeleteShorts.vue'
import VideoUpload from '../views/VideoUpload.vue'
import TvAppManage from '../views/TvAppManage.vue'
import IPTVManage from '../views/IPTVManage.vue'
import ScrapePreview from '../views/ScrapePreview.vue'
import AVManualScrape from '../views/AVManualScrape.vue'
import UserManage from '../views/UserManage.vue'
import ActorManage from '../views/ActorManage.vue'
import FilmCollections from '../views/FilmCollections.vue'
import CollectionManage from '../views/CollectionManage.vue'
import ImageManage from '../views/ImageManage.vue'
import ImageCollectionManage from '../views/ImageCollectionManage.vue'
import SystemSettings from '../views/SystemSettings.vue'
import TaskMonitor from '../views/TaskMonitor.vue'
import ForumPostList from '../views/ForumPostList.vue'
import CloudDownloadList from '../views/CloudDownloadList.vue'
import Toolbox from '../views/Toolbox.vue'
import ToolboxEd2k from '../views/ToolboxEd2k.vue'
import ToolboxArchiveImport from '../views/ToolboxArchiveImport.vue'
import ArchiveImportWorkspace from '../views/ArchiveImportWorkspace.vue'
import ToolboxImageWorkbench from '../views/ToolboxImageWorkbench.vue'
import ToolboxOrphanFiles from '../views/ToolboxOrphanFiles.vue'
import ToolboxPasswordVault from '../views/ToolboxPasswordVault.vue'
import ToolboxChinaMap from '../views/ToolboxChinaMap.vue'

const routes = [
  { path: '/login', component: Login, meta: { public: true } },
  { path: '/', redirect: '/dashboard' },
  { path: '/dashboard', component: Dashboard },
  { path: '/videos', component: VideoList },
  { path: '/tv-series', component: () => import('../views/TvSeriesManage.vue') },
  { path: '/dramas', component: DramaManage },
  { path: '/dramas/:id', component: DramaDetail },
  { path: '/short-pending-delete', component: PendingDeleteShorts },
  { path: '/tv-app', component: TvAppManage },
  { path: '/iptv', component: IPTVManage },
  { path: '/telegram', redirect: '/dashboard' },
  { path: '/upload', component: VideoUpload },
  { path: '/scrape', component: ScrapePreview },
  { path: '/av-scrape', component: AVManualScrape },
  { path: '/actors', component: ActorManage },
  { path: '/movie-collections', component: FilmCollections, props: { kind: 'movie' } },
  { path: '/av-collections', component: FilmCollections, props: { kind: 'av' } },
  { path: '/collections', component: CollectionManage },
  { path: '/images', component: ImageManage },
  { path: '/image-collections', component: ImageCollectionManage },
  { path: '/users', component: UserManage },
  { path: '/toolbox', component: Toolbox },
  { path: '/toolbox/ed2k', component: ToolboxEd2k },
  { path: '/toolbox/archive-import', component: ToolboxArchiveImport },
  { path: '/toolbox/archive-import/:id', name: 'ArchiveImportWorkspace', component: ArchiveImportWorkspace },
  { path: '/toolbox/image-workbench', component: ToolboxImageWorkbench },
  { path: '/toolbox/orphan-files', component: ToolboxOrphanFiles },
  { path: '/toolbox/password-vault', component: ToolboxPasswordVault },
  { path: '/toolbox/china-map', component: ToolboxChinaMap },
  { path: '/settings', component: SystemSettings },
  { path: '/tasks', component: TaskMonitor },
  { path: '/forum-posts', component: ForumPostList },
  { path: '/cloud-guard', component: () => import('../views/CloudGuard.vue') },
  { path: '/ltx', component: () => import('../views/LtxCatalogue.vue') },
  { path: '/cloud-downloads/:id/archive-import', name: 'CloudArchiveImport', component: CloudDownloadList, meta: { title: '115 云下载' } },
  { path: '/cloud-downloads', name: 'CloudDownloadList', component: CloudDownloadList, meta: { title: '115 云下载' } }
]

const router = createRouter({
  history: createWebHistory(resolveRouterHistoryBase(import.meta.env.BASE_URL)),
  routes
})

router.beforeEach((to) => {
  const auth = useAuthStore()
  if (to.meta.public) return true
  if (!auth.isAuthed) return { path: '/login', query: { redirect: to.fullPath } }
  if (!auth.isAdmin) {
    auth.logout()
    return '/login'
  }
  return true
})

export default router
