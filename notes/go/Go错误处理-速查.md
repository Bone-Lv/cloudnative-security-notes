# Go 错误处理 速查(30 分钟)

> 适用:阶段 0 Go 第一周。目标:能写出 `if err != nil`,并且**不吞错**。
> 你有 Java 底子,先把差异钉死:**Go 没有 try/catch,错误是返回值。**

## 一、和 Java 对着看

| Java | Go |
|---|---|
| `try { ... } catch (e)` | `v, err := f(); if err != nil { ... }` |
| `throw` | `return err` |
| 方法签名里的 `throws` | 最后一个返回值是 `error` |
| `finally` | `defer` |
| `@Override` / 异常体系 | `error` 是接口,唯一方法 `Error() string` |

**一句话:错误是值,不是控制流。谁调用谁检查。**

## 二、标准模板(打开文件)

```go
f, err := os.Open("findings.json")
if err != nil {
    fmt.Fprintf(os.Stderr, "打开 findings.json 失败: %v\n", err)
    os.Exit(1)
}
defer f.Close()
```

**三个位置都不能省:**保留 `f`、检查 `err`、`defer Close`。
`f, _ := os.Open(...)` 是这周要改掉的头号错误:文件不在时,错误会拖到下一行才炸,报错信息还看不懂。

## 三、四条规则

1. **紧跟着调用写检查**。`v, err := f()` 下一行就是 `if err != nil`,中间别插别的。
2. **不要用 `_` 吞错**。要么就地处理(打印 + 退出 / 重试),要么 `return err` 往上传。
3. **`error` 往上传时补上下文**:
   ```go
   return nil, fmt.Errorf("解析 %s: %w", path, err)
   ```
   `%w` 保留原因链,`%v` 只是拼字符串(会断链)。
   
   | 占位符          | 效果                         | 能否追溯原始错误        |
   | --------------- | ---------------------------- | ----------------------- |
   | **`%w`**        | 包装错误，形成错误链         | ✅ 可以用 `errors.Is/As` |
   | **`%v` / `%s`** | 仅拼接字符串，**切断错误链** | ❌ 无法追溯              |
4. **错误信息要能定位问题**:`"打开 findings.json 失败: open findings.json: no such file or directory"` 比 `"出错了"` 有用一万倍。

## 四、自己写会失败的函数

```go
func loadFindings(path string) ([]finding, error) {
    data, err := os.ReadFile(path)
    if err != nil {
        return nil, err
    }
    var findings []finding
    if err := json.Unmarshal(data, &findings); err != nil {
        return nil, fmt.Errorf("解析 %s: %w", path, err)
    }
    return findings, nil
}
```

约定:**`(结果, error)` 双返回,成功时 error 是 nil**。`main` 里统一打印并退出。

## 五、panic 不是错误处理

| 情况 | 用什么 |
|---|---|
| 用户输入错 / 文件不存在 / JSON 格式不对 | **`error` + 打印 + `os.Exit(1)`** |
| 程序自己写错了(不该发生) | `panic`(还会打印堆栈) |
| 想让 panic 变成错误 | 只在最外层用 `recover`;CLI 里一般不需要 |

**`panic(err)` 会把一整屏堆栈甩给用户**,而且退出码是 2 不是 1。本工具里要换掉它。

### [什么时候用panic](#什么时候用panic)



## 六、常见坑

| 坑 | 现象 | 改法 |
|---|---|---|
| `f, _ := os.Open(...)` | 文件不存在时后面才崩 | 检查 `err` |
| `defer` 之后又 `os.Exit` | defer 不执行(文件不 Close) | CLI 退出时 OS 会回收,知道即可;严格做法:把逻辑抽成 `run() error`,`main` 里统一处理 |
| `if err.Error() == "..."` | 字符串比较脆 | 用 `errors.Is` / `errors.As` 或自定义错误 |
| 在循环里 `defer` | 函数结束才关,句柄堆积 | 循环内别 defer,或包一层函数 |

## 七、包装与判断(今天不看,用到再来)

```go
if errors.Is(err, os.ErrNotExist) { /* 文件不存在 */ }

var pathErr *fs.PathError
if errors.As(err, &pathErr) { /* 路径类错误 */ }
```

## 八、去哪看

- Go by Example: Errors — https://gobyexample.com/errors
- Go 博客:Error Handling and Go — https://go.dev/blog/error-handling-and-go
- 标准库 errors 包 — https://pkg.go.dev/errors

> 只看第 1、2 节就够修今天的两处问题,别把 30 分钟的速查当 3 小时教程。

# 什么时候用panic

**一句话总结：“程序自己写错了”指的是代码逻辑存在Bug或违反了程序运行的基本假设（如数组越界、空指针、走到了理论上不可能执行的分支），属于程序员需要修复的代码缺陷，而不是外部运行环境导致的意外。**

