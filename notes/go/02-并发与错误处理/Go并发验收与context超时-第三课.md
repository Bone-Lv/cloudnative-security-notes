# G1–G3 知识点:`http.Response`、并发收齐结果、`context.WithTimeout`

> 这篇是补课:之前布置 G1–G3 时只说了"检查什么",没把用到的 API 讲清。这里把做 G1/G2/G3 要用的知识点一次补齐,配合 `plan/今日.md` 的「今晚加餐 G1–G3」看。
> 对应关系:G1 用 §1–§4,G2 用 §5,G3 用 §6–§7。所有例子只用标准库。

---

## 1. `http.Get` 返回的到底是什么

函数签名:

```go
func Get(url string) (resp *http.Response, err error)
```

两个返回值:`resp` 是**响应对象**,`err` 是**请求过程**有没有出错。`http.Response` 里你要用的字段:

| 想知道什么 | 怎么写 | 类型 / 说明 |
|---|---|---|
| 状态码(200/400/500...) | `resp.StatusCode` | `int`;和 `http.StatusOK`(就是 200)、`http.StatusBadRequest` 比 |
| "200 OK" 这段文字 | `resp.Status` | `string`,只适合打日志,**判断状态用 StatusCode** |
| 响应头里的某个字段 | `resp.Header.Get("Content-Type")` | `resp.Header` 是 `map[string][]string`;`.Get` 返回 `string`,取不到是 `""` |
| 响应体 | `resp.Body` | 实现了 `io.Reader` 和 `io.Closer`;**只能顺序读一次**,读完要 `Close()` |

### 1.1 先判 `err`,再碰 `resp`

```go
resp, err := http.Get(url)
if err != nil {
	// 连接被拒绝、DNS 失败、超时……这时 resp 一般是 nil,绝对不能读 resp.StatusCode
	return result{err: err}
}
defer resp.Body.Close()
```

**顺序反了(SQL 里 nil 解引用)会 panic。** `defer` 放在 `err != nil` 检查之后。

### 1.2 最关键的坑:收到 4xx/5xx,`err` 仍然是 `nil`

`err != nil` 只代表"没拿到响应"(网络层失败)。只要服务器回了 HTTP 响应——哪怕是 400、404、500——`http.Get` 都是 `err == nil`,要**自己看状态码**:

```go
if resp.StatusCode != http.StatusOK {
	return result{err: fmt.Errorf("status=%d", resp.StatusCode)}
}
```

这就是"response 的状态码怎么获取"的完整答案:`resp.StatusCode`。不要用 `err` 判断业务状态。

### 1.3 `Content-Type` 怎么判断

```go
ct := resp.Header.Get("Content-Type")
if !strings.HasPrefix(ct, "application/json") {
	// 失败
}
```

我们的服务返回的正好是 `application/json`,但以后可能带 `; charset=utf-8`,所以用 `strings.HasPrefix` 比 `==` 稳。`Header.Get` 的 key 大小写不敏感,写 `"Content-Type"` 即可。

### 1.4 Body 读完要关

```go
defer resp.Body.Close() // 每个 goroutine 只发一次请求,这样写正好
```

不关 → 连接/资源泄露。**注意**:如果是在同一个函数里 `for` 循环发 100 次,不能每次都 `defer`(函数结束才关)→ 应该每轮用完立刻 `resp.Body.Close()`。G1 是**每个 goroutine 只发一次**,所以 `defer` 是标准写法。

---

## 2. 把响应体解码、数条目

G1 里的 loadcheck 是另一个 `package main`,拿不到父目录的 `Finding` 类型也没关系——我们只关心"是不是 5 条合法 JSON",用 `json.RawMessage`:

```go
var list []json.RawMessage
if err := json.NewDecoder(resp.Body).Decode(&list); err != nil {
	// body 不是合法 JSON
}
if len(list) != 5 {
	// 条数不对
}
```

- `json.RawMessage` 就是"一段原始 JSON",`[]json.RawMessage` 解码 JSON 数组。
- `Decode(&list)` 后 body 被读到底;再 `Close`。
- body 是 `[]` → `err == nil` 且 `len(list) == 0`,不算解码失败、算条数不对。

