# Go HTTP 服务第三课:`POST /findings` + 请求体校验 + `sync.Mutex`(W3 Day3)

> 前置:第一课(两个 GET)、第二课(`min`/`host`/`port` 过滤 + `/stats`)都已完成并复核。今天把服务从"**只读**"升级成"**能写**":把数据放到内存里共享,新增 `POST /findings`,用 `sync.Mutex` 保证并发读写安全。
> 仍然只用标准库:**不碰 Gin、不碰 Dockerfile、不写单元测试(那是寒 W1)**。约 2h20 的新内容 + 验收。
> 配套任务和验证数字在 `plan/今日.md`。

---

## 0. 今天做完后服务长什么样(契约)

| 请求 | 结果 |
|---|---|
| `GET /findings`(可带 `min`/`host`/`port`) | 200 JSON 数组,过滤逻辑**不变**;数据源从"每次读文件"变成"内存里的当前列表" |
| **`POST /findings`** | 请求体是一个 finding JSON 对象 → 校验 → 追加进内存 → **201 Created**,`Content-Type: application/json`,body 是刚创建的那条 finding |
| `GET /stats` | 200;统计的是**当前内存列表**(POST 成功后数字会变) |
| `POST /stats`、`POST /health` | 仍然是 405 |
| `PUT /findings`、`DELETE /findings` 等其它方法 | 405 Method Not Allowed |

### `POST /findings` 请求体校验规则

| 字段 | 规则 |
|---|---|
| `host` | **必填**,去空格后不能是空字符串 |
| `port` | **必填**,整数,1–65535 |
| `severity` | **必填**,只能是 `low` / `medium` / `high`(小写,精确匹配) |
| `cve` | **可选**,字符串;不传 / `""` 都行(不校验格式) |

- 请求体不是合法 JSON、类型不对(如 `"port":"abc"`)、缺必填字段 → **400 Bad Request**(用 `http.Error` 纯文本即可),**且内存数据不能变**。
- 合法 → **201 Created**,body 是存进去的那条 finding(字段和请求一致)。
- 额外多传的字段:**今天不做要求**——`json.Decoder` 默认忽略未知字段,可以接受。
- **只改内存,不写回 `findings.json`**。重启服务后数据恢复成文件里的 5 条——这是今天预期行为,不是 bug(持久化以后再说)。
- 数据在**启动时从 `findings.json` 读一次**;文件读不到 → `log.Fatal` 直接启动失败(不再像以前那样每次请求读文件返回 500)。

### 一个合法请求的例子

```json
{"host":"10.0.0.4","port":8443,"severity":"high","cve":"CVE-2024-0006"}
```

POST 成功后再查(`/stats` 的预期值):

| 请求 | 预期 |
|---|---|
| `GET /findings` | 200,**6 条**,最后一条是 10.0.0.4:8443 |
| `GET /findings?min=high` | 200,3 条 |
| `GET /findings?host=10.0.0.4` | 200,1 条 |
| `GET /findings?port=8443` | 200,1 条 |
| `GET /stats` | `total=6`,`unique_cve=4`,`by_severity` 高3中2低1,`by_host` 顺序 `10.0.0.1=3, 10.0.0.2=1, 10.0.0.3=1, 10.0.0.4=1` |
| 重启服务再 `GET /findings` | 回到 5 条 |

---

## 1. 为什么必须改数据来源:从"每请求读文件"到"内存里一份共享列表"

你前两天的实现:`GET /findings` 每次都在 handler 里 `LoadFindings("findings.json")`,**每个请求都解码出自己的 `list`**——所以 G1 时不用锁,因为根本没什么共享的。

现在要加 POST:如果 POST 只是往它自己的局部切片 append,请求结束就丢了;如果 GET 仍每次读文件,POST 的东西永远查不到。所以改成:

```text
启动时:LoadFindings 一次 → 放进共享变量 allFindings

GET /findings ─┐
GET /stats   ─┼─ 读 allFindings
POST /findings ┘  往 allFindings append(写)
```

`net/http` 会给**每个请求开一个 goroutine**,所以现在**同一块内存有多个 goroutine 并发读、并发写**——不保护就是 data race;`-race` 会直接报 `WARNING: DATA RACE`。今天学的就是:**用 `sync.Mutex` 把对共享数据的访问串起来。**

> 顺带记住这个变化:数据在启动时读一次后,`/findings` 和 `/stats` 里都不再调用 `LoadFindings`;文件缺失变成**启动时** `log.Fatal`。

