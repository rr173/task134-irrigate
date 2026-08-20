# task134-irrigate 灌区配水调度引擎

本项目实现一个**灌区配水调度引擎**：在单一后端服务里维护水库、渠道网络（DAG）、闸门、取水口、水权、配水请求与闸门调度时刻表，按先占优先权（prior appropriation）在水量短缺时削减下游优先级，按渠道传播延迟提前开启闸门，按输水损失放大上游释放量，并保证进程重启后从权威表重放出一致的在途水量与调度状态。前端为原生 HTML/CSS/JS（`//go:embed` 打进单二进制），覆盖建立水库→渠网→闸门→取水口→水权→提交请求→查看调度时刻表与渠段流量/损失→推进时钟→削减→ReconcileAll 的真实读写流程。

## 标准本地命令

```bash
go build ./...        # 编译
go run . --smoke-test # 自检（不依赖外部服务，执行后自行退出）
go run . -addr :8080  # 启动 HTTP 服务；GET / 返回前端页面
go test ./...         # 全量测试
```

启动后页面：`http://localhost:8080/`；API 前缀为根路径（如 `POST /reservoirs`、`GET /reports/reach-flows`）。

## benzhi Docker 构建脚本

`build_benzhi_docker.sh <镜像名> <平台>` 通过根目录 `benzhi.Dockerfile` 构建；两参数分别是镜像名与平台。

```bash
# amd64
bash ./build_benzhi_docker.sh go-task-benzhi:amd64 linux/amd64
docker run --rm go-task-benzhi:amd64 go version
docker run --rm go-task-benzhi:amd64 bash -lc 'cd /app && ./irrigate --smoke-test 2>/dev/null || go run . --smoke-test'

# arm64
bash ./build_benzhi_docker.sh go-task-benzhi:arm64 linux/arm64
docker run --rm go-task-benzhi:arm64 go version
```

构建后在镜像内验证前端产物存在且非空：

```bash
docker run --rm go-task-benzhi:amd64 bash -lc 'ls -la /app/internal/webfs/web && test -s /app/internal/webfs/web/index.html && echo frontend-ok'
```

同时验证页面与业务 API 的 smoke-test（镜像内 `go run . --smoke-test` 实际请求嵌入前端并覆盖业务闭环）。

## 工具链

- Go 1.26.3（`/opt/homebrew/bin/go`），`go.mod` 写 `go 1.26.3`，`GOTOOLCHAIN=local`，`CGO_ENABLED=0`
- 持久化：`modernc.org/sqlite v1.52.0`（纯 Go，SQLite 3.46.1）
- 依赖下载：`GOPROXY=https://goproxy.cn,direct`、`GOSUMDB=sum.golang.google.cn`
- Docker builder：`docker.m.daocloud.io/library/golang:1.26.3-bookworm`；运行时：`docker.m.daocloud.io/library/alpine:3.20`
- 前端：原生 HTML/CSS/JS，无构建步骤；源码在 `internal/webfs/web/`，`//go:embed` 打进二进制