---

## 3. goroutine 并发:起跑线 + 收结果 + 等齐

你现在的 `loadcheck/main.go` 骨架里已经能看出三个要改的点,先讲清原理:

### 3.1 `start` 是起跑线:阻塞等待,不是"判断 ok"

```go
start := make(chan struct{})

go func() {
	<-start // 没 close 之前卡在这里;main close 之后一起放行
	// 发请求...
}()

// main:
close(start)
```

- 向未关闭的 channel 接收会**阻塞**;`close(start)` 之后,所有正在等的接收立刻被唤醒。
- 你写的 `if _, ok := <-start; !ok { ... }` 实际能跑(closed channel 的接收返回零值和 `ok == false`),但方向是反的、多一层判断,容易看晕。直接 `<-start` 就行——**不用 `ok`**,我们不是要读数据,只是等关闭信号。
- `close` 只能由发送方 close 一次;这里没人发送,`start` 纯粹当信号用。

### 3.2 不要用 `log.Fatal` 在 goroutine 里"报错"

`log.Fatal` 会直接调用 `os.Exit(1)`,**整个进程立刻退出**,其他 goroutine 没机会返回,也打不出汇总。goroutine 里的错误要**打包进结果交回 main**,由 main 统计后统一打印/统一决定退出。

### 3.3 main 不等 goroutine 就会先退出

main 函数一返回,进程就结束,刚起的 goroutine 会被直接带走——你现在的代码 `close(start)` 后就结束了,所以什么也看不到。必须**收齐 n 个结果**再打印。

最顺手的写法:每个 goroutine 把结果发进一个**容量为 n 的缓冲 channel**,main 收 n 次。

```go
type result struct {
	status200 bool
	jsonOK    bool
	err       error
}

results := make(chan result, n) // 缓冲 n:每个 goroutine 一定发得进,不会互相堵
start := make(chan struct{})

for i := 0; i < n; i++ {
	go func() {
		<-start
		results <- checkOne(url) // checkOne 永远返回一个 result,包括出错时
	}()
}

startTime := time.Now() // 计时从"放行前"开始
close(start)            // 放行

status200, jsonOK := 0, 0
for i := 0; i < n; i++ {
	r := <-results
	if r.status200 {
		status200++
	}
	if r.jsonOK {
		jsonOK++
	}
	if r.err != nil {
		// 记前几条失败原因
	}
}
elapsed := time.Since(startTime)
fmt.Printf("total=%d status200=%d jsonOK=%d elapsed=%v\n", n, status200, jsonOK, elapsed)
```

要点:

- **缓冲 `make(chan result, n)`**:即使 main 还没来得及接收,goroutine 发送也不会阻塞。
- main **正好收 n 次**——所以要求每个 goroutine 无论成败都发送一次(把失败放进 `result.err`,不要提前 return 不发送),否则 main 永远等不到第 n 个 → 死锁。
- 这里不需要 `close(results)` 也不需要 `sync.WaitGroup`:知道固定有 n 个结果,收 n 次即可。
- `elapsed` 用 `time.Now()` 和 `time.Since(startTime)`;打印用 `%v`,`time.Duration` 会自动显示成 `8.7ms` 这种格式。
- `url`、`n` 在 goroutine 里都是只读,没问题;计数字段只在 main 的循环里改,没有数据竞争。

一个**可参考形状**的 `checkOne`(自己敲,不是整段复制):

```go
func checkOne(url string) result {
	resp, err := http.Get(url)
	if err != nil {
		return result{err: err}
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return result{err: fmt.Errorf("status=%d", resp.StatusCode)}
	}
	r := result{status200: true}

	ct := resp.Header.Get("Content-Type")
	if !strings.HasPrefix(ct, "application/json") {
		r.err = fmt.Errorf("content-type=%q", ct)
		return r
	}

	var list []json.RawMessage
	if err := json.NewDecoder(resp.Body).Decode(&list); err != nil {
		r.err = fmt.Errorf("decode: %w", err)
		return r
	}
	if len(list) != 5 {
		r.err = fmt.Errorf("len=%d, want 5", len(list))
		return r
	}
	r.jsonOK = true
	return r
}
```