---

## 2. `sync.Mutex` 的 API(你在 W2 的 counter 里用过)

```go
import "sync"

var mu sync.Mutex

func something() {
	mu.Lock()
	// 临界区:这段代码同一时刻只有一个 goroutine 能进
	mu.Unlock()
}
```

规则:

1. **Lock 与 Unlock 必须成对**,每条 return 路径都不能漏。习惯:拿到锁马上 `defer mu.Unlock()`,但 `defer` 的函数结束才执行——如果中间还要发网络/写响应,锁会被拿太久。**临界区越短越好**:这里只圈住"读/写 `allFindings` 那几行"。
2. **读和写要用同一把锁**。只给 POST append 加锁、GET/stats 不加 = 照样 race。
3. **Mutex 本身不要复制**(不要值传递),用包级变量或指针即可;今天用一个包级 `var mu sync.Mutex` 就够了。
4. `sync.RWMutex`(多读单写的读写锁)以后需要再学,今天统一用 `sync.Mutex`。
5. **锁不保护"逻辑",只保护共享数据**。请求体解码、参数校验、拼响应都可以放在锁外面做。

### 2.1 今天怎么改:最小改动方案

在 `handler.go`(或新文件 `store.go`)顶部加全局变量,并 import `"sync"`:

```go
var (
	mu          sync.Mutex
	allFindings []Finding
)
```

`main.go` 里**启动时读一次**:

```go
func main() {
	data, err := LoadFindings("findings.json")
	if err != nil {
		log.Fatalf("load findings.json: %v", err)
	}
	allFindings = data

	mux := http.NewServeMux()
	// ... 注册不变 ...
}
```

`findings` 的 GET 部分:原来那里的 `findings, err := LoadFindings(...)` 整段删掉。参数校验完之后:

```go
	mu.Lock()
	list := filterFindings(allFindings, minRank, host, port)
	mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(list)
```

为什么可以解锁后再 Encode?`filterFindings` 里 `out := make([]Finding, 0)` 然后 `append(out, f)`——`out` 是**新切片**,元素是 `Finding` 的值拷贝,不指向共享底层数组,所以即使之后别人 append 也不影响它。**千万别写成 `list := allFindings`(只拷了切片头)然后解锁后再过滤/编码——那样会和 append 撞上。**

`stats` 里原来那句 `findings, err := LoadFindings("findings.json")` 及其错误处理也删掉,改成**在锁内拷一份快照**,后面统计代码原样不动:

```go
	mu.Lock()
	findings := make([]Finding, len(allFindings))
	copy(findings, allFindings)
	mu.Unlock()
```

> `copy` 会把底层元素复制到新数组;解锁后拿这份私有快照随便统计、编码,都不再碰共享数据。

---

## 3. 路由:同一个 `/findings` 要同时接 GET 和 POST

现在 `findings` 开头是 `if r.Method != http.MethodGet { 405; return }`,POST 进不来。改成**按方法分发**:

```go
func findings(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		getFindings(w, r) // 原来的查询逻辑(改名,去掉最前面的 405 检查)
	case http.MethodPost:
		postFinding(w, r) // 今天新写
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}
```

- 把原来 `findings` 里的查询代码挪进 `getFindings(w, r)`(记得把 `r.Method != GET` 那个 if 删掉,因为上面已经判过了)。
- `http.MethodPost` 是 `"POST"` 的常量;`http.MethodGet`、`http.MethodPut` 同理。
- `/health`、`/stats` 仍然只要 GET,它们的 405 不动。
- 别忘了 405 之后 return/分支已经结束;`switch` 不会 fallthrough。

---

## 4. 读请求体:`json.NewDecoder(r.Body).Decode(&f)`

前两天是把结构体**编码成 JSON 响应**;今天反过来,**把请求体的 JSON 解码成结构体**:

```go
func postFinding(w http.ResponseWriter, r *http.Request) {
	var f Finding
	if err := json.NewDecoder(r.Body).Decode(&f); err != nil {
		http.Error(w, "invalid JSON body", http.StatusBadRequest)
		return
	}
	// ...
}
```

要点:

