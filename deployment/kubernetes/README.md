# Kubernetes Starter

这是 IAM 应用层的 Kubernetes 清单，假设 PostgreSQL 和 Keycloak 已存在（可以是托管服务或其他集群）。

包含：

- IAM API Deployment（2 副本）+ Service + HPA
- Outbox Worker Deployment
- Redis Deployment
- OpenFGA Deployment
- 控制台 Deployment
- Ingress

使用前需要：

1. 构建并推送镜像：
   - `ghcr.io/westlakehive/iam:0.1.0`
   - `ghcr.io/westlakehive/iam-console:0.1.0`
2. 修改 `app.yaml` 中的镜像、域名、Keycloak 地址。
3. 创建真实 Secret（不要提交明文）。
4. 在外部 PostgreSQL 创建 `iam`、`keycloak`、`openfga` 数据库。
5. 部署后创建 OpenFGA store/model，更新 Secret 中的 `OPENFGA_STORE_ID` / `OPENFGA_MODEL_ID`。

```bash
kubectl apply -f namespace.yaml
# 修改 external-services.yaml 的 Keycloak 地址后再 apply
kubectl apply -f external-services.yaml
kubectl apply -f app.yaml
kubectl -n iam get pods,svc,hpa,ingress
```

这不是 生产 当前使用的部署方式（生产 使用 systemd + Nginx）；它是后续迁移 Kubernetes 的起点。