------

### 一、核心区别：Bug（程序错误） vs 意外（运行时错误）

在 Go 语言中，判断一个错误是该用 `panic` 还是返回 `error`，核心标准就是看它是“程序员的 Bug”还是“运行时的意外”：

| 错误类型           | 本质                           | 处理方式                 | 例子                               |
| ------------------ | ------------------------------ | ------------------------ | ---------------------------------- |
| **程序自己写错了** | 代码逻辑 Bug、违反了基本假设   | `panic`（直接崩溃）      | 数组越界、空指针、不可能发生的分支 |
| **运行时的意外**   | 外部环境问题、可预见的业务错误 | 返回 `error`（优雅处理） | 文件不存在、网络超时、用户输入错误 |

**“程序自己写错了”意味着：这个错误一旦发生，说明代码本身有缺陷，程序已经处于不可预测的状态，继续运行没有意义，必须立即崩溃并暴露问题。**

------

### 二、“程序自己写错了”的三种典型场景

#### 1. 运行时自动触发的 Bug

这类错误由 Go 运行时自动检测并触发 `panic`，说明代码存在明显缺陷：

```go
// 切片越界
s := []int{1, 2, 3}
fmt.Println(s[10])  // panic: runtime error: index out of range

// 空指针解引用
var p *int
fmt.Println(*p)  // panic: runtime error: invalid memory address

// 类型断言失败
var i interface{} = "hello"
n := i.(int)  // panic: interface conversion
```

**这些错误无法通过返回 `error` 处理**，因为程序已经处于非法状态，必须立即停止。

#### 2. 逻辑上不可能到达的分支

当程序走到了理论上不应该执行的代码路径，说明逻辑有 Bug：

```go
switch suit {
case "Spades", "Hearts", "Diamonds", "Clubs":
    // 正常处理
default:
    // 理论上不可能走到这里，走到了说明代码写错了
    panic(fmt.Sprintf("invalid suit %q", suit))
}
```

**这里用 `panic` 是一种“断言”**：如果这个分支被执行，说明程序逻辑有漏洞，需要立即修复。

#### 3. 程序启动时的致命错误

程序启动时如果关键依赖缺失，无法提供服务，应该直接崩溃：

```go
func init() {
    if os.Getenv("DATABASE_URL") == "" {
        panic("DATABASE_URL not set")  // 配置缺失，无法启动
    }
}
```

**这类错误属于“程序自己没配置好”**，继续运行没有意义，不如早死早重启。

------

### 三、为什么“程序自己写错了”要 `panic` 而不是返回 `error`？

#### 1. 继续运行没有意义

如果程序已经处于非法状态（比如空指针、数组越界），继续执行可能导致数据损坏或更严重的错误。`panic` 让程序立即崩溃，避免问题扩大。

#### 2. 堆栈信息帮助定位 Bug

`panic` 会打印完整的调用堆栈，帮助开发者快速定位问题代码：

```
panic: runtime error: index out of range [10] with length 3

goroutine 1 [running]:
main.main()
    /path/to/main.go:10 +0x47
```

**堆栈信息直接指出哪一行代码触发了错误**，这是修复 Bug 的关键线索。

#### 3. 区分“可恢复”和“不可恢复”

- **可恢复的错误**（如文件不存在）：返回 `error`，让调用方决定如何处理（重试、降级、提示用户）。
- **不可恢复的错误**（如程序 Bug）：`panic`，让程序崩溃，由运维或容器自动重启。

------

### 四、实际开发中的判断标准

**问自己一个问题：这个错误是“代码写错了”还是“外部环境导致的”？**

| 场景                  | 判断         | 处理方式               |
| --------------------- | ------------ | ---------------------- |
| 用户输入了非法字符    | 外部环境问题 | 返回 `error`           |
| 网络请求超时          | 外部环境问题 | 返回 `error`（可重试） |
| 文件不存在            | 外部环境问题 | 返回 `error`           |
| 切片索引越界          | 代码 Bug     | `panic`（自动触发）    |
| 空指针解引用          | 代码 Bug     | `panic`（自动触发）    |
| 走到了 `default` 分支 | 逻辑 Bug     | 手动 `panic`           |
| 启动时配置缺失        | 部署 Bug     | 手动 `panic`           |

**简单记忆**：

- **能预见的、外部导致的错误** → 返回 `error`
- **不该发生的、代码本身的 Bug** → `panic`

------

### 五、一句话记忆法

> **“程序自己写错了” = 代码有 Bug（越界、空指针、逻辑漏洞），属于程序员必须修复的问题，用 `panic` 让程序立即崩溃并打印堆栈，方便定位；而“运行时的意外”（文件不存在、网络超时）是外部环境问题，用 `error` 返回让调用方处理。**

