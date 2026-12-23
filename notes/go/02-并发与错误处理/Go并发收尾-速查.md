# Go 并发收尾速查:WaitGroup · Mutex · 数据竞争 · select 超时 · context

> 适用:已经学过 goroutine、channel、select,但还没用过 `sync.WaitGroup`、`sync.Mutex`、`go run -race`、`context`。
> 配套练习:`今日.md` 里 12/18 的并发 C / D / E。
> 先记一句话:**channel 传数据/发通知;WaitGroup 等一组 goroutine 结束;Mutex 保护共享变量;context 统一发"取消/超时"信号。**

---

## 0. 先看全景:每个工具解决什么问题

| 你想干什么 | 用什么 | 在哪个练习 |
|---|---|---|
| 等 10 个 goroutine 都加完 1000 次,再打印结果 | `sync.WaitGroup` | C |
| 10 个 goroutine 同时改一个变量,不让它算错 | `sync.Mutex` | C |
| 发现"没加锁到底出了什么错" | `go run -race` | C 的对照实验 |
| 等"数据"和"超时"两个 channel,谁先来走谁 | `select` + `time.After` | D |
| 让一串 goroutine 收到统一的"停"信号,或到点自动取消 | `context.WithCancel` / `context.WithTimeout` | E |

你之前写的 `sum` 和 `pipeline` 已经会:**goroutine 是执行流,channel 用来传结果/通知结束。** 今天补的四样,都是接着 channel 往下用的。

---

## 1. `sync.WaitGroup`:等一组 goroutine 全干完

### 1.1 它是什么

一个**计数器**,不是 channel,也不传数据:

- `wg.Add(1)` → 计数器加 1(告诉它"多了一个任务")
- `wg.Done()` → 计数器减 1(一个任务干完了)
- `wg.Wait()` → 卡住当前 goroutine,直到计数器回到 0

可以把它想成:进门领号 + 干完交号 + 全部交完才放行。

### 1.2 最小可运行例子

```go
package main

import (
	"fmt"
	"sync"
)

func main() {
	var wg sync.WaitGroup

	for i := 1; i <= 3; i++ {
		wg.Add(1) // 必须在 go 之前 +1
		go func(id int) {
			defer wg.Done() // 干完 -1;defer 保证函数返回时一定执行
			fmt.Println("worker", id)
		}(i)
	}

	wg.Wait() // 等三个都 Done 才继续
	fmt.Println("all done")
}
```

一次运行可能输出:

```text
worker 1
worker 3
worker 2
all done
```

- `worker 1/2/3` 的先后**不保证**(goroutine 调度顺序不确定)。
- `all done` 一定最后 —— 因为 `wg.Wait()` 等计数器归零。

### 1.3 三条硬规则

1. **`wg.Add(1)` 要放在 `go` 之前。**
   不能写进 goroutine 里再 Add:如果 main 的 `Wait()` 先看到计数为 0,它就提前返回了。更推荐在启动循环里 `wg.Add(1)` 紧挨着 `go`。
2. **每个 Add 配一个 Done,且 Done 只调一次。**
   用 `defer wg.Done()` 最稳。Done 多了会 panic(`negative WaitGroup counter`),漏了会永远卡在 `Wait()`。
3. **WaitGroup 不要按值复制。**
   例子是在闭包里直接用同一个 `wg`。如果要写辅助函数,传 `*sync.WaitGroup`,不要传 `sync.WaitGroup`。

### 1.4 它不给你结果

`wg.Wait()` 只保证"都结束了",不返回任何值。要拿每个 goroutine 的结果,还是得用 channel:

- 你的 `sum` 程序用"从 channel 收 3 次"来等结果 —— 计数是写死的 3。
- 学了 WaitGroup 可以改得更通用:用 `wg.Wait()` 等所有 worker 发完,再 `close(c)`,main 用 `for range c` 收完所有结果。

