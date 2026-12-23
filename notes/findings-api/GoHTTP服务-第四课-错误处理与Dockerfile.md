# Go HTTP 服务第四课:统一错误处理 + README + Dockerfile 初版(W3 Day4)

> 前置:Day3 的 `POST /findings` + `sync.Mutex` 已完成并提交(`fa428e4`)。今天**不加新业务功能**,做三件把服务"变成作品"的事:
> 1. **错误处理统一成 JSON**(400/404/405/413),请求体限 1 MiB;
> 2. 写一份陌生人照着能跑起来的 **README**;
> 3. 写 **Dockerfile 初稿 + `.dockerignore`**——只写,不 build,`docker build/run` 是明天(Day5)的事。
>
> 仍然只用标准库;`go test` 还是寒 W1 的事,今天不写单测。配套任务表在 `plan/今日.md`。

---

## 0. 今天结束后的契约

### 错误响应统一长这样

```http
HTTP/1.1 400 Bad Request
Content-Type: application/json

{"error":"invalid port"}
```

| 场景 | 状态码 | 额外要求 |
|---|---|---|
| 查询参数非法(`min=urgent`、`port=abc`、`port=0` …) | **400** | JSON `{"error":"..."}` |
| POST 请求体不是合法 JSON / 字段类型不对 / 空 body | **400** | JSON `{"error":"..."}` |
| POST 校验失败(缺 host、port 越界、severity 非法) | **400** | JSON `{"error":"..."}` |
| 路径不存在(如 `/nope`、`/findings/`) | **404** | JSON `{"error":"..."}`(Go 默认 404 是纯文本,要自己接管) |
| 方法不对(`PUT /findings`、`POST /stats`、`POST /health`) | **405** | JSON `{"error":"..."}` **+ `Allow` 响应头**列出允许的方法 |
| POST 的 body 超过 **1 MiB**(`1<<20` = 1,048,576 字节) | **413** | JSON `{"error":"..."}` |
| 服务端内部错误(将来有的话) | 500 | JSON `{"error":"internal server error"}`,**真实错误只写日志,不给客户端** |

成功响应的格式/状态码**完全不变**:`GET` 类 200 JSON;`POST /findings` 201 JSON 回显;`GET /health` 200 `{"status":"ok"}`。

---

## 1. 先写两个小工具:`writeJSON` / `writeError`

现在每个 handler 都要重复三行:

```go
w.Header().Set("Content-Type", "application/json")
w.WriteHeader(status)
json.NewEncoder(w).Encode(v)
```

错误又是 `http.Error`(返回 `text/plain`),前端/调用方没法统一解析。新建 `response.go`(和 handler.go 同 `package main`):

```go
package main

import (
	"encoding/json"
	"log"
	"net/http"
)

type errorResponse struct {
	Error string `json:"error"`
}

// writeJSON 是成功和失败都用的统一出口:先头 -> 再状态码 -> 最后 body
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("write JSON response: %v", err)
	}
}

// writeError 返回统一的 JSON 错误:{"error":"..."}
func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, errorResponse{Error: msg})
}
```

要点:

- `any` 是 `interface{}` 的别名(Go 1.18+),什么类型都能传;`writeError` 传的是 `errorResponse`。
- **顺序永远是:设置 Header → `WriteHeader(status)` → `Encode`**;`writeJSON` 把这个顺序封死,不会再忘记。
- `Encode` 出错时状态码已经发出去了,改不了——只能 `log.Printf`,不要再 `http.Error`。
- 之后把 handler 里的成功响应都换成 `writeJSON(w, http.StatusOK, list)`、`writeJSON(w, http.StatusCreated, finding)`、`writeJSON(w, http.StatusOK, out)`、`writeJSON(w, http.StatusOK, map[string]string{"status":"ok"})`。
- 把原来每个 `http.Error(w, "xxx", 状态码)` 换成 `writeError(w, 状态码, "xxx")`。**改完搜一下:整个项目里不应该再有 `http.Error`。**

### 错误信息给谁看

