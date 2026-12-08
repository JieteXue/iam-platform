# Prometheus / Grafana / OpenTelemetry

## Prometheus

`prometheus.yml` 抓取：

- `iam:8080/metrics`
- `openfga:2112/metrics`

IAM 指标包括请求、授权 allow/deny、缓存命中、shadow mismatch、OpenFGA check、Outbox 状态和策略版本。

## Grafana

导入 `grafana-dashboard.json`，数据源 UID 设为 `prometheus`。

面板：

- HTTP 请求速率 / 5xx
- 授权 allow/deny
- 缓存命中率
- shadow mismatch
- OpenFGA check
- Outbox 状态
- 策略版本

## OpenTelemetry

IAM 支持 OTLP HTTP：

```bash
OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:4318
OTEL_SERVICE_NAME=iam-server
```

`otel-collector.yml` 是一个最小 collector，把 trace 输出到日志，便于本地验证。
生产环境应改为导出到 Tempo/Jaeger/受控后端。