```go
var wg sync.WaitGroup
for _, item := range geshu {
	wg.Add(1)
	go func(part []int) {
		defer wg.Done()
		getSum(part, c) // 和原来一样,把结果发进 c
	}(nums[start : start+item])
	start += item
}

go func() {
	wg.Wait() // 所有 worker 都把结果发完
	close(c)  // 才关闭 channel,range 才会结束
}()

total := 0
for v := range c {
	total += v
}
fmt.Println("total=", total)
```

注意:**先 Wait 完再 close**。还有发送者的时候 close channel 会 panic。

---

## 2. 数据竞争(data race)与 `go run -race`

### 2.1 `counter++` 不是一步

`counter++` 看起来是一行,CPU 实际要做好几步:

1. 读出 `counter` 的值
2. 加 1
3. 写回 `counter`

两个 goroutine 可能同时读到旧值 99,各自加 1 后都写回 100 —— 本来应该加两次变成 101,结果少了 1。这叫**丢失更新**,背后是**数据竞争**:两个 goroutine 并发访问同一块内存,其中至少有一个是写,而且没有同步措施。

### 2.2 一个会出错的程序

```go
package main

import (
	"fmt"
	"sync"
)

func main() {
	counter := 0
	var wg sync.WaitGroup

	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 1000; j++ {
				counter++ // 没有锁:10 个 goroutine 同时改它
			}
		}()
	}

	wg.Wait()
	fmt.Println("counter=", counter)
}
```

- 正确的答案应该是 `10000`。
- 实际可能是 `9732`、`9911`……也可能碰巧是 `10000`。
- **就算某次碰巧输出 10000,也不代表程序是对的**——出错取决于调度时机,下次跑可能就错。

### 2.3 用 `-race` 把问题抓出来

在项目目录(`code/concurrency`)跑:

```powershell
go run -race ./counter
```

如果程序有上面那种问题,会看到:

```text
==================
WARNING: DATA RACE
Read at 0x00c000114058 by goroutine 9:
  main.main.func1()
      .../counter/main.go:11 +0x99
Previous write at 0x00c000114058 by goroutine 8:
  main.main.func1()
      .../counter/main.go:11 +0xab
...
==================
```

它至少会告诉你:

- `DATA RACE` = "检测到数据竞争",**不是语法错误,编译能过**;
- `Read at` / `Previous write at` = 哪两个没有同步的访问撞上了;
- 下面的文件:行号 = 你代码里的位置;
- 命令退出码不为 0(程序可能继续跑完,但命令判失败)。

### 2.4 `-race` 不是万能的

- 它**只在运行时检测真正发生过的竞争**。没触发到的分支、没撞上的时机,可能不报。
- 所以:"`-race` 没报"只是没当场抓到,不等于设计上一定安全;该有的同步还得有。
- 它能检测 goroutine 之间的竞争,不负责业务逻辑错误。

### 2.5 怎么修

三条路,你现在学第一条就够:

1. 用 `sync.Mutex` 把"读-改-写"锁起来(下面 §3);
2. 干脆不用共享变量,改成用 channel 把结果发回 main 汇总(你 `sum` 的做法);
3. 简单计数可以用 `sync/atomic`(以后需要再看)。

---

## 3. `sync.Mutex`:同一时间只让一个 goroutine 进临界区

### 3.1 它是什么

`Mutex` = 互斥锁。用法:

```go
var mu sync.Mutex

mu.Lock()   // 拿到锁;别人这时 Lock 会卡住等待
counter++   // 临界区:同一时刻只有一个 goroutine 在这里
mu.Unlock() // 放锁
```

`counter++` 这一小段读-改-写必须是一个整体(原子),不能被别的 goroutine 插进来,所以它必须**完整地**在 Lock 和 Unlock 之间。

### 3.2 修复上面的计数器

```go
package main

import (
	"fmt"
	"sync"
)

func main() {
	var counter int
	var mu sync.Mutex
	var wg sync.WaitGroup

	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 1000; j++ {
				mu.Lock()
				counter++
				mu.Unlock()
			}
		}()
	}

	wg.Wait()
	fmt.Println("counter=", counter) // 稳定 10000
}
```

