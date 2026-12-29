# AGENTS.md

## Scope
- This file applies to the entire repository: `D:\workspace\git\App\video-test`.
- If a deeper `AGENTS.md` is added later, deeper scope overrides parent scope for files under that directory.

## Repository Snapshot
- This repo currently contains:
  - `android-app`（Android 手机端工程）
  - `android-tv-app`（Android TV 独立工程）
  - `.codex/skills/agents-md` (skill definition for generating AGENTS docs)
  - `.codex/skills/ui-ux-pro-max` (UI/UX skill assets/scripts)

## Global Rules
- 用户提出新功能时，先理清用户的目标、需求范围和预期效果，有疑问先向用户澄清。理解完整后，用自己的话向用户整体复述需求，**必须等用户明确确认后，才能开始编写或修改代码**。
- 修复 Bug、常规部署、推送、重启等任务无需走上述需求复述和确认流程。
- Keep changes minimal and scoped to the requested task.
- Do not modify skill files under `.codex/skills/*` unless the task is explicitly about skill authoring.
- 禁止使用 Superpowers 技能包及其工作流。即使相关 skill 出现在可用技能列表、自动触发规则或历史计划中，也不得读取或调用其 `SKILL.md`、脚本、`superpowers:` 命名空间或 `.superpowers/` 产物；除非更高优先级指令明确要求，否则统一使用仓库本地流程完成任务。
- Prefer fast search/read commands (`rg`, targeted file reads) over broad scans.
- Before claiming completion, run only the verifications that actually exist in this repo.
- 所有 Markdown 文件以及前端面向用户的界面文案默认必须使用中文；仅在任务明确要求其他语言时可例外。
- 中文内容必须保证编码与显示正确，禁止出现乱码（包括 Markdown、注释、界面文案）。
- Git 提交信息默认使用中文，且必须无乱码。
- App 功能修改必须同步更新受影响 App 的版本号：手机端为 `android-app/app/build.gradle.kts`，TV 端为 `android-tv-app/tv-app/build.gradle.kts`；默认 `versionCode +1`，`versionName` 的 patch 位 `+1`。
- 每次功能更新必须在根级 `CONTEXT.md` 追加技术沉淀，记录长期有效的术语、架构决策、接口约定、兼容策略或踩坑经验，避免只写临时进度流水账。

## Change Management Rules
- Every change must be rollbackable:
  - Prefer small, scoped commits.
  - Keep migration and code changes reversible where practical.
- Every completed change must be committed to git; do not leave accepted work only in the working tree.
- When the user asks to complete tasks under `tasks/`, inspect each task directory and execute its documents in this order:
  - Skip task directories that already contain `DONE.md`; treat them as completed unless the user explicitly asks to reopen or review that specific task.
  1. `prd.md`：先读需求与验收标准，确认范围、非目标和版本/文档要求。
  2. `implement.md`：再按实现方案落地，若方案与代码现状冲突，先回到 PRD 校准并在 `plan.md` 记录取舍。
  3. `review.md`：最后按评审/验收脚本逐项验证，不能跳过 review 阶段直接宣称完成。
  - After the user confirms a task has passed their testing, mark that task complete by adding `tasks/<任务名>/DONE.md` with completion date, related commit, and verification summary, then commit that marker.
  - If a task directory lacks one of these files, record the gap in `plan.md` and proceed only when the missing step is unnecessary or can be reconstructed from local context.
- 复杂任务先通过代码与现有文档收口需求和边界，在 `plan.md` 记录方案后再实施；代码完成后按风险执行定向验证和必要的独立评审，存在阻塞问题时修复并复验后才能宣布完成。该流程不得依赖 Superpowers skills。
- `plan.md` is mandatory and append-only for progress tracking:
  - Every new plan must be appended as an incremental entry.
  - Every implementation update must append what changed (not overwrite old entries).
  - Maintain reverse-chronological entries with date/time, summary, affected files, and verification status.
  - 纯部署、推送、重启、健康检查、镜像同步等不产生仓库开发变更的非开发操作，无需写入 `plan.md`；仅当操作伴随代码、配置或迁移变更，或暴露长期兼容约束、未解决阻塞时记录结论。

## Module Map (Current)
| Module | Path | Purpose | Notes |
|---|---|---|---|
| Root workspace | `.` | Project root and coordination point | Put cross-module rules here |
| Android app | `android-app` | 手机端 Android 工程 | 已有模块级 AGENTS.md |
| Android TV app | `android-tv-app` | TV 独立 Android 工程 | 已与手机端源码目录隔离 |
| Hermes 集成 | `integrations/` | 独立 Hermes 扩展及可回滚安装补丁 | 源码在本仓库维护，Hermes 侧独立安装；见模块级 AGENTS.md |
| Agents skill | `.codex/skills/agents-md` | AGENTS.md generation guidance | Treat as managed skill content |
| UI/UX skill | `.codex/skills/ui-ux-pro-max` | UI/UX reference assets and scripts | Read-only unless requested |

## Cross-Domain Workflow
- Current state: `android-app` 与 `android-tv-app` 是相互隔离的独立 App 工程，暂无共享运行时代码依赖。
- When adding a real module (for example `frontend/` or `backend/`):
  - Create a nested `AGENTS.md` in that module root.
  - Document run/test/build commands owned by that module.
  - Document contracts between modules (API schema, shared types, env vars).

## Verification Guidance
- For documentation-only edits (like this file), no build/test is required.
- For future code modules, include in that module's `AGENTS.md`:
  - local run command
  - test command
  - build/lint command
  - required environment variables

## Maintenance
- Keep this file concise; move long details to module-level `AGENTS.md`.
- Update the module map whenever top-level directories or ownership boundaries change.
