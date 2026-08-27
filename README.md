# 组件版本依赖解析服务

面向软件发布工程师的组件版本依赖解析服务：登记组件包与版本、声明带范围约束的依赖，
提交 manifest 后依据严格语义化版本比较与依赖解析，输出满足全部约束且冲突最少的具体版本集合。

## 功能

- 组件包与版本登记（幂等去重）
- 严格的语义化版本（semver）比较与范围约束匹配（`=`、`!=`、`>`、`>=`、`<`、`<=`、`^`、`~`、`~>`、连字符范围、`||`）
- 预发布版本完整比较规则（拒绝前导零的数字标识符）
- 依赖解析：线性、菱形、传递依赖，循环依赖/版本缺失/范围无解/冲突不可解均给出明确错误码
- 冲突解释与修复建议（解析失败时返回结构化 diagnostics 与 suggestions）
- 依赖覆盖/锁定（override）管理：强制某包使用指定版本
- 锁文件生成与导出（`GET /api/v1/resolutions/{id}/lockfile`）
- 包/版本检索分页（`?q=` 子串检索）
- 解析历史与变更留存（change_logs 审计）及审计查询 API
- RESTful API 与可操作前端页面（真实调用 Go API）
- SQLite 持久化（WAL + 外键），Docker 多架构镜像（linux/arm64、linux/amd64），非 root 运行

## 运行

```sh
go build ./...
./server            # 默认监听 :8080，SQLite 写入 ./resolver.db
```

环境变量：`ADDR`（默认 `:8080`）、`DB_PATH`（默认 `resolver.db`）、`STATIC_DIR`（默认 `./web`）。

前端页面：打开 http://localhost:8080/ 即可完成登记、版本登记、manifest 解析与历史查看。

## API

统一前缀 `/api/v1`，错误返回 `{"error":{"code","message","details"}}`。

| 方法 | 路径 | 说明 |
|------|------|------|
| POST | `/packages` | 登记包 `{name}`，201 新建 / 200 已存在 |
| POST | `/packages/{name}/versions` | 登记版本 `{version,dependencies:[{package,constraint}]}` |
| POST | `/resolve` | 解析 `{manifest:{dependencies:[{package,constraint}]}}` |
| GET | `/resolutions?limit=&cursor=` | 解析历史分页 |
| GET | `/resolutions/{id}` | 解析详情 |
| GET | `/packages?limit=&cursor=&q=` | 包列表/检索（`q` 为名称子串） |
| GET | `/packages/{name}/versions?q=` | 版本列表/检索 |
| POST | `/overrides` | 设置依赖覆盖 `{package,version}`，201 新建 / 200 覆盖 |
| GET | `/overrides` | 列出全部覆盖 |
| DELETE | `/overrides/{package}` | 删除覆盖 |
| GET | `/resolutions/{id}/lockfile` | 导出锁文件 |
| GET | `/audit?entity_type=&entity_id=&action=&limit=&cursor=` | 变更留存审计查询 |
| GET | `/healthz` | 健康检查，返回 `ok` |

HTTP 语义：404 资源不存在；422 校验失败；409 业务冲突（循环依赖/范围无解/冲突不可解）；500 内部错误。

## 测试与冒烟

```sh
go test -count=1 ./...
./scripts/smoke_test.sh
```

## Docker

```sh
docker build --platform linux/amd64 -t semver-resolver .
docker build --platform linux/arm64 -t semver-resolver .
docker run -p 8080:8080 semver-resolver
```
