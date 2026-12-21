# Go HTTP 服务第一课:`net/http` + JSON,把 `/health` 和 `/findings` 跑起来

> 这是「W3 Day 1」的配套教程。上次给的 Go by Example 两页只教了最简 hello servers 和 JSON 序列化,**没有把它们接起来**,也没有讲 `NewServeMux`、`Content-Type`、405 —— 是我参考资料没配齐。这篇补齐,不用自己摸索。
> 目标:写一个程序,运行后浏览器/curl 访问 `http://localhost:8080/health` 和 `/findings` 能拿到 JSON。
> 只用标准库:`net/http` + `encoding/json` + `os` + `log`。**不要 Gin,不要 Dockerfile**。

---

## 0. 先看全貌:一个 HTTP 服务由哪几块组成

```text
浏览器/curl  --HTTP请求-->  http.ListenAndServe(":8080", mux)
                                   │
                                   ▼
                              ServeMux(路由器)
                         /health ──► handler 函数
                         /findings ─► handler 函数
                                   │
                                   ▼
                     w (ResponseWriter) 写状态码/Header/body
                                    返回 response
```

- `http.ListenAndServe(addr, handler)`:**开始监听端口**。它是个死循环,程序一直跑着等请求;只有在出错时才会返回。所以 main 里最后一行常写 `log.Fatal(http.ListenAndServe(...))`。
- `http.NewServeMux()`:路由器。`mux.HandleFunc("/health", 某个函数)` = 注册"这个路径交给这个函数处理"。
- **handler 函数**的固定签名:`func(w http.ResponseWriter, r *http.Request)`。参数名字可以换,类型不能变。
  - `w`:往响应里写东西用的。它有 `Header()`、`Write()`、`WriteHeader()` 三个方法;
  - `r`:这一次请求。`r.Method` 是 `"GET"`/`"POST"` 等,`r.URL.Path` 是路径,`r.Body` 是请求体(后面做 POST 才用)。
- **每个请求 → 一个新的 goroutine**:`net/http` 自动并发处理多个请求。所以你不用自己写 `go func` 去接收请求。

### 最小 hello(先看形状)

```go
package main

import (
	"fmt"
	"net/http"
)

func main() {
	mux := http.NewServeMux()

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, "hello")
	})

	http.ListenAndServe(":8080", mux)
}
```

这段能跑,但它是**纯文本** hello,不是我们的 JSON 服务。下面是逐块补齐。

---

## 1. `http.NewServeMux` + `HandleFunc`:路由

```go
mux := http.NewServeMux()
mux.HandleFunc("/health", healthHandler)
mux.HandleFunc("/findings", findingsHandler)
```

- `NewServeMux()` 返回一个**自己的路由器**。
- 不要用包级的 `http.HandleFunc("/health", ...)`:那用的是全局默认路由器(DefaultServeMux),多个库都往上注册时容易撞路径。用 `mux := http.NewServeMux()` 更清楚。
- `mux.HandleFunc(pattern, handlerFunc)`:第一个参数是路径,第二个是**签名正确的函数**。
- 路径没有注册时,ServeMux 默认返回 **404 Not Found**(不用你手写)。
- 路径 `/health` 后面不带 `/`:只匹配 `/health` 本身;如果注册成 `/health/`,就会匹配 `/health/` 及以下所有子路径。我们两个接口都用不带尾斜杠的精确路径。
- (Go 1.22+ 支持 `mux.HandleFunc("GET /health", ...)` 这种带方法的模式,POST 会自动 405;但为了你看清"方法检查"这件事,这次自己用 `r.Method` 判断。)

handler 可以是匿名函数(闭包),好处是能直接用它外面的 `findings` 变量:

```go
mux.HandleFunc("/findings", func(w http.ResponseWriter, r *http.Request) {
	// 这里能用 main 里的 findings
})
```

---

## 2. `http.ResponseWriter`:状态码、Header、body

HTTP 响应大概长这样:

```text
HTTP/1.1 200 OK                ← 状态码
Content-Type: application/json ← 响应头(Header)
                               ← 空行
{"status":"ok"}                ← body
```

用 `w` 写:

```go
w.Header().Set("Content-Type", "application/json") // 1) 设响应头
w.WriteHeader(http.StatusOK)                       // 2) 写状态码(可选:不写默认 200)
w.Write([]byte(`{"status":"ok"}`))                  // 3) 写 body
```