- **4xx 是客户端的问题**:可以给具体、可操作的信息(比如 `"invalid severity (low/medium/high)"`)——你 `validateFinding` 里 `errors.New(...)` 的文本就可以直接当 `msg`。
- **500 是服务端的问题**:客户端只该看到 `"internal server error"`,真实错误 `log.Printf` 留在服务端日志里。不要把 `err.Error()`、堆栈、文件路径吐给客户端。
- POST 解码失败:原始 `err` 只 `log.Printf("decode body: %v", err)`;给客户端统一 `"invalid JSON body"` 就够了。

---

## 2. 404:给未知路径也返回 JSON

`http.NewServeMux()` 默认对没匹配的路径返回纯文本 `404 page not found`。加一个兜底路由 `/`:

```go
// main.go 注册
mux.HandleFunc("/", notFound)
```

```go
// handler.go 或 response.go
func notFound(w http.ResponseWriter, r *http.Request) {
	writeError(w, http.StatusNotFound, "not found")
}
```

- Go 的 ServeMux 匹配"最具体"的 pattern:`/health`、`/findings`、`/stats` 比 `/` 优先;都没中的(包括 `/nope`、`/findings/`)才落到 `/`。
- 兜底里的 `r.Method` 不管是什么都回 404 JSON——因为路径本身不存在,不需要 405。
- **不要用 `http.NotFound`**,它是纯文本,又不统一了。

---

## 3. 405:加 `Allow` 响应头

HTTP 规范:405 Method Not Allowed 的响应**应当**带 `Allow` 头,告诉客户端这个资源支持什么方法。写个小 helper:

```go
func methodNotAllowed(w http.ResponseWriter, allow string) {
	w.Header().Set("Allow", allow) // 必须在 WriteHeader 之前
	writeError(w, http.StatusMethodNotAllowed, "method not allowed")
}
```

调用处:

- `/findings` 的 `switch` 的 `default`: `methodNotAllowed(w, "GET, POST")`
- `/health` 原来 `if r.Method != http.MethodGet` 里:`methodNotAllowed(w, "GET")`
- `/stats` 同理:`methodNotAllowed(w, "GET")`

验收时 `curl.exe -i -X POST http://localhost:8080/stats` 应看到:

```http
HTTP/1.1 405 Method Not Allowed
Allow: GET
Content-Type: application/json

{"error":"method not allowed"}
```

`curl.exe -i -X PUT http://localhost:8080/findings` → `Allow: GET, POST`。**`Allow` 是一个 `Header().Set` 调用,同样必须在 `WriteHeader` 之前。** `methodNotAllowed` 里先设 Allow 再 `writeError`,顺序已经对。

---

## 4. 413:限制请求体大小

现在 `json.NewDecoder(r.Body)` 对 body 大小没有上限——有人 POST 1GB 垃圾,服务会一直读、吃内存。用 `http.MaxBytesReader` 给 body 套上限:

```go
// postFindings 里,Decode 之前
const maxBodyBytes = 1 << 20 // 1 MiB
r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)

var finding Finding
if err := json.NewDecoder(r.Body).Decode(&finding); err != nil {
	var maxErr *http.MaxBytesError
	if errors.As(err, &maxErr) {
		writeError(w, http.StatusRequestEntityTooLarge, "request body too large")
		return
	}
	log.Printf("decode POST /findings body: %v", err)
	writeError(w, http.StatusBadRequest, "invalid JSON body")
	return
}
```

要点:

- `http.MaxBytesReader(w, r.Body, n)` 返回一个新的 `ReadCloser`:读超过 `n` 字节时,Read 会返回 **`*http.MaxBytesError`** 类型的错误(Go 1.19+)。
- 用 **`errors.As(err, &maxErr)`** 判断这个具体类型(先 `var maxErr *http.MaxBytesError`);`errors.Is` 是比值的,这里不合适。`errors` 包你 handler.go 里已经 import 了。
- 超限 → **413 Request Entity Too Large**;而不是笼统 400。普通坏 JSON/类型不符仍走 400。
- `1 << 20` = 1,048,576 字节(1 MiB);写常量,别在代码里裸写魔法数字。
- 1 MiB 是够用的上限:一条 finding 只有几十字节;以后要收更大 body 再说。
- 413 之后服务要继续正常:下一条 `GET /findings` 还应该 200,数据没变。

验收(生成 > 1 MiB 的 body):

