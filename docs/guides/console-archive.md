# 管理界面（React）为何撤出

## 决定

2026-11，项目暂停管理界面，专注 API、领域逻辑与架构。理由是：

- 现阶段最重要的是**模型正确性**：用户生命周期、群组/平台的作用域、授权语义；
- 界面会反复跟着模型改，先做界面会把时间花在排版和重复适配上；
- 接口已经有 OpenAPI 与集成测试，用 `curl` / 脚本就能完整验证业务链路。

界面需求没有丢：全量交互点（页面、字段、动作、状态）已整理在
[`docs/reference/interaction-inventory.md`](../reference/interaction-inventory.md)，等逻辑稳定后再按清单设计。

2026-11-26 补记：重新加入了**只做登录、加入码激活、校内注册和本人账号页**的
[`web/auth-portal`](../../web/auth-portal)（见 [`auth-portal.md`](./auth-portal.md)）。
它不承担任何管理操作，管理界面本身仍然暂停。

## 撤出方式

- `web/iam-console/` 从当前分支删除，**未从 Git 历史删除**；
- 构建链不再安装 Node、不构建前端：`Makefile`、`build-and-stage.sh`、Docker Compose 均已调整；
- 生产 根路径改为一个静态说明页（`deployment/prod/static/index.html`），只列出 API 入口；
- 相关部署脚本 `deploy-web.sh` → `deploy-api-root.sh`。

## 如何恢复

界面代码最后出现在提交 `2d97d85`（`feat: user onboarding with JIT provisioning, invitations and approvals`）。

```bash
# 查看当时的前端代码
git show 2d97d85:web/iam-console/package.json

# 恢复整个目录到工作区
git checkout 2d97d85 -- web/iam-console
cd web/iam-console && npm install && npm run dev
```

恢复后需要同步：

1. `Makefile` 的 `web` / `web-build` 目标（已删，可从 `2d97d85` 取回）；
2. `deployment/prod/build-and-stage.sh` 的控制台构建段与 `web` 拷贝；
3. `deployment/prod/deploy-web.sh`（已删，可从同一提交取回）；
4. Docker Compose 的 `web` 服务与 `deployment/docker/web.Dockerfile`。

建议等 `docs/reference/interaction-inventory.md` 里的逻辑缺口补完再恢复界面，避免二次返工。