### 三条必须记的顺序规则

1. **设 Header 必须在 WriteHeader / Write 之前**。一旦 body 已经开始写(或写入了状态码),再 `w.Header().Set(...)` 也不会生效。所以我们总是先 `Set("Content-Type", ...)`,再写 body。
2. **不设 Content-Type,Go 会自己猜**:body 是 JSON 时通常会猜成 `text/plain; charset=utf-8`。浏览器/curl 就会把它当纯文本看。所以必须自己设 `application/json`。
3. **`WriteHeader(code)` 只能调用一次**:之后默认就是 200。若写 body 前没调用过,第一次 `Write` 时会自动发 200。

`http.Error(w, "method not allowed", http.StatusMethodNotAllowed)` 是一个快捷方式,它会自动:

- 设状态码 405;
- 设 `Content-Type: text/plain; charset=utf-8`;
- 写一行错误文字到 body;
- 并结束这次头部的设置(不能再改状态码)。

**用完一定要 `return`**,否则 handler 继续往下写 JSON,就会写出"405 的 body 后面又跟了 JSON"的坏响应。

---

## 3. 返回 JSON:`json.NewEncoder(w).Encode(v)`

Go 里把一个值变成 JSON 有两种常用写法:

| 写法 | 结果 | 适合 |
|---|---|---|
| `b, err := json.Marshal(v)` | 得到 `[]byte` | 想把 JSON 存起来、放进别的地方 |
| `json.NewEncoder(w).Encode(v)` | 直接写进实现了 `io.Writer` 的东西 | **HTTP 响应**,直接写进 `w` |

`http.ResponseWriter` 正好有 `Write([]byte)` 方法,实现了 `io.Writer`,所以可以直接:

```go
w.Header().Set("Content-Type", "application/json")
err := json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
```

它会写出的 body 是:

```json
{"status":"ok"}
```

**末尾带一个换行**(`Encode` 会加 `\n`),这是合法 JSON,JSON 解析器不管换行,所以没问题。

`/findings` 就直接 Encode 切片:

```go
err := json.NewEncoder(w).Encode(findings) // findings 是 []Finding
```

会得到 JSON 数组,第一条长这样(字段名来自你的 struct tag):

```json
[{"host":"10.0.0.1","port":22,"severity":"high","cve":"..."}, ...]
```

> 不用手动 `json.Marshal` 再 `fmt.Fprintln(w, string(b))`。`Encoder` 少一步类型转换,也少一个忘记检查的 error。

要返回自定义对象时,可以定一个临时结构体或 map:

```go
json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
```

---

## 4. 启动时读 `findings.json`

```go
type Finding struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Severity string `json:"severity"`
	CVE      string `json:"cve"`
}

func loadFindings(path string) ([]Finding, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var findings []Finding
	if err := json.NewDecoder(f).Decode(&findings); err != nil {
		return nil, err
	}
	return findings, nil
}
```

- `os.Open` 打开文件,`defer f.Close()` 保证退出函数时关文件;
- `json.NewDecoder(f).Decode(&findings)` 从文件里解码出 `[]Finding`——和你在 Go-CLI 里一样;
- 错误往上传,在 main 里 `log.Fatalf("加载 findings.json: %v", err)` → 打印原因并退出(启动阶段一个文件都读不到,服务没必要开);
- **必须在 `findings-api` 目录里运行**:`findings.json` 是相对路径,`go run .` 的当前目录是你终端 `cd` 进的目录。如果你在 VS Code 里把工作目录设成仓库根,就会报 `open findings.json: no such file` —— 先 `cd` 到 `findings-api` 再跑。

---

## 5. 只允许 GET:手写 405

每个 handler 开头都做同一件事:

```go
if r.Method != http.MethodGet {
	http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	return
}
```

- `r.Method` 是 `"GET"` / `"POST"` / `"PUT"` ... 的字符串;用标准库常量 `http.MethodGet` 比手写 `"GET"` 好;
- `http.StatusMethodNotAllowed` 就是状态码 `405`(不用记数字);
- 先检查方法,再设 JSON 的 Content-Type,这样 405 的 body 就是 `http.Error` 的纯文本;
- 一定 `return`。否则 POST 请求会先被写入 405,又继续执行 JSON 的 `Encode`,结果前面是 405 头、后面混着 JSON。

`curl -X POST` 的结果会像:

```text
HTTP/1.1 405 Method Not Allowed
Content-Type: text/plain; charset=utf-8
...
method not allowed
```

这是对的:405 是错误响应,不要求它也用 JSON。

---

## 6. 完整参考实现(`findings-api/main.go`)

下面是能直接跑的版本,把每一块拼起来。**先自己按上面的解释敲,卡住再对照它。**

```go
package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
)

type Finding struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Severity string `json:"severity"`
	CVE      string `json:"cve"`
}

func loadFindings(path string) ([]Finding, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var findings []Finding
	if err := json.NewDecoder(f).Decode(&findings); err != nil {
		return nil, err
	}
	return findings, nil
}

func main() {
	findings, err := loadFindings("findings.json")
	if err != nil {
		log.Fatalf("load findings.json: %v", err)
	}

	mux := http.NewServeMux()

	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	})

	mux.HandleFunc("/findings", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(findings); err != nil {
			log.Printf("encode findings: %v", err)
		}
	})

	log.Println("listening on :8080")
	log.Fatal(http.ListenAndServe(":8080", mux))
}
```

说明:

- `findings` 在启动时读一次后,被 closure 捕获使用;只读不写,在多个请求里同时读它是安全的(没有写,就没有 data race)。以后做 `POST /findings` 时,才需要加 `sync.Mutex`。
- `json.NewEncoder(w).Encode(...)` 的返回值的 error 一般只会在客户端中途断开时出现;这里用 `log.Printf` 记一下就可以。不能因为编码失败再去改已发出的 200 状态码。
- `log.Fatal(http.ListenAndServe(...))`:只有当监听失败(端口被占)或服务异常退出时,`ListenAndServe` 才返回一个非 nil 错误;打印后退出。
- 末尾 `http.ListenAndServe` 会一直阻塞。**Ctrl+C 停止**。这算正常退出,不是程序报错。

### 目录和命令

```powershell
cd C:\Users\Bone\Desktop\github\cloudnative-security-notes\code
mkdir findings-api
cd findings-api
go mod init findings-api
copy ..\Go-CLI\findings.json .
```

文件结构:

```text
code/findings-api/
├── go.mod
├── findings.json
└── main.go
```

---

## 7. 怎么测(两个终端)

**终端 1**:

```powershell
cd C:\Users\Bone\Desktop\github\cloudnative-security-notes\code\findings-api
go run .
```

看到 `listening on :8080` 就说明在跑了(光标会卡在那,这是对的服务在等请求;按 Ctrl+C 停)。

**终端 2**:

```powershell
curl.exe -i http://localhost:8080/health
curl.exe -i http://localhost:8080/findings
curl.exe -i -X POST http://localhost:8080/health
```

- 用 `curl.exe`,不要只写 `curl` —— PowerShell 会把 `curl` 解释成 `Invoke-WebRequest` 的别名,参数不一样。
- `-i` 是"把响应头也显示出来",能看 `Content-Type` 和状态码。
- `/health` 应看到 `HTTP/1.1 200 OK`、`Content-Type: application/json`、body `{"status":"ok"}`。
- `/findings` 应看到同样的 200 和 `Content-Type`,body 是以 `[` 开头、包含 5 个 `{...}` 的数组。
- `-X POST` 应看到 `405 Method Not Allowed`,而不是 200。

也可以在浏览器地址栏直接打开 `http://localhost:8080/health`。只测试 GET 可以用浏览器;测试 POST 还是要 curl。

---

## 8. 常见错误对照

| 现象 | 原因 / 修法 |
|---|---|
| `open findings.json: no such file or directory` | 当前目录不对;先 `cd findings-api` 再 `go run .` |
| 浏览器显示纯文本、`Content-Type: text/plain` | 忘了 `w.Header().Set("Content-Type", "application/json")`,或设在了 Write 之后 |
| POST 返回 200 而不是 405 | 没检查 `r.Method`,或检查了但忘了 `return` |
| 报 `http: superfluous response.WriteHeader call` | 一行里多次 WriteHeader;检查是否在 `http.Error` 后没 return、或重复写状态码 |
| 报 `listen tcp :8080: bind: address already in use` | 8080 被别的程序(另一个终端里的上次 go run?)占了;先关掉旧服务,或临时换 `:8081` |
| 浏览器访问根路径 `/` 显示 404 | 正常:你只注册了 `/health` 和 `/findings`,没有注册 `/` |
| 改代码后刷新页面没变化 | 服务要 Ctrl+C 停掉再 `go run .`;`go run` 不是热重载 |
| 服务起来就退出 | 看终端里 `log.Fatal` 打印了什么;最常见是 `findings.json` 读不到 |