- `r.Body` 是请求体,类型 `io.ReadCloser`;服务器会在 handler 返回后自己关,**不用你 `Close`**。
- 传 `&f`(指针),这样函数才能把数据写回你的变量。这和 `Decode(&list)`、`Decode(&findings)` 一样。
- 解码错误包含:不是 JSON、JSON 类型不对(比如 `"port":"abc"`)、空 body(EOF)、字段内容放不进对应类型 → 都是 `err != nil` → **400**,return。
- **没传的字段得到的是零值**:`Host=""`、`Port=0`、`Severity=""`、`CVE=""`。JSON 写 `null` 也可能解码成功得到零值。所以解码成功 ≠ 数据合法,**一定要再校验**。
- 多传的未知字段默认被忽略,不报错(今天 OK)。
- body 里是 JSON 数组 `[]` 或字符串 → 解码到 struct 会报错 →400,不用额外处理。

---

## 5. 校验:先把规则写成一个函数

```go
func validateFinding(f Finding) error {
	if strings.TrimSpace(f.Host) == "" {
		return errors.New("host is required")
	}
	if f.Port < 1 || f.Port > 65535 {
		return errors.New("port must be between 1 and 65535")
	}
	switch f.Severity {
	case "low", "medium", "high":
	default:
		return errors.New("severity must be low, medium or high")
	}
	return nil
}
```

需要 import `"errors"`、`"strings"`。然后在 `postFinding` 里,解码之后、加锁之前:

```go
	if err := validateFinding(f); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
```

- 校验必须**在任何修改数据之前**;校验失败直接 return,内存里什么都不能变。
- `host` 用 `strings.TrimSpace` 判断"全空格"也算空;可选地把 `f.Host = strings.TrimSpace(f.Host)` 再存。
- `port` 缺省是 0 → 被 `f.Port < 1` 拦下;`severity` 缺省是 "" → 被 switch 的 default 拦下。
- `cve` 不检查:可选字段。
- 错误信息是给你自己调试的,不用做得很花哨;状态码对最要紧。

---

## 6. 写内存 + 返回 201

校验通过后:

```go
	// 写:只锁 append 这一小段
	mu.Lock()
	allFindings = append(allFindings, f)
	mu.Unlock()

	// 响应:先头,再状态码,最后 body
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated) // 201
	if err := json.NewEncoder(w).Encode(f); err != nil {
		log.Printf("encode created finding: %v", err)
	}
```

- **`http.StatusCreated` = 201**:资源创建成功,POST 的惯用成功状态(不是 200)。检查状态码时 curl 应该看到 `201 Created`。
- 顺序还是第一课那三条:`Set("Content-Type")` → `WriteHeader(201)` → `Encode`。写在 `WriteHeader` 之后就不会生效。
- `Encode(f)` 把刚存进去的这条原样返回;`f` 是局部变量(值拷贝),解锁后编码它没问题。
- append 返回的新切片要**重新赋给 `allFindings`**(切片长度可能变、底层数组可能搬迁),`append(allFindings, f)` 的返回值不能丢。
- 注意:这里**没有**写回文件;重启就没了(见 §0)。
- 如果你把 `Encode` 的错误处理写成再调 `http.Error(500)`——已经写过 201 头之后改不了,还会打 `superfluous response.WriteHeader`;编码失败只 log 就行。

---

## 7. 验收:curl 怎么测(先停旧服务,重新 `go run .`)

### 7.1 发一个合法 POST(PowerShell 5.1 的引号坑绕开)

PowerShell 直接 `curl.exe -d '{"host":"..."}'` 常被引号规则咬坏。用**写临时 body 文件 + `--data-binary "@文件"`** 最稳:

```powershell
cd C:\Users\Bone\Desktop\github\cloudnative-security-notes\code\findings-api

@'
{"host":"10.0.0.4","port":8443,"severity":"high","cve":"CVE-2024-0006"}
'@ | Set-Content -Encoding ASCII "$env:TEMP\body-valid.json"

curl.exe -i -X POST http://localhost:8080/findings -H "Content-Type: application/json" --data-binary "@$env:TEMP\body-valid.json"
```

> `@'` 和 `'@` 是 PowerShell 的 here-string 边界,`'@` 要在行首。`Set-Content -Encoding ASCII` 不会加 BOM(用 PS5.1 的 UTF8 会加 BOM,Go 的 JSON 解码不认 BOM)。

预期:`HTTP/1.1 201 Created`、`Content-Type: application/json`、body 是:
`{"host":"10.0.0.4","port":8443,"severity":"high","cve":"CVE-2024-0006"}`

接着按 §0 那张表查:`/findings`→6、`?min=high`→3、`?host=10.0.0.4`→1、`?port=8443`→1、`/stats`→total6/unique_cve4/high3 medium2 low1/by_host 顺序 .1=3,.2=1,.3=1,.4=1。