现在再跑:

```powershell
go run -race ./counter
```

应该稳定输出 `counter= 10000` 且没有 `DATA RACE`。

### 3.3 四个坑

| 坑 | 后果 / 说明 |
|---|---|
| 忘记 `Unlock()` | 其他 goroutine 永远卡在 `Lock()` → 整程序 `fatal error: all goroutines are asleep - deadlock!` |
| 在 `for` 循环里写 `defer mu.Unlock()` | `defer` 要到**函数返回时**才执行,循环里会一直不放锁。循环里用显式 `Unlock()`,或者把一次加锁包成一个短函数 |
| 同一 goroutine 连续 `Lock()` 两次 | Mutex 不可重入,自己把自己锁死 |
| 只锁写不锁读 | `counter` 的读取也要锁;读写是同一份共享变量 |

补充:

- `var mu sync.Mutex` 的零值就能直接用,不需要初始化。
- Mutex 也**不要复制**(和 WaitGroup 一样);要用就传指针或直接闭包捕获。
- 锁的粒度:只包住共享变量那几行,不要把 `fmt.Println`、整段循环都包住——包太大就变成单线程了。
- `Unlock()` 在没有加锁时调用会 panic(`unlock of unlocked mutex`)。

### 3.4 WaitGroup 和 Mutex 为什么总一起出现

- **WaitGroup 管"等"**:等所有 goroutine 结束;
- **Mutex 管"抢"**:多个 goroutine 抢着改同一个变量时别一起改坏。

练习 C 的 `counter` 正好两个都要:10 个 goroutine 改同一个 `counter`(用 Mutex),main 要等 10 个都改完再打印(用 WaitGroup)。

---

## 4. `select` + 超时:`time.After` 和 `got data` / `timeout`

### 4.1 `select` 在等"哪个 channel 先准备好"

你已经见过 `select` 的基本语法;重点只有一个:

> `select` 会**卡住等**,直到其中某一个 `case` 能执行;谁先准备好就走谁。多个同时准备好时随机挑一个。

```go
select {
case v := <-ch:   // ch 能收到值时
	// ...
case <-other:     // other 能收到值时
	// ...
}
```

注意:这里的 `ch` 可以读,也可以写(发送 `case ch <- v:`)。没有 `default` 时,一个都不能执行就会一直等。

### 4.2 用 `time.After` 给等待设上限

`time.After(100 * time.Millisecond)` 会**立刻返回一个 channel**,并在 100ms 后往这个 channel 里放一个时间值。把它放进 `select`,就变成"最多等 100ms":

```go
package main

import (
	"fmt"
	"time"
)

func main() {
	ch := make(chan string, 1) // 缓冲 1:慢 goroutine 后面发 "data" 不会卡住

	go func() {
		time.Sleep(300 * time.Millisecond) // 模拟一次慢 I/O
		ch <- "data"
	}()

	select {
	case v := <-ch:
		fmt.Println("got", v) // ← 输出 "got data"
	case <-time.After(100 * time.Millisecond):
		fmt.Println("timeout") // ← 输出 "timeout"
	}
}
```

这段跑起来会发生什么:

- goroutine 要睡 300ms 才把 `"data"` 放进 `ch`;
- `time.After(100ms)` 到 100ms 就准备好了,比 `ch` 早;
- `select` 走超时分支,打印 `timeout`,main 结束。

把 goroutine 里的 `300ms` 改成 `50ms` 再跑:

- 50ms 时 `ch` 就有数据了,比 100ms 早;
- `select` 走第一个分支,打印 `got data`。

**`got data` 和 `timeout` 不是 Go 的关键字**,只是例子里的 `fmt.Println` 打印的文字。你打印 `"ok"`/`"超时"` 都可以;重点是哪个 `case` 先就绪。

### 4.3 五个容易混的点