------

需要我讲讲 `recover` 机制吗？它可以在 `defer` 中捕获 `panic`，防止一个请求的崩溃导致整个服务挂掉，常用于 HTTP 中间件。

# 错误抛出处理方式

**一句话总结：这行笔记讲的是——在 `defer` 之后调用 `os.Exit()`，会导致 `defer` 语句不执行（比如文件不会被关闭），因为 `os.Exit` 是"立即终止进程"，不给 `defer` 任何执行机会。**

------

## 一、核心问题：`os.Exit` 跳过所有 `defer`

```go
func main() {
    f, _ := os.Open("data.json")
    defer f.Close()      // ← 这行不会执行！

    os.Exit(1)           // ← 立即退出，defer 被跳过
}
```

**结果**：文件句柄没有被关闭。

### 为什么？

`os.Exit(code)` 的行为是：

1. **立即终止当前进程**
2. **不运行任何 `defer` 函数**
3. **不执行 `main` 函数的返回**

**对比 `return`**：

```go
func main() {
    f, _ := os.Open("data.json")
    defer f.Close()      // ← 这行会执行！

    return               // ← 正常返回，defer 会执行
}
```

------

## 二、表格逐列解读

| 列          | 内容                                                         | 含义                                   |
| ----------- | ------------------------------------------------------------ | -------------------------------------- |
| **第 1 列** | `defer` 之后又 `os.Exit`                                     | 问题场景：写了 defer，但又用了 os.Exit |
| **第 2 列** | `defer` 不执行（文件不 Close）                               | 后果：资源没释放                       |
| **第 3 列** | CLI 退出时 OS 会回收，知道即可；严格做法：把逻辑抽成 `run() error`，`main` 里统一处理 | 解决方案                               |

------

## 三、第 3 列的两层含义

### 第一层："OS 会回收，知道即可"

**对于小型 CLI 工具**，其实问题不大：

```go
func main() {
    f, _ := os.Open("data.json")
    defer f.Close()

    // ... 处理文件 ...

    if err != nil {
        os.Exit(1)   // defer 没执行，但进程退出了
    }
}
```

**原因**：进程终止时，**操作系统会自动回收该进程的所有资源**，包括：

- 文件句柄
- 内存
- 网络连接

所以文件"没 Close"在进程退出后**不会造成实际泄漏**。

**这就是笔记里说"知道即可"的意思**——对于短命的 CLI 程序，这个问题影响不大。

### 第二层："严格做法：把逻辑抽成 `run() error`"

**但这是不规范的写法**，正确做法是**让 `main` 只做两件事：调用 `run()`、根据返回值决定退出码**。

------

## 四、标准模式：`run() error` 模式

### 推荐写法

```go
package main

import (
    "fmt"
    "os"
)

func main() {
    // main 函数只负责：调用 run，处理退出码
    if err := run(); err != nil {
        fmt.Fprintln(os.Stderr, "错误:", err)
        os.Exit(1)   // ← 这里的 os.Exit 是安全的，因为 run 已经返回了
    }
}

func run() error {
    f, err := os.Open("data.json")
    if err != nil {
        return fmt.Errorf("打开文件失败: %w", err)
    }
    defer f.Close()   // ← 这个 defer 一定会执行！因为 run 是正常 return 的

    // ... 处理文件 ...
    if someErr != nil {
        return fmt.Errorf("处理失败: %w", someErr)  // ← 返回错误，defer 执行
    }

    return nil
}
```

### 执行流程

```
main()
  ↓
run() 被调用
  ↓
run() 内部出错 → return err
  ↓
run() 的 defer f.Close() 执行 ✅
  ↓
返回到 main
  ↓
main 检查 err != nil
  ↓
os.Exit(1)   ← 此时 run 已经返回，所有 defer 都执行完了
```

**关键**：`os.Exit` 只在 `main` 里调用，且是在 `run()` **返回之后**，此时 `run` 的所有 `defer` 都已经执行完毕。

------

## 五、为什么这个模式好？

### 1. `defer` 一定能执行

```go
func run() error {
    f, _ := os.Open("data.json")
    defer f.Close()   // ✅ 无论怎么 return，都会执行

    return nil
}
```

**因为 `run` 是用 `return` 退出的，不是 `os.Exit`**。

### 2. 错误处理集中

```go
func main() {
    if err := run(); err != nil {
        fmt.Fprintln(os.Stderr, "错误:", err)
        os.Exit(1)
    }
}
```

**所有错误都在一处打印**，不用在每个地方写 `fmt.Println` + `os.Exit`。

### 3. 便于测试