```powershell
$big = '{"host":"' + ('a' * 1100000) + '","port":8080,"severity":"low"}'
[IO.File]::WriteAllText("$env:TEMP\body-big.json", $big, [Text.Encoding]::ASCII)
curl.exe -i -X POST http://localhost:8080/findings -H "Content-Type: application/json" --data-binary "@$env:TEMP\body-big.json"
```

应看到 `HTTP/1.1 413 Request Entity Too Large` + JSON `{"error":"request body too large"}`;随后 `GET /findings` 仍正常、条数没变。

---

## 5. 错误处理验收矩阵(先 `go run .`,终端 2 跑)

| 请求 | 期望 |
|---|---|
| `curl.exe -i "http://localhost:8080/findings?min=urgent"` | 400 + `application/json` + body 有 `error` 字段 |
| `curl.exe -i "http://localhost:8080/findings?port=abc"` / `?port=0` | 400 JSON |
| POST 坏 JSON / 空 body / `[]` / `null` | 400 JSON(**不再**是 text/plain) |
| POST 缺 host、`port=0`、`port=65536`、`port:"abc"`、`severity=critical` | 400 JSON;数据不变 |
| `POST /stats`、`POST /health` | 405 JSON + `Allow: GET` |
| `PUT /findings`、`DELETE /findings`、`PATCH /findings` | 405 JSON + `Allow: GET, POST` |
| `GET /nope`、`GET /findings/` | 404 JSON `{"error":"not found"}` |
| 上面的 1.1MB body | 413 JSON;之后 `/findings` 仍正常、条数不变 |
| **回归**:`GET /findings` 5 条;`?min=high` 2 条;`/stats` 5/3/2/2/1;合法 POST →201 回显、之后 6 条;`POST /stats` 不被 404 兜底吃掉 | 全部和 Day3 验收一致 |

验证 JSON 小技巧:`$r = curl.exe -s -i ...` 肉眼看头+body;或 `curl.exe -s URL | ConvertFrom-Json` 检查 `.error` 字段值。

---

## 6. README:写给"第一次看你仓库的陌生人"

文件:`code/findings-api/README.md`。目标:别人不用问你,照着 README 就能从零跑起来、会调接口、知道边界。**写真实可复现的命令,别写没验证过的东西**(Docker 运行命令等 Day5 跑通后再加)。

建议结构(README 里用 Markdown 标题 + 表格 + 代码块):

1. **一句话简介 + 功能清单**:标准库写的 findings HTTP 服务;支持健康检查、过滤查询、统计、状态码校验后新建(内存)。
2. **快速开始**:要求 Go(go.mod 里的版本,如 1.27+);`cd code/findings-api` → `go run .` → 看到 `listening on :8080`;必须在这个目录运行(它要读当前目录的 `findings.json`)。
3. **接口**:每个接口一小节——方法+路径、参数表、成功状态码、示例请求/响应(可用目前数据的真实输出)。
   - `GET /health`
   - `GET /findings`:三个可选 query `min`(默认 low,阈值 low<medium<high)、`host`、`port`(1–65535),AND 组合
   - `POST /findings`:合法 body 示例;校验规则(host 非空、port 1–65535、severity 三档、cve 可选);201 回显
   - `GET /stats`:`total`、`unique_cve`、`by_severity`、`by_host`(count 降序、同数量 host 升序)真实响应
4. **错误响应**:统一 `{"error":"..."}`;400/404/405(+`Allow`)/413 各一行说明。可以列一张状态码表。
5. **数据与限制**:`findings.json` 是样例数据(5 条);启动时读一次进内存;POST 只写内存,**重启回到 5 条,不持久化**;无认证/无 TLS/单进程;仅学习/演示用途。**(诚实写限制,不是丢人;以后面试官会问)**
6. **项目结构**:`main.go` / `handler.go` / `finding.go` / `response.go`(如果新建了)/ `findings.json` / `loadcheck/` / `Dockerfile` / `.dockerignore`。
7. **Docker(次日补)**:今天先留一节或一句"见下",**Day5 `docker build/run` 真跑通后再补命令、镜像名、端口映射**。

写完用 `Ctrl+Shift+V` 预览,检查命令块有没有写错路径;README 里的响应 JSON 要从你实际跑出来的结果抄。

---

## 7. Dockerfile 初稿 + `.dockerignore`(今天只写,不 build)