### 7.2 非法输入必须全部 400,且数据不变

可以用同样的办法把 `$body` 写进临时文件,或一行:

```powershell
function Test-BadPost($json) {
    [IO.File]::WriteAllText("$env:TEMP\body-bad.json", $json)
    curl.exe -s -o NUL -w "%{http_code}`n" -X POST http://localhost:8080/findings `
        -H "Content-Type: application/json" --data-binary "@$env:TEMP\body-bad.json"
}
Test-BadPost '{"host":"10.0.0.4"}'                                   # 缺 port/severity → 400
Test-BadPost '{"port":8443,"severity":"high"}'                        # 缺 host → 400
Test-BadPost '{"host":"10.0.0.4","port":0,"severity":"high"}'         # port 0 → 400
Test-BadPost '{"host":"10.0.0.4","port":65536,"severity":"high"}'     # 越界 → 400
Test-BadPost '{"host":"10.0.0.4","port":8443,"severity":"critical"}'  # 级别非法 → 400
Test-BadPost '{"host":"10.0.0.4","port":"abc","severity":"high"}'     # 类型不对 → 400
Test-BadPost '{bad json'                                              # 坏 JSON → 400
```

（`[IO.File]::WriteAllText` 默认 UTF-8 无 BOM,这里都是 ASCII 字符,没问题。）

跑完这一串后再 `GET /findings` / `/stats`:**第一段合法 POST 后是 6 条,total=6,不能变成更多**——非法请求一条都不能写进去。再发一条**不带 `cve`** 的合法请求应 201 且响应里 `"cve":""`。

方法检查:`curl.exe -i -X POST http://localhost:8080/stats` → 405;`POST /health` → 405;`curl.exe -i -X PUT http://localhost:8080/findings` → 405。

### 7.3 `-race` 并发读 + 写(证明锁真的加对了)

先用 `go run -race .` 起服务;在终端 2、3 同时打:

```powershell
# 终端 2:连续发 30 个 POST(用 7.1 的 body 文件)
1..30 | ForEach-Object { curl.exe -s -o NUL -X POST http://localhost:8080/findings -H "Content-Type: application/json" --data-binary "@$env:TEMP\body-valid.json" }

# 终端 3:连续读 /stats 和 /findings
1..200 | ForEach-Object { curl.exe -s -o NUL http://localhost:8080/stats; curl.exe -s -o NUL http://localhost:8080/findings?min=high }
```

然后回终端 1 `Ctrl+C`。**全程服务端不能出现 `WARNING: DATA RACE`**。如果出现了,看两段栈:通常是一边 `append`,另一边在 `filterFindings`/`stats` 里读同一底层数组——八成是漏锁或解锁太早。测完重启服务就回到 5 条。

> 注意:这段时间 `loadcheck` 会报 `jsonOK` 不达标,因为它要求数组正好 5 条;POST 后条数变了,它不再是今天的验收工具。**G1 的 loadcheck 只在刚启动、还是 5 条的只读状态用。**

---

## 8. 常见错误对照

| 现象 | 原因 / 修法 |
|---|---|
| POST 还是 405 | `findings` 开头还在 `if r.Method != http.MethodGet`,改成 switch 分发 |
| POST 返回 200 被当成成功 | 用了默认 200;成功要 `w.WriteHeader(http.StatusCreated)` 并且在校验之后 |
| 201 响应 body 空 / Content-Type 变 text | `WriteHeader` 调在 `Header().Set` 之前,或不必要地 `http.Error`;顺序是 Set → WriteHeader → Encode |
| 非法请求也写进去了 | 先 append 后校验;校验失败没 return;必须校验后才加锁 append |
| `invalid JSON body` 而且 `port` 传的是字符串 | JSON 类型不匹配属于解码错误,是 400,不是 500 |
| 不传 `port` 的请求居然通过 | `Port` 零值 0 没校验?`< 1` 会拦住;不通过说明你校验写漏/写反 |
| `-race` 报 DATA RACE | 有的读路径没锁(GET 或 stats 其一),或者解锁后还在用共享切片;把过滤/统计用到的数据在锁内拷贝好再放锁 |
| `findings` 里再 `findings, err := LoadFindings(...)` 编译报同名字冲突/声明错误 | 旧代码没删干净;GET/STATS 改为读 `allFindings`(或它的锁内快照),`LoadFindings` 只在 main 启动时调 |
| 服务起不来 `open findings.json: no such file` | 启动加载失败,`log.Fatal` 退出——先 `cd findings-api` 再运行 |
| 重启后 POST 的数据没了 | 预期:只写内存。今天不做持久化 |
| 测完 POST 后 loadcheck 说 jsonOK 低 | loadcheck 写死要 5 条;重启服务回到初始状态再用它 |
| 并发测试没看到任何 DATA RACE,但也没看到 POST 结果 | `-race` 不报是好事;确认终端 2 的 POST 真的发了(去掉 `-o NUL` 看一次 body/状态) |