> 注意这个版本里"HTTP 200"和"JSON 合格"分开记:`status200` 只代表状态码对,`jsonOK` 要解码成功且长度 == 5。这样汇总行 `status200=100 jsonOK=100` 才有意义——能区分"都是 200 但 body 不对"。

`flag` 的两个参数你已写对(`flag.IntVar(&num, "n", 100, ...)`、`flag.StringVar(&url, ...)`、`flag.Parse()`),不用改;`*num`/`*url` 或 `num`/`url` 传值都可。

---

## 4. `-race` 到底在检测什么

- `go run -race .` 让**服务端**带竞态检测器编译运行。如果有两个 goroutine 同时访问同一块内存、且至少一个是写、中间又没有任何同步,运行到那一步时 stderr 会打印醒目的 `WARNING: DATA RACE` 和两边的调用栈。
- **没有输出 = 这次执行到的路径上没有检测到竞争。** 它是动态检测:没跑到的分支它不知道;所以它是证据,不是数学证明。
- 为什么今天这个服务预计不会报:每个请求的 `findings`/`list` 都是 handler 里 `LoadFindings` **新读、新解码**出来的局部切片,goroutine 之间**没有共享可变数据**;`mux`(路由器)本身设计为可并发安全使用;handler 函数没有全局计数器之类的写入。**只读共享不算 race 的写。**
- 以后改成"启动时读一次放内存 → 多个请求共享 → POST 改这份数据",就有共享写入,必须加 `sync.Mutex`(或读多写少的 `sync.RWMutex`)——这是 Day3 的内容。
- `-race` 退出码可能是 66;只要看到 `WARNING: DATA RACE` 就算失败。测完 `Ctrl+C` 停服务。

---

## 5. G2 答题要用到的词(自己组织话,别抄)

- **数据竞争(data race)**:两个 goroutine 访问同一内存,至少一个是写,且没有同步。
- **为什么不用锁**:当前实现无可变共享状态——每个请求独立读文件、独立解码;只读共享不会竞争。`net/http` 为每个请求起一个 goroutine,handler 可被同时执行,但各自数据独立。
- **`-race` 没报的含义 / 局限**:动态检测,只覆盖跑到的路径和负载;它是证据不是证明。要靠"代码里没有共享写"来解释安全性。
- **POST 进来第一个补什么**:把 findings 从"每请求读文件"改成共享的内存切片后,读写都要过同一把锁(`sync.Mutex`;读多写少可 `sync.RWMutex`)。只给写加锁、读不加也照样 race。

---

## 6. `context.WithTimeout` 的 API 和生命周期

```go
func WithTimeout(parent Context, timeout time.Duration) (Context, CancelFunc)
```

```go
ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
defer cancel() // 永远要调,即使没超时
```

- 它返回**派生 ctx** 和 `cancel` 函数。50ms 到点后 Go 自动取消这个 ctx。
- `ctx.Done()` 返回一个 `<-chan struct{}`:**取消/超时那一刻它被 close**。所以 `<-ctx.Done()` 会解除阻塞。
- `ctx.Err()`:还没结束时是 `nil`;超时后是 `context.DeadlineExceeded`;被手动 `cancel()` 后是 `context.Canceled`。
- **`defer cancel()` 不能省**:即使提前拿到结果也要 cancel,释放定时器和子 ctx 资源;`go vet` 会提示丢失 cancel。
- `WithCancel` vs `WithTimeout`:`WithCancel` 只能你手动取消,没有时间限制;`WithTimeout` = 到点自动取消(内部相当于 `WithDeadline(now+timeout)`)。
- **ctx 不会"杀死"goroutine**。它只是一个信号;别人得自己监听 `<-ctx.Done()` 才会停。我们旧 `timeout` 练习用的是 `time.After` 自己等;`WithTimeout` 的好处是这个 ctx **可以传下去**:`http.NewRequestWithContext(ctx, ...)`、数据库查询都吃 ctx,它们的阻塞操作能一起中断。本次练习只要求主流程 select 监听它。

### 6.1 为什么 channel 要缓冲 1

