# 文档索引

> 唯一的文档入口：每个文件只在这里出现一次，正文之间用链接互相引用，不复制内容。
> 常用路径：**新人** → `overview/system-overview.md` → `architecture/modules.md`；
> **接入平台** → `guides/platform-onboarding.md`；**运维** → 私有仓的 runbook。

## 0. 项目级（仓库根目录）

| 文档 | 内容 |
|---|---|
| [README](../README.md) | 项目定位、架构图、`docker compose` quickstart、配置表 |
| [CONTRIBUTING](../CONTRIBUTING.md) | 提交流程、DCO、测试门禁 |
| [SECURITY](../SECURITY.md) | 漏洞报告流程与处理时限 |
| [THIRD_PARTY_NOTICES](../THIRD_PARTY_NOTICES.md) | 依赖清单与许可证 |

## 1. 产品与设计

| 文档 | 内容 |
|---|---|
| [overview/system-overview.md](overview/system-overview.md) | 定位、边界、功能地图、权限模型、限制 —— **先读这篇** |
| [overview/architecture.md](overview/architecture.md) | 组件职责、身份模型、授权模型与判定算法 |
| [overview/data-model.md](overview/data-model.md) | 表结构与约束、作用域唯一性 |
| [overview/benchmark-casdoor.md](overview/benchmark-casdoor.md) | 与 Casdoor 的取舍对照 |
| [architecture/README.md](architecture/README.md) | 架构文档目录 |
| [architecture/modules.md](architecture/modules.md) | **代码地图**：分层、请求生命周期、扩展点、前端结构、测试约定 |
| [architecture/modules.en.md](architecture/modules.en.md) | 上一份的英文版（公开仓使用） |
| [decisions/0001-iam-is-the-identity-provider.md](decisions/0001-iam-is-the-identity-provider.md) | ADR 0001：IAM 作为身份提供方的边界 |
| [decisions/0002-layering.md](decisions/0002-layering.md) | ADR 0002：分层与依赖方向 |
| [decisions/0003-expand-contract-migrations.md](decisions/0003-expand-contract-migrations.md) | ADR 0003：expand–contract 迁移规则 |
| [decisions/0004-profile-ownership.md](decisions/0004-profile-ownership.md) | ADR 0004：资料所有权（IAM 事实源 / Keycloak 投影） |

## 2. 指南（按能力）

| 文档 | 内容 |
|---|---|
| [guides/integration-guide.md](guides/integration-guide.md) | 业务平台接入：token、`sub→user_id`、判定、失败处理、验收 |
| [guides/platform-onboarding.md](guides/platform-onboarding.md) | 新平台从申请到上线的完整流程 |
| [guides/auth-portal.md](guides/auth-portal.md) | 登录门户：登录 / 加入码 / 注册 / 账号页 |
| [guides/admin-console.md](guides/admin-console.md) | 管理控制台的信息架构与接口映射 |
| [guides/user-provisioning.md](guides/user-provisioning.md) | 注册 / 邀请 / 审批 / 禁用 / 存量导入 |
| [guides/join-codes.md](guides/join-codes.md) | 加入码与自助激活 |
| [guides/platform-admin.md](guides/platform-admin.md) | 平台超管与平台管理面 |
| [guides/platform-integrations.md](guides/platform-integrations.md) | 平台 API 集成：标准动作、令牌按平台勾选、PAT 代理 |
| [guides/bulk-import.md](guides/bulk-import.md) | CSV 导入导出 |
| [guides/sessions.md](guides/sessions.md) | 会话可见与强制下线 |
| [guides/webhooks.md](guides/webhooks.md) | Webhook 订阅、签名、重试与死信 |
| [guides/scim.md](guides/scim.md) | SCIM 2.0 |
| [guides/notify-providers.md](guides/notify-providers.md) | SMTP Provider、优先级、测试发送 |
| [guides/iamctl.md](guides/iamctl.md) | 命令执行器：目录驱动、dry-run、回读 |
| [guides/admin-commands.md](guides/admin-commands.md) | 管理员命令手册 |
| [guides/admin-commands.json](guides/admin-commands.json) | 机器可读命令目录（生成物） |
| [guides/platform-cli.md](guides/platform-cli.md) | 平台 CLI token 与 `<code>-api` 客户端 |
| [guides/console-archive.md](guides/console-archive.md) | 管理界面历史与现状 |

## 3. 参考