```go
func TestRun(t *testing.T) {
    err := run()   // 可以直接调用 run 测试
    if err != nil {
        t.Error(err)
    }
}
```

**如果逻辑都写在 `main` 里，就没法测试了**（`main` 没有返回值，且会 `os.Exit`）。

### 4. 退出码可控

```go
func main() {
    if err := run(); err != nil {
        fmt.Fprintln(os.Stderr, "错误:", err)
        
        // 可以根据错误类型返回不同退出码
        var exitErr *ExitError
        if errors.As(err, &exitErr) {
            os.Exit(exitErr.Code)
        }
        os.Exit(1)
    }
}
```

------

## 六、反面例子：到处 `os.Exit`

```go
func main() {
    f, err := os.Open("data.json")
    if err != nil {
        fmt.Println("打开失败:", err)
        os.Exit(1)   // ❌ 如果有 defer，这里会跳过
    }
    defer f.Close()

    data, err := io.ReadAll(f)
    if err != nil {
        fmt.Println("读取失败:", err)
        os.Exit(1)   // ❌ 同样跳过 defer
    }

    // ... 更多逻辑，更多 os.Exit ...
}
```

**问题**：

- 每处错误都要写打印 + 退出，代码重复
- `defer` 被跳过，资源没释放（虽然 OS 会回收，但不规范）
- 无法测试

------

## 七、`os.Exit` vs `return` vs `log.Fatal`

| 方式           | 执行 `defer`                 | 打印堆栈 | 退出码              |
| -------------- | ---------------------------- | -------- | ------------------- |
| `return`       | ✅ 执行                       | ❌        | 0（或命名返回值）   |
| `os.Exit(n)`   | ❌ **跳过**                   | ❌        | n                   |
| `log.Fatal(v)` | ❌ **跳过**                   | ❌        | 1                   |
| `panic`        | ✅ 执行（defer 中可 recover） | ✅ 打印   | 2（如果没 recover） |

**注意 `log.Fatal` 内部就是 `os.Exit(1)`**：

```go
func Fatal(v ...any) {
    Output(2, fmt.Sprint(v...))
    os.Exit(1)   // ← 同样跳过 defer
}
```

------

## 八、完整示例

```go
package main

import (
    "encoding/json"
    "fmt"
    "os"
)

type Finding struct {
    Severity string `json:"severity"`
    Host     string `json:"host"`
}

func main() {
    if err := run(); err != nil {
        fmt.Fprintln(os.Stderr, "错误:", err)
        os.Exit(1)
    }
}

func run() error {
    // 打开文件
    f, err := os.Open("findings.json")
    if err != nil {
        return fmt.Errorf("打开 findings.json: %w", err)
    }
    defer f.Close()   // ✅ 一定会执行

    // 解析 JSON
    var findings []Finding
    if err := json.NewDecoder(f).Decode(&findings); err != nil {
        return fmt.Errorf("解析 JSON: %w", err)
    }

    // 统计
    severityCount := make(map[string]int)
    for _, finding := range findings {
        if finding.Severity == "" {
            continue
        }
        severityCount[finding.Severity]++
    }

    // 输出
    for severity, count := range severityCount {
        fmt.Printf("%s\t%d\n", severity, count)
    }

    return nil
}
```

**这个结构的好处**：

1. `defer f.Close()` 一定执行
2. 错误信息带上下文（`打开 findings.json: ...`）
3. `main` 函数简洁，只负责退出码
4. `run()` 可以被测试

------

## 九、一句话记忆法

> **`os.Exit` 会跳过所有 `defer`，所以不要在业务逻辑里到处调用它；标准做法是把逻辑抽成 `run() error`，`main` 里只调用 `run()` 并根据返回值 `os.Exit`，这样 `defer` 一定能执行。**

------

需要我讲讲 `signal.Notify` 吗？它可以捕获 Ctrl+C 等信号，实现优雅退出（比如关闭数据库连接、保存状态后再退出），比直接 `os.Exit` 更完善。

# 错误比对和defer的使用

**一句话总结：这两条是 Go 语言开发中极易踩坑的“反模式”警告，分别指出了“用字符串比对错误会导致代码脆弱”以及“在循环中滥用 defer 会导致资源耗尽”的问题，并给出了使用 `errors.Is/As` 和“提取匿名函数”的标准化解决方案。**

------

### 一、`if err.Error() == "..."` 字符串比较脆

#### 1. 为什么“脆”（Fragile）？

用字符串比对错误，就像是用“长得像不像”来判断身份，极易因微小的变动而失效：