---

## 9. 自测(做完能答出来才算学会)

1. 为什么加 POST 之前不用锁,加 POST 之后就必须加?变化点是什么?
2. `mu.Lock()` 后忘了 `mu.Unlock()` 会怎样?为什么推荐把 Unlock 写成立即 `defer` 或把临界区做小?
3. 只给 POST 的 `append` 加锁,GET 和 stats 不加,行不行?为什么?
4. 为什么`list := allFindings` 解锁后再 `filterFindings(list, ...)` 不安全,而 `filterFindings(allFindings, ...)` 在锁内做、拿到 `out` 后解锁再编码就安全?
5. `json.NewDecoder(r.Body).Decode(&f)` 之后,缺少 `port` 字段时 `f.Port` 是什么?为什么还必须校验?
6. 为什么 `WriteHeader(http.StatusCreated)` 必须在 `Header().Set("Content-Type",...)` 之后?不调用 `WriteHeader` 会发生什么?
7. `POST /stats` 应该返回什么?`POST /findings` 成功、失败分别是什么状态码?
8. 如果 `append` 之后 `allFindings` 的底层数组换了地址,其它 goroutine 手里之前的切片还安全吗?为什么必须在锁内取快照?

<details>
<summary>参考答案</summary>

1. 之前每个请求独立 `LoadFindings`、各自解码私有 slice,没有共享可变数据;现在启动时读一次,GET/stats/POST 共享同一个 `allFindings`,POST 会写它,`net/http` 每请求一个 goroutine,读写并发 → 必须同步。
2. 别的 goroutine 永远拿不到锁 → 永久阻塞(整个服务卡住),`go run -race` 停不掉只能 Ctrl+C。`defer` 保证提前 return 也解锁;临界区小则阻塞时间短。
3. 不行。data race 发生在"并发访问同一内存且至少一方写",读的一方没锁照样是 race;所有访问共享切片的路径用同一把锁。
4. `list := allFindings` 只复制切片头(指针/长度/容量),底层数组仍共享;解锁后再 range/filter,同时 POST append 可能写同一个底层数组 → race。`filterFindings` 内部 `make` 了新切片、值拷贝了元素,解锁后 `out` 不再依赖共享数组,可以安全编码。
5. 零值 0。缺字段不是解码错误;零值不代表合法,`port` 必须 1–65535,0 要 400。
6. 状态码/响应头一旦 `WriteHeader` 或第一次写 body 就发出去了,之后再 Set 头不生效;不调用 `WriteHeader` 则默认 200,不是 201。
7. `POST /stats` → 405;POST /findings 合法 → 201;JSON/校验失败 → 400;非 GET/POST 方法 → 405。
8. append 在容量不够时新数组、旧数组不变;够的时候原地写也只是在锁内;不管哪种,读取必须在锁内拿到自己的快照(`filterFindings` 的 new slice 或 copy),解锁后不再碰共享的切片头/底层数组。

</details>

---

## 10. 今天做到什么算完

- [ ] 启动只读一次 `findings.json` 到共享 `allFindings`;GET /findings 与 /stats 不再每次读文件
- [ ] GET/STATS 的读和 POST 的写都用同一把 `sync.Mutex` 保护;GET/stats 用锁内生成/拷贝的快照
- [ ] `POST /findings`:合法 → 201 + JSON 回显;非法 → 400 且数据不变;其它方法 → 405
- [ ] 初始 5 条 → POST 示例 → 6 条、`/stats` 数值按 §0 变化;非法请求后仍 6 条
- [ ] `go run -race .` 下并发 POST 30 次 + 并发读 stats/findings 200 次,无 `WARNING: DATA RACE`
- [ ] `gofmt -l .` 无输出,`go vet ./...`、`go build ./...` 通过
- [ ] 记一行到 `今日.md`「本周已完成」;`git add` 时确认不把 exe 提进去

> 范围到此为止:**不做持久化、不做 go test、不上 Gin/Dockerfile**。这些在后面的日程里。