---

## 9. 自测(能回答再做下一课)

1. `http.NewServeMux()` 和 `http.ListenAndServe(addr, handler)` 分别负责什么?
2. 一个 handler 的签名是什么?`w` 和 `r` 各是什么?
3. 为什么设 `Content-Type` 要在写 body 之前?不设会怎样?
4. `json.NewEncoder(w).Encode(v)` 比 `json.Marshal(v)` 在 handler 里少哪一步?
5. 为什么 `http.Error(...)` 后面必须 `return`?
6. 为什么 `GET /findings` 不用加锁也安全?什么时候才需要 Mutex?
7. 为什么 `net/http` 能"并发处理"多个请求?你写过 `go` 语句吗?
8. 只读 findings 接口,不写。预测:如果同时来 100 个 GET,会发生什么?

<details>
<summary>参考答案</summary>

1. `ServeMux` 存路由(路径→handler);`ListenAndServe` 监听端口、接收请求、调用 mux。
2. `func(w http.ResponseWriter, r *http.Request)`;`w` 用来写状态码/Header/body,`r` 是本次请求的方法、路径、头、body。
3. Write 之后响应头已发出,再 Set 不生效;不设 Content-Type,Go 会按 body 内容猜,JSON 通常被猜成 text/plain。
4. 不用先 Marshal 成 `[]byte` 再 Write,Encoder 直接写进 `io.Writer`(w 就是)。
5. `http.Error` 已经写了 405 头;不 return 会继续写 JSON,出现 superfluous WriteHeader 或坏响应。
6. findings 启动后只读不写;多个 goroutine 同时只读同一份数据没有数据竞争。以后加 POST 改这个切片就要 Mutex。
7. net/http 对每个请求在一个独立 goroutine 里执行 handler;你没写 `go`,框架替你写了。
8. 100 个 handler goroutine 并发只读同一个切片,都安全;Go 调度器/内核决定实际的并行度,输出顺序不一定按请求到达顺序。

</details>

---

## 10. 遇到问题看哪里

- 官方 `net/http` 文档:https://pkg.go.dev/net/http
- `ServeMux` 的匹配规则:https://pkg.go.dev/net/http#ServeMux
- `http.ResponseWriter`:https://pkg.go.dev/net/http#ResponseWriter
- `json.Encoder`:https://pkg.go.dev/encoding/json#NewEncoder
- Go by Example HTTP Servers(最简 hello):https://gobyexample.com/http-servers
- Go by Example JSON:https://gobyexample.com/json

读完这篇就够做 Day 1。注意:Day 1 不碰 POST 请求体的解析、不碰数据库、不碰 Dockerfile,也不要用 Gin。把两个 GET 接口跑通、看到 `-i` 的响应头,就算完成。

# log.Fatalf

一句话总结：`log.Fatalf` 是“打印错误并直接杀掉整个进程”，而 `fmt.Errorf` 是“造一个错误对象返回给上层处理”，两者一个是**终结者**，一个是**传递者**。

| 维度             | `log.Fatalf`                        | `fmt.Errorf`           |
| ---------------- | ----------------------------------- | ---------------------- |
| 所属包           | `log`                               | `fmt`                  |
| 返回值           | 无                                  | `error` 接口对象       |
| 输出目标         | 标准错误 `os.Stderr`，带时间戳      | 不输出，只返回对象     |
| 对程序的影响     | 调用 `os.Exit(1)`，**进程立即终止** | 无，程序继续运行       |
| `defer` 是否执行 | **不会执行**                        | 正常执行               |
| 典型位置         | `main` 函数、初始化阶段             | 任意函数，尤其是库代码 |

## 一、log.Fatalf：报错 + 自杀

```go
config, err := loadConfig("config.yaml")
if err != nil {
    log.Fatalf("无法加载配置文件: %v", err)
    // 这一行之后的代码永远不会执行
}
```

它等价于：

```go
log.Printf("无法加载配置文件: %v", err)
os.Exit(1)
```

两个关键副作用：

1. **输出到 stderr 而不是 stdout**，方便日志系统把错误流单独收集。
2. **`defer` 不会执行**。因为 `os.Exit` 是直接终止进程，不走正常的栈展开：