- **包装错误失效**：如果底层错误被 `fmt.Errorf("context: %w", err)` 包装过，`err.Error()` 会变成 `"context: 原始错误"`，直接比对就会失败。
- **文案变动失效**：一旦重构修改了错误提示（比如加了个句号、改了个词），或者涉及多语言本地化，所有依赖该字符串的判断逻辑全部崩溃。
- **丢失上下文**：字符串里只有描述，没有结构化数据，你无法提取出“是哪个 ID 出错了”或“具体的错误码是多少”。

#### 2. 标准做法：`errors.Is` / `errors.As` / 自定义错误

- **`errors.Is`（判断身份）**：穿透错误链，判断错误是不是某个“哨兵错误”（如 `fs.ErrNotExist`），不受包装影响。
- **`errors.As`（提取数据）**：穿透错误链，把错误转换成自定义类型，从而提取出里面的结构化字段（如具体的文件路径、错误码）。

**代码对比**：

```go
// ❌ 脆弱写法
if err != nil && err.Error() == "file not found" { ... }

// ✅ 健壮写法：用 errors.Is 判断身份
if errors.Is(err, fs.ErrNotExist) { ... }

// ✅ 健壮写法：用 errors.As 提取自定义错误里的数据
var pathErr *fs.PathError
if errors.As(err, &pathErr) {
    fmt.Println("出错的文件是:", pathErr.Path) // 提取出具体路径
}
```

------

### 二、在循环里 `defer`：句柄堆积

#### 1. 为什么会“句柄堆积”？

在 Go 语言中，`defer` 的执行时机是**“当前函数返回时”**，而不是**“当前循环迭代结束时”**。 如果你在 `for` 循环里打开文件并立刻 `defer f.Close()`，这些关闭动作会被全部压栈，直到整个外层函数跑完才会统一执行。如果循环了 10000 次，就会同时打开 10000 个文件句柄，极易触发操作系统的 `too many open files` 错误，导致程序崩溃。

#### 2. 标准做法：包一层函数

为了让 `defer` 在每次循环结束时立刻执行，最稳妥的办法是把循环体里的逻辑**抽离成一个匿名函数（或独立函数）**。这样，`defer` 绑定的就是这个小函数的生命周期，每次循环结束，小函数返回，`defer` 立刻执行，文件句柄立刻释放。

**代码对比**：

```go
// ❌ 危险写法：句柄堆积
func processFiles(paths []string) {
    for _, path := range paths {
        f, _ := os.Open(path)
        defer f.Close() // 堆积到 processFiles 结束才执行！
        // ... 处理文件 ...
    }
}

// ✅ 安全写法：包一层匿名函数
func processFilesSafe(paths []string) {
    for _, path := range paths {
        // 每次循环调用一个匿名函数，形成独立的作用域
        func() {
            f, err := os.Open(path)
            if err != nil { return }
            defer f.Close() // 绑定到匿名函数，本次循环结束立刻 Close！
            
            // ... 处理文件 ...
        }() // 注意这里的括号，表示立即调用
    }
}
```

------

### 三、总结与记忆口诀

| 错误写法                     | 后果                                   | 正确做法                                            |
| ---------------------------- | -------------------------------------- | --------------------------------------------------- |
| `err.Error() == "..."`       | 错误被包装或文案微调后，判断逻辑失效   | `errors.Is` (判等) / `errors.As` (提取)             |
| 循环里直接 `defer f.Close()` | 函数不返回，句柄一直堆积，耗尽系统资源 | 循环体内包一层匿名函数，让 `defer` 随函数返回而执行 |

> **记忆口诀**： **比对错误用 `Is/As`，别拿字符串硬碰硬；** **循环里面用 `defer`，包层函数才安心。**

------

需要我为你整理一份Go语言常见错误处理与defer用法的代码示例清单吗？

# Error.Is和Error.As

**一句话总结：`errors.Is` 用于判断错误链中是否包含某个“特定的错误值”（比如是不是文件不存在），而 `errors.As` 用于判断错误链中是否包含某个“特定的错误类型”（比如是不是网络超时），并把具体的错误对象提取出来以便读取详细信息。**

在 Go 语言中，错误经常会被层层包装（比如用 `fmt.Errorf("...: %w", err)`），导致直接比较 `err == target` 会失效。`errors.Is` 和 `errors.As` 就像是“X光机”，能穿透这些包装，找到最底层的真实错误。

------

### 一、`errors.Is`：判断“是不是”某个错误值

**核心作用**：判断错误链中是否包含某个**预定义的、特定的错误变量**（哨兵错误）。

**典型场景**：判断文件是否存在、数据库是否连接失败等。

```go
package main

import (
	"errors"
	"fmt"
	"os"
)

func main() {
	// 尝试打开一个不存在的文件
	_, err := os.Open("不存在的文件.txt")
	
	// 错误被包装了，直接比较会失败
	// if err == os.ErrNotExist { ... } // ❌ 错误做法

	// ✅ 正确做法：用 errors.Is 穿透包装
	if errors.Is(err, os.ErrNotExist) {
		fmt.Println("文件不存在，需要创建")
	} else if err != nil {
		fmt.Println("其他错误:", err)
	}
}
```

