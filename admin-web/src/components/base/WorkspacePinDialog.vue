<script setup lang="ts">
import { ref } from 'vue'
import { pinOptions, pinned, setPinned } from './workspacePins'

const draft = ref<string[]>([])
const editing = ref(false)
function open() {
  draft.value = [...pinned.value]
  editing.value = true
}
function save() {
  setPinned(draft.value)
  editing.value = false
}
defineExpose({ open })
</script>

<template>
  <el-dialog v-model="editing" title="自定义常用入口" width="480px" append-to-body>
    <el-checkbox-group v-model="draft" class="pin-list">
      <el-checkbox v-for="item in pinOptions" :key="item.path" :value="item.path">{{ item.label }}</el-checkbox>
    </el-checkbox-group>
    <template #footer>
      <el-button @click="editing = false">取消</el-button>
      <el-button type="primary" @click="save">保存</el-button>
    </template>
  </el-dialog>
</template>

<style scoped>
.pin-list { display: grid; grid-template-columns: repeat(auto-fit, minmax(158px, 1fr)); gap: 6px; }
.pin-list .el-checkbox { margin-right: 0; }
@media (max-width: 640px) { .el-checkbox { min-height: 44px; } }
</style>