| 问题 | 答案 |
|---|---|
| 这里 `time.Sleep(300ms)` 不是在"等结果"吗? | 不是。它在 goroutine 里**模拟一个慢任务**("我要 300ms 才有数据")。main 等结果用的是 `select`,不是 Sleep。 |
| 为什么 `ch` 要用 `make(chan string, 1)`? | 等超时后 main 走了,goroutine 睡醒后还要 `ch <- "data"`。有 1 个缓冲它能放进去然后正常结束;无缓冲就会一直卡在发送上(程序退出时被强杀,但代码不干净)。 |
| 能在 `select` 里加 `default` 吗? | 加了就不等了:如果此刻没有 `case` 就绪,**不阻塞**直接走 `default`。这里故意不加,因为我们要等到 100ms。 |
| 两个 `case` 同时准备好了,选谁? | 随机选。所以不要依赖"谁优先";超时和成功几乎同时发生时两种结果都合理。 |
| 循环里每次 `time.After` 可以吗? | 可以但频繁时会积累计时器;循环里一般用 `time.NewTimer` 或在 `for` 里 `Reset`。现在先不展开。 |

### 4.4 和 `context.WithTimeout` 的关系

`time.After` 是最简单的"到点发一个信号"。下一节的 `context.WithTimeout` 是更强的版本:`ctx.Done()` 也是一个到点就关闭的 channel,可以放进同一个 `select`,还能把这个取消信号传给更多 goroutine。W3 写 HTTP 时主要用后者。

---

## 5. `context`:统一的"取消 / 超时"信号

### 5.1 没有它时怎么办

回忆练习 B:生产者干完了用 `close(jobs)` 告诉消费者"没数据了"。那如果 main 想让 worker **别再干活了**,怎么办?

- 办法一:自己建一个 `quit := make(chan struct{})`,worker 里用 `select` 监听 `<-quit`,main 想停就 `close(quit)` 或 `quit <- struct{}{}`。**能行**,但如果有 10 个 goroutine、还有 goroutine 又启动了子 goroutine,你就得自己管一堆 quit channel。
- 办法二:用标准库的 **`context`**。它就是一个标准的取消信号:

```go
ctx, cancel := context.WithCancel(context.Background())
// 想让它们停的时候:
cancel()
```

- `ctx.Done()` 返回一个 **channel**,取消时它会被关闭;
- 所有拿到这个 `ctx` 的 goroutine 都可以在 `select` 里等 `<-ctx.Done()`。

### 5.2 关键方法(先会这几个)

| 代码 | 意思 |
|---|---|
| `context.Background()` | 根上下文:永远不会取消、没有截止时间。main 里用它当起点 |
| `context.WithCancel(parent)` | 返回 `(ctx, cancel)`。调用 `cancel()` 会关闭 `ctx.Done()` |
| `ctx.Done()` | `<-chan struct{}`。**取消时被关闭**;"已取消"是一个**广播**:所有等它的 goroutine 都能收到 |
| `ctx.Err()` | 取消原因:`cancel()` 后是 `context.Canceled`;超时后是 `context.DeadlineExceeded`;没取消时是 `nil` |
| `context.WithTimeout(parent, d)` | 返回 `(ctx, cancel)`,到 d 时间自动取消;错误是 `context.DeadlineExceeded` |
| `context.WithDeadline(parent, t)` | 同上,指定绝对时间点 |

### 5.3 练习 E 的完整流程

```go
package main

import (
	"context"
	"fmt"
)

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel() // 就算这里没用上,也要 defer;确保资源被释放

	nums := make(chan int)
	done := make(chan struct{})

	go func() {
		defer close(done) // worker 退出时通知 main
		for i := 1; ; i++ {
			select {
			case nums <- i: // 成功把数字交给 main
			case <-ctx.Done(): // 收到"停"的信号
				fmt.Println("worker stop:", ctx.Err())
				return // ← 必须自己 return,否则 goroutine 不会停
			}
		}
	}()

	for i := 0; i < 3; i++ {
		fmt.Println(<-nums) // 收 3 个数字
	}
	cancel() // 通知 worker 取消
	<-done   // 等 worker 真的退出(不要 Sleep)
}
```