**为什么需要它？** 因为 `os.Open` 返回的错误可能被包装成了 `*fs.PathError`，直接比较 `err == os.ErrNotExist` 会返回 `false`。`errors.Is` 会自动沿着错误链往里找，只要链条里的某一层匹配就返回 `true`。

------

### 二、`errors.As`：提取“某种类型”的错误

**核心作用**：判断错误链中是否包含某个**特定的错误类型**，如果包含，就把那个错误对象**提取出来**，以便读取它的字段。

**典型场景**：提取 DNS 错误中的域名、提取 JSON 解析错误中的具体位置。

```go
package main

import (
	"errors"
	"fmt"
	"net"
)

func main() {
	// 尝试连接一个不存在的地址
	_, err := net.Dial("tcp", "不存在的地址:80")
	
	if err != nil {
		// ✅ 正确做法：用 errors.As 提取具体类型
		var dnsErr *net.DNSError
		if errors.As(err, &dnsErr) {
			// 提取成功，可以读取 dnsErr 的字段
			fmt.Println("DNS 解析失败:", dnsErr.Name)
			fmt.Println("服务器:", dnsErr.Server)
		} else {
			fmt.Println("其他网络错误:", err)
		}
	}
}
```

**为什么需要它？** 因为 `net.Dial` 返回的错误类型是 `*net.DNSError`，里面包含了域名、服务器等详细信息。用 `errors.As` 可以把这个具体的错误对象取出来，而不是只能打印一个字符串。

------

### 三、为什么 `errors.As` 要传 `&target`？

这是初学者最容易困惑的地方。

**原因**：`errors.As` 需要把找到的错误对象**写入**到你提供的变量里。为了修改这个变量，它需要变量的**地址**（指针）。

**类比**：就像 `fmt.Scan(&x)` 需要传地址一样，`errors.As` 也需要知道“把结果放到哪里”。

```go
var dnsErr *net.DNSError  // 声明一个指针变量
if errors.As(err, &dnsErr) {  // 传地址，让 errors.As 把值写进去
    // 现在 dnsErr 有值了
}
```

------

### 四、对比总结

| 函数            | 用途                               | 参数                         | 返回值 |
| --------------- | ---------------------------------- | ---------------------------- | ------ |
| **`errors.Is`** | 判断是不是某个**错误值**           | `errors.Is(err, targetErr)`  | `bool` |
| **`errors.As`** | 判断是不是某个**错误类型**，并提取 | `errors.As(err, &targetVar)` | `bool` |

**记忆口诀**：

- **`Is`** 是“是不是”（判断值）
- **`As`** 是“作为”（转换类型并提取）

------

### 五、实战组合用法

在实际项目中，经常先 `Is` 再 `As`：

```go
func handleErr(err error) {
    // 1. 先判断是不是已知的哨兵错误
    if errors.Is(err, context.Canceled) {
        fmt.Println("操作被取消")
        return
    }
    
    // 2. 再尝试提取具体类型
    var pathErr *fs.PathError
    if errors.As(err, &pathErr) {
        fmt.Printf("文件操作失败: %s\n", pathErr.Path)
        return
    }
    
    // 3. 兜底
    fmt.Println("未知错误:", err)
}
```

这样既能快速分类，又能获取详细信息，代码更健壮。

------

需要我为你整理一份Go语言常见错误处理场景的实战代码示例吗？

# 用switch处理错误

**一句话总结：Go 语言中确实可以使用 `switch-case` 处理错误，但必须区分场景：判断错误类型可以用“类型 switch”，而判断具体的错误值（哨兵错误）则必须用 `if-else` 配合 `errors.Is`。**

------

### 一、✅ 可以用 `switch` 的场景：类型匹配

当你需要根据**不同的错误类型**执行不同逻辑时，可以使用 Go 的**类型 switch**（Type Switch）。

**适用场景**：区分网络错误、文件系统错误、自定义业务错误等。

```go
switch e := err.(type) {
case *os.PathError:
    // 文件系统错误，可以拿到具体路径
    fmt.Printf("文件操作失败: %s\n", e.Path)
case *net.OpError:
    // 网络操作错误
    fmt.Println("网络连接失败")
case *MyCustomError:
    // 自定义错误，可以访问特有字段
    fmt.Printf("业务错误码: %d\n", e.Code)
default:
    // 未知错误
    fmt.Println("未知错误:", err)
}
```

