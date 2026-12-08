# Deployment assets

| Directory | What it is | Use it when |
| --- | --- | --- |
| `example/` | Verified single-origin quickstart: Postgres + Keycloak + IAM API + portal on `:8080`, realm imported from `realm.json` | You want to try IAM in one command (`docker compose up --build`) |
| `docker/` | Development stack with Redis, OpenFGA, optional Prometheus/Grafana/OTel/RabbitMQ profiles; API runs in `AUTH_MODE=dev` | You are developing the API/authorization features and want the full dependency set |
| `kubernetes/` | Manifests for a cluster deployment (image references are placeholders) | You deploy into Kubernetes and adapt the manifest |
| `monitoring/` | Prometheus scrape config, alert rules, Grafana dashboard and provisioning | You run `docker/` with the `observability` profile or wire your own monitoring |
| `keycloak/` | Realm exports (`realm-export.json` for dev, `realm-export.prod.json` template with `__PLACEHOLDER__` secrets) and the `iam` login/email theme | You bootstrap or re-theme the IdP |
| `prod/` | **Private**: the production host's scripts (systemd units, nginx, certificates, backups). Excluded from the public export | You operate the real server |

Both compose files validate against the Compose Specification; only
`example/` is verified end to end (login with `admin/admin`). The Makefile
targets `make compose-up` / `make compose-down` use `docker/`, because that is
the stack with hot reload-friendly dependencies.