输出:

```text
1
2
3
worker stop: context canceled
```

一步步看:

1. `context.Background()` 是无取消的根;`WithCancel` 基于它生成一个可取消的 `ctx` 和一个 `cancel` 函数。
2. worker 的 `select` 有两个分支:能发送 `nums <- i` 就发;或 `ctx.Done()` 被关闭就走取消分支。
3. main 收到 3 个数字后调用 `cancel()` → `ctx.Done()` 被关闭 → worker 的 `select` 能走取消分支 → 打印 `worker stop: context canceled` 并 `return`。
4. worker 的 `defer close(done)` 执行;main 的 `<-done` 解除阻塞,程序干净结束。

> `context canceled` 就是 `ctx.Err()` 的字符串(`context.Canceled` 的 Error())。它是标准库给的,不是你代码里的关键字。

### 5.4 `cancel()` 不会"杀死" goroutine

这是最大的误解:

- `cancel()` 只是把 `ctx.Done()` 这个 channel 关闭。
- 如果 worker **不检查** `ctx.Done()`、不 `return`,它照样继续跑。
- `context` 是"通知取消",不是 `kill -9`。所以取消分支里一定要自己 `return`(或 break 出循环)。
- 对外部阻塞调用(Fetch、HTTP 请求、数据库查询),要把 `ctx` 传进去,那些库内部会帮你监听。

### 5.5 用 `context.WithTimeout` 做超时

把 §4.2 的 `time.After` 换成带超时的 ctx,效果类似而且能传下去:

```go
ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
defer cancel() // 即使没到时间就结束,也要 cancel,否则计时器资源泄漏

ch := make(chan string, 1)
go func() {
	time.Sleep(300 * time.Millisecond)
	ch <- "data"
}()

select {
case v := <-ch:
	fmt.Println("got", v)
case <-ctx.Done():
	fmt.Println("timeout:", ctx.Err()) // timeout: context deadline exceeded
}
```

- `WithTimeout` 到时**自动**取消,效果就是 `ctx.Done()` 被关闭;
- 手动 `cancel()` → `Err()` 是 `context canceled`;
- 到点自动取消 → `Err()` 是 `context deadline exceeded`;
- 不管哪种情况,都要 `defer cancel()`(手动取消能早点释放计时器);
- **父 ctx 取消,从它派生出来的子 ctx 也一起取消**。

### 5.6 context 的五条使用习惯

1. **`ctx` 当作函数的第一个参数传**:`func doWork(ctx context.Context, ...) error`。
2. **不要把 ctx 存进 struct**(标准库约定;它是随一次调用走的,不是长期状态)。
3. **谁创建 `WithCancel`/`WithTimeout`,谁就 `defer cancel()`**。`go vet` 会提醒忘了 cancel。
4. **不要传 nil context**:没有就用 `context.Background()` 或 `context.TODO()`。
5. **别拿 `context.Value` 当参数传递用**:它只给"请求级元数据"(比如 request id);你现在先不用它。

### 5.7 什么时候用 context

- 一个操作要有**超时**:`WithTimeout`;
- 用户/上级**取消**了操作:HTTP 客户端断开、按了取消按钮;
- 一个请求会启动多个下游 goroutine,要**统一取消**;
- W3 写 HTTP 时:`r.Context()` 就是服务端请求的 ctx(客户端断开会取消),给下游调用用 `context.WithTimeout`。现在先把机制写通,到时候认脸。

---

## 6. 现在回头做练习 C / D / E

| 练习 | 先看 | 验收 |
|---|---|---|
| C:`counter/main.go` | §1 WaitGroup、§2 数据竞争、§3 Mutex | `go run -race ./counter` → `counter= 10000`、无 `DATA RACE`;去掉锁再跑一次应看到 `WARNING: DATA RACE`(然后恢复锁) |
| D:`timeout/main.go` | §4 select + time.After | 慢发送 300ms → `timeout`;改发送 50ms → `got data` |
| E:`ctx/main.go` | §4 + §5 context | `go run ./ctx` → `1 2 3 worker stop: context canceled`,且 main 用 `<-done` 等 worker 退出 |