**注意**：这种写法只能匹配**最外层**的错误类型。如果错误被 `fmt.Errorf("%w", err)` 包装过，类型 switch 就匹配不到了。

------

### 二、❌ 不能直接用 `switch` 的场景：值匹配

当你需要判断错误是否等于某个**哨兵错误**（如 `io.EOF`、`sql.ErrNoRows`）时，**不能直接用 `switch err`**。

**原因**：

1. Go 的 `switch` 使用 `==` 比较，而错误被包装后，`err == io.EOF` 会返回 `false`。
2. `errors.Is` 会沿着错误链逐层解包（Unwrap），而 `switch` 不会。

**错误写法**：

```go
switch err {
case io.EOF:  // ❌ 如果 err 被包装过，这里永远匹配不到
    fmt.Println("文件结束")
}
```

**正确写法**：用 `if-else` 配合 `errors.Is`：

```go
if errors.Is(err, io.EOF) {
    fmt.Println("文件结束")
} else if errors.Is(err, os.ErrNotExist) {
    fmt.Println("文件不存在")
}
```

------

### 三、💡 变通方案：用 `switch true` 模拟

如果你坚持想用 `switch` 的语法结构，可以用 `switch true` 配合 `errors.Is`：

```go
switch {
case errors.Is(err, io.EOF):
    fmt.Println("文件结束")
case errors.Is(err, os.ErrNotExist):
    fmt.Println("文件不存在")
case errors.Is(err, context.Canceled):
    fmt.Println("操作被取消")
default:
    fmt.Println("其他错误:", err)
}
```

**这种写法**：

- 语法上更整洁，避免了长长的 `if-else if` 链
- 功能上完全等价，能正确穿透错误包装
- 是 Go 社区推荐的“多条件判断”风格

------

### 四、实战建议：什么时候用什么

| 场景                         | 推荐写法                                                | 原因                             |
| ---------------------------- | ------------------------------------------------------- | -------------------------------- |
| **判断错误类型**（提取字段） | `switch e := err.(type)`                                | 类型 switch 天然支持，可提取变量 |
| **判断哨兵错误**（值比较）   | `if errors.Is(...)` 或 `switch { case errors.Is(...) }` | 需要穿透错误链                   |
| **混合判断**                 | `if-else` 链                                            | 先 `Is` 再 `As`，逻辑清晰        |

**典型组合用法**：

```go
// 先用 Is 快速分类
if errors.Is(err, context.Canceled) {
    return nil // 忽略取消错误
}

// 再用类型 switch 处理具体类型
switch e := err.(type) {
case *json.SyntaxError:
    return fmt.Errorf("JSON 格式错误，位置 %d: %w", e.Offset, err)
case *os.PathError:
    return fmt.Errorf("文件 %s 操作失败: %w", e.Path, err)
default:
    return err
}
```

------

### 五、一句话记忆法

> **类型匹配用 `switch`，值匹配用 `Is`；`switch true` 可替代 `if-else`，但别用 `switch err` 直接比。**

------

需要我帮你把之前的错误处理代码改写成 `switch` 风格吗？



# Fprint输出标准错误

**一句话总结：`fmt.Fprintln` 是 Go 语言中用于“向指定目标（如文件、网络流）写入内容并自动换行”的函数，它比常用的 `fmt.Println` 更灵活，因为可以自定义输出目的地。**

------

### 一、核心区别：`Fprintln` vs `Println`

| 函数           | 输出目标                       | 底层实现                       |
| -------------- | ------------------------------ | ------------------------------ |
| `fmt.Println`  | **固定输出到屏幕**（标准输出） | `fmt.Fprintln(os.Stdout, ...)` |
| `fmt.Fprintln` | **输出到你指定的任何地方**     | 直接写入 `io.Writer`           |

**关键点**：`fmt.Println` 其实就是 `fmt.Fprintln` 的一个“特例”，它把输出目标固定写死成了 `os.Stdout`（屏幕）。

------

### 二、函数签名解读

```go
func Fprintln(w io.Writer, a ...any) (n int, err error)
```

| 参数/返回值       | 含义                                                         |
| ----------------- | ------------------------------------------------------------ |
| **`w io.Writer`** | **输出目的地**，任何实现了 `io.Writer` 接口的东西（文件、缓冲区、网络连接等） |
| **`a ...any`**    | 要输出的内容，可以传任意多个、任意类型的值                   |
| **`n int`**       | 实际写入的字节数（包括自动加的空格和换行符）                 |
| **`err error`**   | 写入过程中遇到的错误（如磁盘满了、网络断了）                 |

------

### 三、典型使用场景

#### 场景 1：输出到屏幕（和 `Println` 一样）

```go
fmt.Fprintln(os.Stdout, "Hello", "World")
// 输出：Hello World
```