```go
func main() {
    defer fmt.Println("清理资源")  // 永远不会打印
    log.Fatalf("致命错误")
}
```

这点在写服务端时特别危险——如果 `log.Fatalf` 出现在某个请求的 handler 里，一个用户的异常请求就能把整个服务干掉。

## 二、fmt.Errorf：造一个错误对象

```go
func readFile(path string) ([]byte, error) {
    data, err := os.ReadFile(path)
    if err != nil {
        return nil, fmt.Errorf("读取文件 %s 失败: %w", path, err)
    }
    return data, nil
}
```

它不打印、不退出，只是**把一个 error 值返回给调用方**，由上层决定是重试、降级还是终止。

注意 `%w` 这个动词（Go 1.13+），它会把底层错误**包装**进新错误里，形成错误链，这样上层还能用 `errors.Is` / `errors.As` 做判断：

```go
if errors.Is(err, os.ErrNotExist) {
    // 能穿透 fmt.Errorf 包装，识别出原始错误
}
```

如果用 `%v` 而不是 `%w`，错误链就断了，`errors.Is` 会失效。

## 三、为什么不能在普通函数里用 Fatalf

这是 Go 社区的一条铁律：**库代码永远不要调用 `log.Fatal`**。

```go
// ❌ 错误示范
func readConfig() {
    if err != nil {
        log.Fatal(err)  // 调用方根本没机会处理
    }
}

// ✅ 正确示范
func readConfig() error {
    if err != nil {
        return fmt.Errorf("读取配置失败: %w", err)
    }
    return nil
}
```

原因很直接：你的函数可能被别人当库调用，别人不知道你会突然把进程杀掉。把决定权交给调用方才是 Go 的错误处理哲学。

## 四、标准搭配：底层 Errorf，顶层 Fatalf

这两者不是二选一，而是**配合使用**：

```go
// 底层：返回错误，附加上下文
func connectDB(dsn string) (*sql.DB, error) {
    db, err := sql.Open("mysql", dsn)
    if err != nil {
        return nil, fmt.Errorf("打开数据库连接失败: %w", err)
    }
    if err := db.Ping(); err != nil {
        return nil, fmt.Errorf("数据库 ping 失败: %w", err)
    }
    return db, nil
}

// 顶层：决定要不要死
func main() {
    db, err := connectDB("user:pass@tcp(127.0.0.1:3306)/mydb")
    if err != nil {
        log.Fatalf("启动失败: %v", err)  // 启动阶段没救，直接退出
    }
    defer db.Close()

    mux := http.NewServeMux()
    mux.HandleFunc("/health", healthHandler)
    log.Fatal(http.ListenAndServe(":8080", mux))
}
```

`main` 里最后那句 `log.Fatal(http.ListenAndServe(...))` 是最经典的用法——服务监听失败（比如端口被占），程序确实没法继续了，直接退出并打印原因。

## 五、顺带区分一下 log.Printf 和 fmt.Printf

既然聊到 `log` 包和 `fmt` 包，这两个也常被搞混：

|        | `fmt.Printf`             | `log.Printf`                 |
| ------ | ------------------------ | ---------------------------- |
| 输出到 | stdout                   | stderr                       |
| 时间戳 | 无                       | 默认带 `2026/12/20 15:04:05` |
| 用途   | 给用户看的输出、CLI 交互 | 给开发者/运维看的运行记录    |

写服务端时，日志一律用 `log` 包（或 `slog`、`zap`），因为时间戳和 stderr 分流在生产环境排查问题时是刚需。

## 六、还有个兄弟：log.Panicf

|              | 行为                | defer    | 能否 recover |
| ------------ | ------------------- | -------- | ------------ |
| `log.Fatalf` | 打印 + `os.Exit(1)` | ❌ 不执行 | ❌ 不能       |
| `log.Panicf` | 打印 + `panic()`    | ✅ 执行   | ✅ 可以       |

`log.Panicf` 会触发 panic，栈展开时 `defer` 会正常执行，而且可以被上层的 `recover` 捕获。所以如果你需要清理资源，用 `Panicf` 比 `Fatalf` 安全一点——但业务代码里两个都不该随便用。

需要我再讲讲 `%w` 和 `%v` 在错误包装上的具体差异，或者怎么用 `errors.Is` / `errors.As` 做错误判断吗？