**对照实验的预期:** 去掉锁时程序可能仍然打印 `10000`,但只要 `-race` 报 `DATA RACE` 就说明有竞争 —— 不能拿"这次结果对"当通过。

### 你看到的几个陌生输出是什么

| 你看到的 | 它是什么 |
|---|---|
| `got data` | 只是例子里 `fmt.Println("got", v)` 打印的文字;`v` 是 `"data"`。换成打印 `"收到"` 也一样 |
| `WARNING: DATA RACE` | `go run -race` 的检测报告:两个 goroutine 在没同步的情况下读写了同一块内存 |
| `context canceled` | 调用了 `cancel()` 后,`ctx.Err()` 的文本(`context.Canceled`) |
| `context deadline exceeded` | `WithTimeout` 到点后,`ctx.Err()` 的文本(`context.DeadlineExceeded`) |

---

## 7. 自测:能回答才算过

1. `wg.Add(1)` 为什么不能写在 goroutine 里面?
2. `wg.Wait()` 能拿到 goroutine 的结果吗?
3. 为什么 10 个 goroutine 各 `counter++` 1000 次可能得到 9998?
4. 某次没加锁跑出了 10000,能说明程序安全吗?`-race` 没报呢?
5. `mu.Lock()` 后忘写 `Unlock()` 会怎样?为什么循环里不能随手写 `defer mu.Unlock()`?
6. `select` 里加 `default` 和没加有什么区别?超时练习为什么不能加?
7. `cancel()` 之后,一个没在监听 `ctx.Done()` 的 goroutine 会自动停吗?
8. `context.WithTimeout` 到点后自动发生了什么?`ctx.Err()` 是什么字符串?
9. `close(ch)` 和 `cancel()` 都可以用来通知,区别是什么?

<details>
<summary>参考答案</summary>

1. main 的 `Wait()` 可能先看到计数 0 直接返回;应该 `wg.Add(1)` 在 `go` 之前。
2. 不能。WaitGroup 只负责等;结果要用 channel 或加锁的共享变量传回。
3. `counter++` 是"读-加-写"三步,多个 goroutine 可能读到同一个旧值,产生丢失更新。
4. 不能。10000 可能是碰巧;`-race` 只检测实际发生的竞争,没报不等于设计安全。
5. 其他 goroutine 永远等锁,程序卡死(deadlock panic)。循环里的 `defer` 是等函数返回才执行,会一直不放锁。
6. 加 `default` 后没有 case 就绪时立刻走 default,不等待。超时练习需要等 100ms,所以不能加。
7. 不会。`cancel()` 只关闭 `ctx.Done()`;goroutine 必须检查它并主动 `return`。
8. 它的 `ctx.Done()` 会被关闭,自动呈取消状态;`ctx.Err()` 是 `context deadline exceeded`。
9. `close(ch)` 是"不会再有值发进来了"(发送方关闭,给接收方 range);`cancel()` 是 context 的取消广播,所有监听 `ctx.Done()` 的地方都收到,而且能向下传播。

</details>

---

## 8. 去哪看(按顺序,别通读长教程)

- Go by Example:WaitGroups — https://gobyexample.com/waitgroups
- Go by Example:Mutexes — https://gobyexample.com/mutexes
- Go by Example:Select — https://gobyexample.com/select
- Go by Example:Timeouts — https://gobyexample.com/timeouts
- Go by Example:Context — https://gobyexample.com/context
- Go 官方 `sync` 文档 — https://pkg.go.dev/sync
- Go 官方 `context` 文档 — https://pkg.go.dev/context
- Go 官方数据竞争检测器说明 — https://go.dev/doc/articles/race_detector