```go
func waitData(ctx context.Context, d time.Duration) (string, error) {
	ch := make(chan string, 1) // 缓冲 1 是关键
	go func() {
		time.Sleep(d)
		ch <- "data"
	}()

	select {
	case v := <-ch:
		return v, nil
	case <-ctx.Done():
		return "", fmt.Errorf("wait data: %w", ctx.Err())
	}
}
```

超时发生、主流程走 `<-ctx.Done()` 返回后,那个 goroutine 还在睡。它睡完要执行 `ch <- "data"`:

- 若 `ch` 无缓冲、且已经没人再接收 → 这个 goroutine **永远卡在发送上**(goroutine 泄露)。
- 缓冲 1 → 它把值丢进缓冲区就结束了,没人收也没关系。

`time.Sleep` 不能被取消,所以这种演示里 worker 只是"晚点自己结束",不用太纠结;但缓冲 1 是必要写法。

### 6.2 两分支的时序与断言

```go
cases := []struct {
	op, timeout time.Duration
}{
	{200 * time.Millisecond, 50 * time.Millisecond},  // 操作比超时慢 → 必须超时
	{50 * time.Millisecond, 300 * time.Millisecond},  // 操作比超时快 → 必须拿到数据
}

for _, c := range cases {
	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	v, err := waitData(ctx, c.op)
	cancel() // 用完就调;也可以放进带 defer 的小函数里
	fmt.Printf("got=%q err=%v deadline=%v\n", v, err, errors.Is(err, context.DeadlineExceeded))
}
```

- 两档时间故意拉开(200 vs 50、50 vs 300),**不要用相等的时间去赌 select 选哪个分支**(两个分支同时就绪时是随机选)。
- 超时分支打印 `ctx.Err()` 是 `context deadline exceeded`;返回值 `err` 用 `fmt.Errorf("...: %w", ctx.Err())` 包过之后,`err.Error()` 里也包含这段话,但字符串比较不算数——要用 `errors.Is(err, context.DeadlineExceeded)` 判断身份。
- 预期输出类似:

```text
got="" err=wait data: context deadline exceeded deadline=true
got="data" err=<nil> deadline=false
```

### 6.3 `%w` 和 `errors.Is` 的关系

```go
return "", fmt.Errorf("wait data: %w", ctx.Err())
...
errors.Is(err, context.DeadlineExceeded) // true
```

- `%w` 把原错误**包进错误链**;`errors.Is` 沿着链找有没有等于 `context.DeadlineExceeded` 的错误。`err == context.DeadlineExceeded` 对包装后的 err 是 false。
- 写成 `%v` 就只是拼字符串,链断了,`errors.Is` 为 false。你 Go-CLI 里已经用过 `%w` + `errors.Is`,一个道理。
- 如果只是打印 `ctx.Err()` 本身,直接 `err == context.DeadlineExceeded` 也能用;统一养成 `errors.Is` 的习惯。

---

## 7. 常见错误对照(G1–G3)

| 现象 | 原因 / 改法 |
|---|---|
| goroutine 里 `log.Fatal` 后什么都没打印就退出了 | `log.Fatal` = `os.Exit(1)` 杀整个进程。错误放进 result 发回 main |
| 程序 `close(start)` 后立刻结束,没有输出 | main 没等 goroutine;用缓冲 result channel 收 n 次 |
| 程序卡死 / all goroutines are asleep - deadlock | 某个 goroutine 出错提前 return 没发送;或收的次数不对。保证每个都发一次、main 收 n 次 |
| `if _, ok := <-start; !ok` 看着别扭 | 直接 `<-start`;closed channel 的接收本来就立即返回 |
| 收到 404/500,但 `err == nil` | 正常,http.Get 只在传输失败时 err!=nil;自己查 `resp.StatusCode` |
| `resp` 是 nil 却读 `resp.StatusCode` panic | `err != nil` 时 resp 一般为 nil,必须先判 err |
| loadcheck 报 `missing go.sum entry` / 找不到包 | `json.RawMessage` 在标准库 encoding/json;别 import 父包的 main,别引入第三方库 |
| `-race` 没输出 | 正常!没输出=没检测到竞争;要看到 `WARNING: DATA RACE` 才算失败 |
| WithTimeout 那次没超时却返回了 nil error 的 ctx 状态 | `ctx.Err()` 在结束前是 nil;打印 `err` 和 `errors.Is(err, context.DeadlineExceeded)` 验证 |
| `errors.Is(err, context.DeadlineExceeded)` 是 false | 用了 `%v` 而不是 `%w`;或者判断的是 `ctx.Err()` 之外自造的 error |
| 超时后 goroutine 永远不退出 | 结果 channel 无缓冲;改缓冲为 1(本次演示) |
| go vet 报 `the cancel function is not used on all paths` | `WithTimeout` 后忘记 `defer cancel()` 或每条 return 前没调 |