### 7.1 为什么用多阶段(multi-stage)

- 编译 Go 需要 Go 工具链(几百 MB),**运行时不需要**。多阶段:`golang:1.27-alpine` 做 builder 编译出二进制,再把**一个二进制**拷进很小的 `alpine` 运行时镜像(几十 MB 内)。
- 最终镜像没有源码、没有 Go 编译器 → 更小、攻击面更少。**这是面向"云原生安全产品研发"该有的习惯。**

`code/findings-api/Dockerfile`(初稿参考形状,按此写):

```dockerfile
# ---------- 构建阶段 ----------
FROM golang:1.27-alpine AS builder

WORKDIR /src
COPY go.mod ./
COPY *.go ./

# CGO_ENABLED=0 → 静态二进制,不依赖 C 库;Go 纯标准库程序可关 cgo
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/findings-api .

# ---------- 运行阶段 ----------
FROM alpine:3.22

WORKDIR /app
# 不用 root 跑:创建 uid=10001 的非特权用户
RUN adduser -D -H -u 10001 appuser

COPY --from=builder /out/findings-api /app/findings-api
COPY findings.json /app/findings.json

USER appuser
EXPOSE 8080
ENTRYPOINT ["/app/findings-api"]
```

各指令一句话:

| 指令 | 作用 |
|---|---|
| `FROM ... AS builder` | 第一阶段起名 builder,后面用它产出的文件 |
| `WORKDIR /src` | 之后 `COPY`/`RUN`/`ENTRYPOINT` 的相对基准目录(不存在会创建) |
| `COPY go.mod ./`、`COPY *.go ./` | 只拷编译需要的;不要 `COPY . .`,免得把 exe、loadcheck 等也带上 |
| `RUN CGO_ENABLED=0 GOOS=linux go build ... -o /out/findings-api .` | 在 Linux 上产出静态二进制;build 上下文是 Linux 容器,Windows 宿主机也编出 linux 二进制 |
| `FROM alpine:3.22` | 最终运行镜像;小,有 shell 便于调试(以后可换 `scratch`/distroless) |
| `RUN adduser -D -H -u 10001 appuser` | 创建无家目录、无密码的非 root 用户 |
| `COPY --from=builder /out/findings-api /app/findings-api` | 只从 builder 阶段拷二进制 |
| `COPY findings.json /app/findings.json` | 服务启动时要在工作目录读到它——**不拷就 `log.Fatal` 退出** |
| `USER appuser` | 之后进程以非 root 运行 |
| `EXPOSE 8080` | 文档作用:声明容器监听 8080(`-p` 是运行时的事,明天做) |
| `ENTRYPOINT ["/app/findings-api"]` | exec 形式启动主进程;不是 `CMD` 默认参数,也不是 shell 形式(信号能直达) |

**`code/findings-api/.dockerignore`**:

```gitignore
*.exe
*.test
loadcheck/
README.md
```

- Docker 的 build context 是"你把哪个目录交给 Docker daemon";明天是在 `code/findings-api` 目录下 `docker build ... .`。
- **`.gitignore` 对 Docker 无效**:10MB 的 `findings-api.exe` 虽然 git 不提交,不加 `.dockerignore` 还是会被发给 daemon;`loadcheck/` 也跟服务无关。
- **今天只把这俩文件写出来,不执行 docker build。** 明天 Day5 再验证整条链;如果镜像名等细节明后天改,以 Day5 为准。

---

## 8. 常见错误对照

| 现象 | 原因 / 修法 |
|---|---|
| 某个 400 还是 text/plain | 有 `http.Error` 没换干净;`Select-String -Path *.go -Pattern 'http\.Error'` 查漏 |
| `writeHeader`/`superfluous` 报错 | 在 `writeJSON` 之前又 `WriteHeader` 了;统一走 `writeJSON` 就行 |
| 404 还是 `404 page not found` | 没注册 `mux.HandleFunc("/", notFound)`;或 `notFound` 里用了 `http.NotFound` |
| 405 没看到 Allow 头 | 没调用 helper,或 helper 里 Set 在 WriteHeader 之后 |
| 1.1MB body 返回 400 而不是 413 | 代码里没先把 `*http.MaxBytesError` 用 `errors.As` 分出来;或没包 `MaxBytesReader` |
| 大 body 后服务卡住/挂掉 | 正常应回 413;检查是否同时写了两次响应;再 `GET /findings` 确认还活着 |
| README 说 `docker run` 能跑,但没验证过 | Day4 别写死;Day5 真跑通再补 |
| Dockerfile `COPY *.go ./` 报错或漏文件 | 确认 Dockerfile 里 WORKDIR 是 `/src` 且 COPY 源是相对 build context;新增的 `response.go` 也要被 `*.go` 覆盖(本来就覆盖) |
| 记得把 `response.go` 提交 | 新文件,`git add` 时别漏 |