**但这没意义**，直接用 `fmt.Println` 更简洁。

#### 场景 2：输出到文件（核心用途）

```go
file, _ := os.Create("output.txt")
defer file.Close()

fmt.Fprintln(file, "这是写入文件的内容")
// 文件内容：这是写入文件的内容
```

**这是 `Fprintln` 最核心的价值**：把内容写到文件里，而不是屏幕。

#### 场景 3：输出到错误流（标准错误）

```go
fmt.Fprintln(os.Stderr, "发生错误了！")
// 输出到标准错误，而不是标准输出
```

**用途**：区分正常输出和错误信息，方便重定向。

```bash
# 正常输出存到 out.txt，错误存到 err.txt
./myprogram > out.txt 2> err.txt
```

#### 场景 4：输出到内存缓冲区

```go
var buf bytes.Buffer
fmt.Fprintln(&buf, "Hello", "Buffer")

fmt.Println(buf.String())  // 输出：Hello Buffer
```

**用途**：在内存中拼接字符串，比字符串拼接更高效。

#### 场景 5：输出到网络连接

```go
conn, _ := net.Dial("tcp", "example.com:8080")
fmt.Fprintln(conn, "GET / HTTP/1.1")
// 把内容发送到网络
```

------

### 四、`fmt` 包的“三大家族”

`fmt` 包的输出函数按**输出目标**分为三族，每族都有三种格式化方式：

| 家族          | 输出目标           | 无格式   | 带换行     | 格式化    |
| ------------- | ------------------ | -------- | ---------- | --------- |
| **Print 族**  | 屏幕（标准输出）   | `Print`  | `Println`  | `Printf`  |
| **Fprint 族** | 自定义 `io.Writer` | `Fprint` | `Fprintln` | `Fprintf` |
| **Sprint 族** | 返回字符串         | `Sprint` | `Sprintln` | `Sprintf` |

**记忆口诀**：

- **P**rint → **P**ut to screen（屏幕）
- **F**print → **F**ile/Writer（文件/流）
- **S**print → **S**tring（字符串）

------

### 五、`Fprintln` vs `Fprint` vs `Fprintf`

| 函数       | 自动加空格                         | 自动加换行 | 支持格式化            |
| ---------- | ---------------------------------- | ---------- | --------------------- |
| `Fprint`   | 部分情况（相邻参数都不是字符串时） | ❌          | ❌                     |
| `Fprintln` | ✅ 总是                             | ✅          | ❌                     |
| `Fprintf`  | ❌                                  | ❌          | ✅（用 `%v`、`%d` 等） |

**示例**：

```go
// Fprint：相邻参数都不是字符串时才加空格
fmt.Fprint(os.Stdout, "Hello", 123)    // Hello123（都是字符串，不加空格）
fmt.Fprint(os.Stdout, 123, 456)        // 123 456（都不是字符串，加空格）

// Fprintln：总是加空格和换行
fmt.Fprintln(os.Stdout, "Hello", 123)  // Hello 123（加空格，末尾换行）

// Fprintf：完全由你控制格式
fmt.Fprintf(os.Stdout, "%s-%d\n", "Hello", 123)  // Hello-123
```

------

### 六、为什么需要 `Fprintln`？

#### 1. 解耦：输出目标和业务逻辑分离

```go
// ❌ 不好：硬编码输出到屏幕
func process() {
    fmt.Println("处理完成")
}

// ✅ 好：输出目标可配置
func process(w io.Writer) {
    fmt.Fprintln(w, "处理完成")
}

// 调用时可以灵活指定
process(os.Stdout)        // 输出到屏幕
process(file)             // 输出到文件
process(&buf)             // 输出到内存
```

#### 2. 可测试性

```go
func TestProcess(t *testing.T) {
    var buf bytes.Buffer
    process(&buf)
    
    got := buf.String()
    want := "处理完成\n"
    if got != want {
        t.Errorf("got %q, want %q", got, want)
    }
}
```

**如果 `process` 直接 `fmt.Println`，就没法测试输出内容了**。

#### 3. 灵活重定向

```go
// 开发时输出到屏幕
log := os.Stdout

// 生产环境输出到文件
log, _ := os.OpenFile("app.log", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
defer log.Close()

fmt.Fprintln(log, "应用启动")
```

------

### 七、一句话记忆法

> **`fmt.Println` 只能打印到屏幕，`fmt.Fprintln` 可以打印到任何地方（文件、网络、内存）；`Println` 其实就是 `Fprintln(os.Stdout, ...)` 的简写。**

------

需要我讲讲 `io.Writer` 接口吗？它是 Go 中“可写入的目标”的统一抽象，文件、网络连接、缓冲区都实现了这个接口，所以 `Fprintln` 才能通用地写入各种目标。