| 文档 | 内容 |
|---|---|
| [reference/configuration.md](reference/configuration.md) | **全部环境变量**：默认值、用途、生产建议 |
| [reference/api-conventions.md](reference/api-conventions.md) | 分页、错误码、版本与幂等约定 |
| [reference/api-surface.md](reference/api-surface.md) | 全部接口一览（由 OpenAPI 生成） |
| [reference/api.md](reference/api.md) | 接口示例 |
| [reference/interaction-inventory.md](reference/interaction-inventory.md) | 界面全量交互清单 |
| [reference/apple-ui-kits.md](reference/apple-ui-kits.md) | Apple 风格组件/玻璃材质的开源方案 |
| [reference/ui-tokens.md](reference/ui-tokens.md) | UI 规范：尺寸/间距/颜色/内边距 |
| [guides/console-motion.md](guides/console-motion.md) | 动效规范：分段控件、Finder、过渡曲线 |
| [examples/platform-teaching.yaml](examples/platform-teaching.yaml) | `iamctl apply` 示例清单 |

## 4. 运维

运维手册只随私有仓发布（部署、证书、密钥位置）。


## 5. 测试与质量

| 文档 | 内容 |
|---|---|
| [testing.md](testing.md) | 贡献者测试指南：`make check` / `make audit` / `make e2e` / 部署后验证 |

## 6. 管理（负责人 / 主管 / 安全）

| 文档 | 内容 |
|---|---|
| [management/onepager.md](management/onepager.md) | 一页纸：现状、治理模型、待拍板事项 |
| [management/handbook.md](management/handbook.md) | 角色与决策权、入驻/入职/离职/复核流程 |
| [management/access-review-report.md](management/access-review-report.md) | 季度权限复核报告与模板映射 |
| [management/templates/platform-onboarding.md](management/templates/platform-onboarding.md) | 平台入驻表 |
| [management/templates/access-request.md](management/templates/access-request.md) | 权限申请表 |
| [management/templates/offboarding-checklist.md](management/templates/offboarding-checklist.md) | 离职清单 |

## 7. 代码与子项目文档

| 文档 | 内容 |
|---|---|
| [internal/api/README.md](../internal/api/README.md) | HTTP 层约定：路由前缀、handler 组织、错误映射 |
| [internal/store/README.md](../internal/store/README.md) | 持久层约定：事务、审计、迁移 |
| [scripts/README.md](../scripts/README.md) | 脚本清单（check / layout / audit / export / e2e） |
| [authorization/README.md](../authorization/README.md) | OpenFGA 模型与投影 |
| [integrations/README.md](../integrations/README.md) | SDK 总览 |
| [integrations/platform-sdk-go/README.md](../integrations/platform-sdk-go/README.md) | Go SDK |
| [integrations/platform-sdk-typescript/README.md](../integrations/platform-sdk-typescript/README.md) | TypeScript SDK |
| [integrations/platform-sdk-java/README.md](../integrations/platform-sdk-java/README.md) | Java SDK |
| [web/auth-portal/README.md](../web/auth-portal/README.md) | 门户开发与构建 |
| [web/auth-portal/src/admin/README.md](../web/auth-portal/src/admin/README.md) | 控制台共享层（api/ui/finder） |
| [web/auth-portal/src/features/README.md](../web/auth-portal/src/features/README.md) | feature 模块约定 |
| [deployment/README.md](../deployment/README.md) | 部署资产索引（quickstart / dev stack / k8s / monitoring） |
| [deployment/docker/README.md](../deployment/docker/README.md) | 开发栈（Redis + OpenFGA + 监控 profile） |
| [deployment/kubernetes/README.md](../deployment/kubernetes/README.md) | Kubernetes 清单 |
| [deployment/monitoring/README.md](../deployment/monitoring/README.md) | Prometheus / Grafana 配置 |
| [deployment/keycloak/patches/README.md](../deployment/keycloak/patches/README.md) | Keycloak 补丁说明 |

## 8. 其它

| 文档 | 内容 |
|---|---|
| [roadmap.md](roadmap.md) | 路线图与技术债 |

## 9. 法律与合规

| 文档 | 内容 |
|---|---|
| [legal/privacy-notice.md](legal/privacy-notice.md) | **个人信息处理告知**（内网）：收集范围、用途、共享、保留期、权利与联系方式 |
| [legal/acceptable-use.md](legal/acceptable-use.md) | **使用规范**（内网）：账号安全、禁止行为与处理 |