---

## 8. 自测(能答出来就能开工)

1. `http.Get` 的两个返回值各是什么类型?什么情况下 `err != nil`?
2. 判断响应是否 200 OK,用 `resp.Status` 还是 `resp.StatusCode`?分别是什么类型?
3. 为什么 `err == nil` 时 `resp.StatusCode` 还可能是 500?
4. `resp.Header.Get("Content-Type")` 返回什么类型?为什么用 `strings.HasPrefix` 而不是 `==`?
5. `json.NewDecoder(resp.Body).Decode(&list)` 之后,`resp.Body` 还要做什么?
6. 为什么 must 在 goroutine 里避免 `log.Fatal`?
7. `close(start)` 之后,`<-start` 会发生什么?
8. `make(chan result, n)` 的 n 起什么作用?如果 main 少收一次会怎样?
9. `-race` 没输出能说明什么?为什么默认说"读到的是独立解码的 list,所以不需要锁"?
10. `ctx, cancel := context.WithTimeout(...)` 后为什么必须 `defer cancel()`?
11. `ctx.Err()` 超时后返回哪个 error?手动 cancel 后呢?
12. `%w` 和 `%v` 的区别?`errors.Is` 为什么需要它?

<details>
<summary>参考答案</summary>

1. `(*http.Response, error)`;`err != nil` 表示传输层没成功(无法连接、DNS 失败等),不代表 HTTP 状态码非 200。
2. 用 `resp.StatusCode`(int,和 `http.StatusOK` 比);`resp.Status` 是 "200 OK" 字符串,只适合日志。
3. HTTP 服务器正常返回了 400/404/500 也是成功收到响应,`http.Get` 只在请求本身失败时给非 nil err。
4. string;实际值可能带 `; charset=utf-8`,前缀匹配更稳,也说明不要求精确相等。
5. `resp.Body.Close()`(通常 `defer` 在 err 检查之后)。
6. 它调用 `os.Exit(1)` 立刻结束整个进程,其他 goroutine 来不及报告,汇总也打不出。
7. 被唤醒继续执行——接收已关闭 channel 立即返回零值(struct{}{}),所以不用变量、不检查 ok。
8. 缓冲 n 个结果,发送方即使 main 没开始收也不会阻塞;少收一次会漏掉一个结果,且 goroutine 可能在发送时被留下(如果计算总数也会错)。
9. 只在这次执行路径上没发现竞争,动态检测不等于证明;不需要锁是因为每个请求独立读文件解码、局部变量互不共享,且没有共享写,不是"读"本身有魔力。
10. 释放定时器和子 context 资源;没超时也要 cancel,否则泄露。
11. 超时:`context.DeadlineExceeded`;手动 cancel:`context.Canceled`。
12. `%w` 包装并保留错误链,`%v` 只拼字符串。`errors.Is` 沿链查找目标 sentinel,所以包装后的 `ctx.Err()` 也能被识别为 DeadlineExceeded。

</details>

---

## 9. 动手顺序

1. 对照 §3/§4 改你的 `code/findings-api/loadcheck/main.go`,把它写完;按 G1 的命令跑。
2. 写 `notes/findings-api/并发验收.md`(§5 有词可用)。
3. 写 `code/concurrency/withtimeout/main.go`(§6 有参考形状);从 `code/concurrency` 跑 `go run -race ./withtimeout`。
4. 三件做完 `gofmt -l .`、`go vet ./...` 过,`commit + push`,把 G1 的输出和 G3 的两行输出发我。
