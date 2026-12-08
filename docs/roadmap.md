# 开发路线图

按小型跨职能团队估算，完整第一版约 10–16 周。当前仓库是 v0 启动项目：阶段一、二、三的核心能力已经落地，阶段四的全量投影已具备；管理控制台（`web/auth-portal/src/admin`）已上线。

## 阶段一：基础设施与身份认证

- [x] PostgreSQL Schema 与迁移
- [x] Keycloak 本地 Realm 与客户端配置
- [x] `issuer + subject` 身份映射
- [x] JWT / JWKS 验证中间件（OIDC 模式）
- [x] dev 模式（本地免登录）
- [x] 管理门户 OIDC 登录（PKCE）
- [ ] 平台登录回调示例

验收：一个用户使用同一身份登录三个业务平台。

## 阶段二：核心业务模型

- [x] 用户、平台管理
- [x] 全局 / 平台群组
- [x] 群组成员关系与有效期
- [x] 平台独立角色
- [x] 角色与权限映射
- [x] 资源目录与父子关系
- [x] 多层级群组树（`parent_group_id`，按层分页）
- [x] 子群组继承祖先角色绑定
- [x] 群组成员来源：直接成员 / inclusion / 动态 `member_filter`
- [x] 批量导入 / SCIM 接口
- [x] 组织模型移除（迁移 `0024_remove_organizations.sql`）

验收：两类群组（`GLOBAL` / `PLATFORM`）可独立创建、维护和查询。

## 阶段三：授权管理

- [x] `iam_group_role_binding`
- [x] `iam_user_role_binding`
- [x] 范围：GLOBAL / PROJECT / RESOURCE
- [x] 有效期与软撤销
- [x] 用户最终角色查询
- [x] 最终权限查询
- [x] 权限来源解释
- [x] 策略版本递增
- [ ] 高风险授权审批流

验收：同一群组在不同平台拥有不同角色；支持用户直接授权。

## 阶段四：OpenFGA 集成

- [x] 通用 OpenFGA 模型
- [x] IAM → OpenFGA 全量 tuple 导出
- [x] `iam-sync -write` 写入
- [x] Outbox 事件落库
- [x] Outbox Worker 增量同步（幂等、重试）
- [x] Outbox 死信与人工重放 UI
- [x] 影子判定与 openfga 判定开关
- [x] 生产上启用 shadow 模式
- [ ] 生产上切换 openfga 权威模式（finalize.sh 待执行）
- [x] 群组成员/父子关系投影
- [x] `iam-reconcile` 缺失关系检查与修复
- [ ] 撤销操作的保守拒绝策略

验收：移除群组成员后，该群组贡献的权限被撤销，其他授权来源不受影响。

## 阶段五：业务接入

- [x] React 管理控制台（`web/auth-portal/src/admin`，见 `guides/admin-console.md`）
- [x] 管理界面按 `interaction-inventory.md` 重做（Finder 式群组、平台详情、请求审批）
- [x] 用户、群组、平台、角色、绑定管理 API
- [x] 权限检查 API 与来源解释
- [x] 群组树、成员、关系 API（组织模型已在 0024 移除）
- [x] 审计与 Outbox API
- [x] OIDC 登录与 iam-admin 角色校验
- [x] 平台 SDK（Go / TypeScript / Java）
- [ ] 至少接入两个真实业务平台
- [x] OpenAPI 规范
- [ ] SDK 自动生成

验收：管理员无需直接操作数据库即可完成授权管理。

## 阶段六：安全与生产验收

- [x] 部署到生产：https://iam.example.com
- [x] Nginx TLS 反向代理 + Keycloak `/auth` 路径
- [x] IAM / Keycloak 独立 PostgreSQL 数据库与随机密钥
- [x] 默认拒绝
- [x] 平台 / 群组 / 范围隔离测试
- [x] 禁用用户立即拒绝
- [x] 并发与压力测试脚本（`scripts/test/loadtest.py`，本地基线 ~2100–3100 rps；生产 待跑）
- [x] 权限撤销延迟脚本（`scripts/test/revocation_latency.py`，本地 ~2ms）
- [x] 批量检查并发 8 路（顺序保持、超限 422）
- [x] Redis 授权缓存与授权版本失效（生产 已启用）
- [x] 部署密钥 root-only（测试阶段）
- [ ] systemd-creds 加密切换（生产前）
- [x] 审计导出与保留策略（`/audit-logs/export` + 月度 `iam-maintenance`）
- [x] 平台超级管理员（owner）与平台管理 API：角色/权限/资源/组/名单/授权/所有者
- [x] 用户自助视图（`/me/memberships|groups|roles|permissions|authorization-sources`）
- [x] 组 / 角色 / 平台停用与恢复（授权立即失效）
- [x] 存量用户导入（issuer/subject 预绑定 + Keycloak 导出脚本）
- [ ] Token / 密钥轮换
- [x] 数据库每日备份（`iam-backup.timer`，保留 14 天）
- [x] 恢复演练脚本与周定时器（生产 已验证通过）
- [x] Prometheus `/metrics`（生产 已启用）
- [x] 可选 OpenTelemetry OTLP 追踪（collector 未部署）

- [ ] Kubernetes 清单与 HPA
- [x] 邀请邮件（SMTP，`internal/notify`，未配置时 no-op）+ 重发（轮换 token）
- [x] 审批通过通知（邮件）
- [x] 权限 / 资源停用（判定立即忽略）
- [x] 群组树按层分页（`parent_id`）
- [x] Webhook 订阅与签名投递（`iam-webhook`，重试 + 死信重放）
- [x] 会话可见与强制下线（Keycloak Admin API，`/users/{id}/sessions`、`/me/sessions`）
- [x] 声明式平台基线（`iamctl plan/apply`，对标 Casdoor initData）
- [x] 加入码 / 自助激活通道（默认角色、次数、有效期、审批）
- [ ] 平台级注册策略（邮箱域名白名单、默认角色）
- [x] 通知渠道 Provider（数据库化 SMTP，测试发送；邀请/审批已接入）
- [x] SCIM 2.0 最小实现（Users/Groups，供 HR/IdP 推送）
- [x] 季度权限复核报告（`/reports/access-review`，JSON + CSV）
- [ ] 绑定审批态（`pending → active`，与权限申请流程对齐）

验收：核心组件故障时不出现未授权放行；恢复后关系可重新同步。

## 非功能测试清单

- [x] OpenFGA 不可用时授权接口安全失败（openfga 模式返回 503）
- [x] Outbox 事件重复消费幂等
- [x] 群组成员撤销后缓存及时失效（授权版本递增）
- [x] OpenFGA 关系清空后可从 IAM 完整重建（iam-sync 本地验证）
- [ ] 10 万用户 / 千级并发的检查延迟
- [ ] 授权变更到生效的端到端延迟

## 已知技术债

1. 授权判定当前由 SQL 实现，OpenFGA 尚未进入在线请求路径。
2. dev 认证模式不适合生产。
3. 批量检查是串行执行，后续应使用单查询或 OpenFGA Batch Check。
4. OpenAPI 覆盖主路径，平台管理接口以 `api/openapi.yaml` 为准。
5. 审计日志未分区，数据量大后需要归档策略。
