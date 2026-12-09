# 二次开发与上游同步

本文说明如何在保留本仓库定制功能的同时，持续合并 `QuantumNous/new-api` 的更新。上游仓库地址来自项目现有的原项目链接。若本仓库后续改为跟随其他上游，请按实际仓库调整 remote 和分支名称。

## 分支与远程仓库

- `origin` 指向本二开仓库，用于保存和发布定制改动。
- `upstream` 指向原项目 `https://github.com/QuantumNous/new-api.git`，用于获取上游提交。
- `main` 作为本二开仓库的集成分支，包含已合并的上游更新和已确认的定制功能。
- 每项定制功能从 `main` 创建独立分支，完成后通过 Pull Request 合并回 `main`。

初次配置 `upstream` 远程：

```bash
git remote add upstream https://github.com/QuantumNous/new-api.git
git fetch upstream
git remote -v
```

如果 `upstream` 已存在，先确认它指向预期仓库，再更新地址：

```bash
git remote get-url upstream
git remote set-url upstream https://github.com/QuantumNous/new-api.git
```

## 开发定制功能

从最新的集成分支创建一项功能分支。分支名使用 `feature/`、`fix/` 或 `chore/` 前缀，并准确描述改动：

```bash
git switch main
git pull --ff-only origin main
git switch -c feature/short-feature-name
```

让提交保持聚焦，并在提交说明中写清定制目的。避免把不同功能、上游同步和格式化改动混进同一组提交。功能完成后运行与改动范围相符的检查，再通过 Pull Request 合并回 `main`。

## 定期合并上游更新

先确认工作区没有未提交改动，再从上游获取提交并合并到集成分支：

```bash
git status --short
git fetch upstream
git switch main
git merge --no-ff upstream/main
```

解决冲突时，逐项确认两边改动的业务意图。保留上游修复，并将本地定制重新应用到兼容的扩展位置。不要用整文件覆盖来消除冲突。完成后运行与改动范围相符的构建、测试和数据库验证，再提交合并结果并推送：

```bash
git push origin main
```

频繁同步小批量上游提交，能让每次冲突集中在较短的变更范围内。合并上游提交可保留双方历史，便于之后继续同步和追踪来源。

## 降低冲突的改动边界

- 先查找项目已有的配置项、接口、注册表、适配器和插件扩展点，再决定是否需要修改上游核心流程。
- 将新增业务逻辑放进职责明确的包或模块，减少对 `router/`、`controller/`、`service/`、`model/` 等共享入口文件的直接改动。
- 尽量让核心改动保持短小，并把定制逻辑放在明确的调用点，避免复制上游大段代码。
- 保持 `relaykit/`、`tokenkit/` 和 `pluginkit/` 的模块边界，遵守各模块独立构建的要求。
- 数据结构、数据库迁移、认证、计费和协议契约变更影响面较大，实施时按 [AGENTS.md](../../AGENTS.md) 中对应规则验证。
- 每次上游合并后检查本地定制提交和受影响文件，确认上游已调整的接口、配置、依赖和调用链仍与定制兼容。

查看本地独有提交和相对上游的改动文件：

```bash
git log --oneline upstream/main..main
git diff --stat upstream/main...main
```

## 冲突处理记录

解决重复出现的冲突时，记录冲突文件、本地定制目的、上游行为变化和最终处理方式。若某项定制长期需要修改同一处上游代码，应评估能否改用扩展点或将变更边界移到独立模块。该记录随功能 Pull Request 一起维护，帮助后续同步者理解决策背景。