---

## 9. 自测

1. 为什么错误响应也要 `Content-Type: application/json`?`writeJSON` 里三行顺序能不能换?
2. `writeJSON` 里 `Encode` 失败时为什么只能 log,不能 `http.Error(500)`?
3. `/` 兜底路由为什么不会抢走 `/findings` 的请求?
4. 405 的 `Allow` 头写在什么位置?它该是 `GET, POST` 还是随便写?
5. `http.MaxBytesReader` 超限返回的错误是什么类型?为什么用 `errors.As` 不用 `errors.Is`?
6. 超过 1MiB 的 body 为什么该是 413 而不是 400?超限后还要保证什么?
7. 多阶段 Dockerfile 为什么最终镜像不包含 Go 编译器?`COPY --from=builder` 起什么作用?
8. 为什么运行阶段必须把 `findings.json` 也拷进去?`EXPOSE 8080` 和 `-p 8080:8080` 分别干什么?
9. 为什么 `.gitignore` 已经忽略 exe 了,还要 `.dockerignore`?

<details>
<summary>参考答案</summary>

1. 统一机器可解析;`Content-Type` 和状态码必须在发送 body 前设置(`WriteHeader` 后改无效)。顺序:Set header → WriteHeader → Encode。
2. `WriteHeader`/第一次写 body 后状态码已发给客户端,无法改;硬调 `http.Error` 会出 superfluous WriteHeader;只能记录日志。
3. ServeMux 选最具体匹配,`/findings` 比 `/` 更具体(优先级更高);`/` 只接漏网的。
4. 在 `writeError`/`WriteHeader` 之前设 `w.Header().Set("Allow", ...)`;`/findings` 是 `GET, POST`, `/health`、`/stats` 是 `GET`。
5. `*http.MaxBytesError`;它是具体类型,`errors.As` 才能从错误链里取出来;`errors.Is` 适用于 sentinel/可比较的错误值。
6. 413 表示请求体太大(客户端问题),能帮调用方定位;400 会误报为格式错。超限后服务要继续正常,数据不变(没有写进去)。
7. 编译只需要在 builder 阶段;最终只拷贝产物。`COPY --from=builder` 把前一个阶段的文件复制过来(指定阶段名 + 路径)。
8. 服务启动时在工作目录 `/app` 读 `findings.json`,没有会 `log.Fatal`。`EXPOSE` 只是声明文档,`-p` 才真正把容器端口映射到宿主机。
9. `.gitignore` 只影响 git;Docker build context 由 `.dockerignore` 过滤;不写会连 10MB exe、loadcheck 一起发给 daemon/带入构建上下文。

</details>

---

## 10. 做到什么算完

- [ ] `response.go`:`writeJSON`、`writeError`、`errorResponse`;全项目无 `http.Error`
- [ ] 所有错误为 `application/json` + `{"error":"..."}`;400/404/405(+Allow)/413 正确;500 不泄内部细节
- [ ] `MaxBytesReader` 1 MiB + `errors.As(*http.MaxBytesError)` → 413,之后服务/数据正常
- [ ] 成功路径回归:5 条、过滤、stats、POST 201 都不变
- [ ] `code/findings-api/README.md` 写完(接口/示例/错误/限制/结构/run 命令)
- [ ] `code/findings-api/Dockerfile` + `.dockerignore` 初稿写好(今天不 build)
- [ ] `gofmt -l .` 无输出、`go vet ./...`、`go build ./...`、`staticcheck ./...` 通过
- [ ] 提交 + push;写一行到 `今日.md`「本周已完成」;然后做 LC 121
