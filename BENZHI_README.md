这是一个基于 Go 编写的组件版本依赖解析后端服务，用于登记组件包与版本、声明带范围约束的依赖，并在提交 manifest 后依据严格的语义化版本比较与依赖解析输出满足全部约束且冲突最少的具体版本集合，同时提供 RESTful API 与可操作的前端页面。

## 构建

```sh
go build ./...
```

## 运行

```sh
go run ./cmd/server
# 或先编译再运行
./server
```

服务默认监听 `:8080`，SQLite 数据写入 `./resolver.db`，前端页面可通过 http://localhost:8080/ 访问。

可用环境变量：`ADDR`（默认 `:8080`）、`DB_PATH`（默认 `resolver.db`）、`STATIC_DIR`（默认 `./web`）。

## 测试

```sh
go test ./...
```

冒烟测试（真实启动服务并执行登记与解析请求）：

```sh
./scripts/smoke_test.sh
```

## Docker 打包

```sh
chmod +x build_benzhi_docker.sh
./build_benzhi_docker.sh semver-resolver            # 默认 linux/amd64
./build_benzhi_docker.sh semver-resolver linux/arm64
docker run -it semver-resolver                       # 进入 shell
```

容器内保留完整 Go 工具链，依赖已在构建阶段预下载完毕，可离线执行 `go build ./...` 与 `go test ./...`。
