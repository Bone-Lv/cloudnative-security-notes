# [json的编码和解析](https://gobyexample.com/json)

## 文档资料

![image-20261214204740692](../assets/image-20261214204740692.png)

> 必须`大写开头`的才会被编码和解析
>
> 有标签的会按照标签里面的作为字段名

![image-20261214205002892](../assets/image-20261214205002892.png)

> 按照习惯的话最好把指针传进去,底层会自动用Elem穿透

![image-20261214205517345](../assets/image-20261214205517345.png)

> 1. 用`map[string]any`去接收
>
> 2. Unmarshal的参数是`字节数组`和一个`map指针`
> 3. 返回的数字类型都是`float64`

![image-20261214212326586](../assets/image-20261214212326586.png)

> 数组的话要嵌套转换

## [流式](#流式)

## [为什么要传字节数组](#为什么要传字节数组)

## [为什么传回的都是float64类型的数字](#为什么传回的都是float64类型的数字)

## [为什么要转换成[]any类型](#为什么要转换成[]any类型)

## [各种json解析方法](#各种json解析方法)

## [Go里面的零值和空值](#Go里面的零值和空值)





# [READ-FILES](https://gobyexample.com/reading-files)

## 文档说明

![image-20261214214858136](../assets/image-20261214214858136.png)

>1. `filepath`会自动根据操作系统拼接一个文件名
>2. ReadFile返回的是一个字节数组

![image-20261214215738528](../assets/image-20261214215738528.png)

>函数返回的第一个值是实际阅读的字数

![image-20261214220055040](../assets/image-20261214220055040.png)

> 第一个元素下标为0

![image-20261214220358158](../assets/image-20261214220358158.png)

> 从光标开始移动

![image-20261214221000612](../assets/image-20261214221000612.png)

![image-20261214221108129](../assets/image-20261214221108129.png)

> 可以避免短读的问题

![image-20261214221154830](../assets/image-20261214221154830.png)

> 通过这个可以将cursor移动到文件开头

![image-20261214221406943](../assets/image-20261214221406943.png)

> 1. Peek方法可以不移动光标的情况下查看文件内容
> 2. 底层有`缓冲区`可以减少磁盘的io读取
> 3. 记得要关闭close,一般都是用defer自动关闭的,跟在打开文件后面

## [bufio的方法](#bufio)

# [错误处理](../02-并发与错误处理/Go错误处理-速查.md)

# [排序](https://gobyexample.com/sorting-by-functions)

## 文档说明

![image-20261215130331833](../assets/image-20261215130331833.png)

> 1. 自己写个匿名函数然后赋值给变量
> 2. 用silces.SortFunc

![image-20261215130526877](../assets/image-20261215130526877.png)

> 选取一个字段拿来运算就可以

## 为什么要用[]string来装keys

![image-20261215131141247](../assets/image-20261215131141247.png)

> 先用数组固定顺序再按照数组的顺序进行遍历

# flag

## 文档说明

![image-20261215144324008](../assets/image-20261215144324008.png)

>1. 命令行执行的标志(linux里面的选项)
>   1. 参数从左到右分别是`参数名`,`默认值`,`解释`

![image-20261215144418774](../assets/image-20261215144418774.png)

> `解析需要在全部标志声明完之后`
>
> 还有传回来的值大多数都是指针,要解引用

![image-20261215144805622](../assets/image-20261215144805622.png)

> 1. 解析到第一个前面不带标志的位置参数就全部放到tail切片里面
> 2. -h会打印出标志的解释

# 优化

## [遮蔽](#遮蔽)

## [flag的以后使用方法,gofmt](#flag的以后使用方法,gofmt)



# ai回复





# 为什么要传字节数组

**一句话总结：`[]byte(...)` 是把字符串转成字节切片，因为 `json.Unmarshal` 的第一个参数要求的是 `[]byte` 类型，不是 `string`。**

------

## 一、为什么必须转

看 `Unmarshal` 的函数签名：

```go
func Unmarshal(data []byte, v any) error
```

第一个参数是 `[]byte`，不是 `string`。所以：

```go
str := `{"num":6.13,"strs":["a","b"]}`

json.Unmarshal(str, &obj)      // ❌ 编译报错：cannot use str (string) as []byte
json.Unmarshal([]byte(str), &obj)  // ✅ 正确
```

**Go 不会自动把 `string` 转成 `[]byte`**，必须显式转换。这是 Go 类型系统严格性的体现——它不帮你做隐式转换。

------

## 二、`[]byte(...)` 到底做了什么

它是一次**类型转换（conversion）**，把字符串的底层字节复制一份，变成一个字节切片：

```go
s := "abc"
b := []byte(s)

// 内存里发生的事：
// s: 指向 "abc" 的只读数据（不可修改）
// b: 新分配一块内存，复制 a、b、c 三个字节进去（可修改）
```

| 特性        | `string`            | `[]byte`                   |
| ----------- | ------------------- | -------------------------- |
| 可变性      | **不可变**          | 可变                       |
| 底层        | 只读字节数组 + 长度 | 字节数组指针 + 长度 + 容量 |
| 能否修改    | ❌                   | ✅ `b[0] = 'x'`             |
| 能否 append | ❌                   | ✅                          |

**为什么 `Unmarshal` 要 `[]byte` 而不是 `string`？**

因为 JSON 解析器在解析过程中可能需要**原地修改**缓冲区（比如反转义 `\n`、处理转义字符），`string` 不可变做不到这件事。

------

## 三、反向转换：`string(...)`

你截图上面几行正好用到了反向操作：

```go
res1B, _ := json.Marshal(res1D)   // 返回 []byte
fmt.Println(string(res1B))         // 转回 string 才能打印
```

`Marshal` 返回 `[]byte`，想打印成可读文本就得 `string()` 转回来。

**这是一对互逆操作**：

```
string  --[]byte()-->  []byte
string  <--string()--  []byte
```

------

## 四、完整流程串起来

```go
// 1. 结构体 → JSON（序列化）
res1D := &Response1{Page: 1, Fruits: []string{"apple", "peach"}}
res1B, _ := json.Marshal(res1D)        // 返回 []byte
fmt.Println(string(res1B))             // 转 string 打印

// 2. JSON → 结构体（反序列化）
byt := []byte(`{"num":6.13,"strs":["a","b"]}`)  // string → []byte
var data map[string]any
json.Unmarshal(byt, &data)             // []byte → 解析 → 写入 map
fmt.Println(data["num"])               // 6.13
```

------

## 五、性能提醒

`[]byte(s)` 会**复制一份数据**，大字符串时开销明显。

如果只是想判断内容，避免转换：

```go
// ❌ 复制了一份
if string(b) == "hello" { }

// ✅ 用 bytes 包比较，不复制
if bytes.Equal(b, []byte("hello")) { }
```

但在 `Unmarshal` 这种必须传 `[]byte` 的场景下，转换是不可避免的，正常写就行。

------

## 六、一个常见坑

如果你从 HTTP 请求体读数据，`io.ReadAll` 返回的**已经是 `[]byte`**，不需要再转：

```go
body, _ := io.ReadAll(r.Body)   // body 已经是 []byte
json.Unmarshal(body, &obj)      // ✅ 直接用，不要再 []byte()
```

反过来，`ioutil.ReadFile` 读文件也返回 `[]byte`，同样直接用。

------

需要我讲讲 `json.Unmarshal` 解析到 `map[string]any` 时，数字为什么都变成 `float64` 吗？这是新手最容易踩的坑。

# 为什么传回的都是float64类型的数字

**一句话总结：因为 JSON 规范里只有一种 `number` 类型，不区分整数和浮点数，而 Go 的 `any`（`interface{}`）必须选一个具体类型来装它——标准库选了 `float64`，因为它是唯一能同时容纳整数和小数的通用类型。**

------

## 一、现象：所有数字都变 `float64`

```go
byt := []byte(`{"num":6.13,"count":42,"big":9007199254740993}`)

var data map[string]any
json.Unmarshal(byt, &data)

fmt.Printf("%T %v\n", data["num"], data["num"])     // float64 6.13
fmt.Printf("%T %v\n", data["count"], data["count"]) // float64 42   ← 整数也变 float64！
```

**注意 `42` 这个明明是整数的值，也被解析成了 `float64`。**

所以你直接断言成 `int` 会 panic：

```go
n := data["count"].(int)
// panic: interface conversion: interface {} is float64, not int
```

------

## 二、根本原因：JSON 规范只有一种数字类型

JSON 规范（RFC 8259）里只有 `number` 这一个类型：

```json
{
  "a": 42,        ← number
  "b": 6.13,      ← number
  "c": 1e10,      ← number
  "d": -0.5       ← number
}
```

**JSON 里没有 `int`、`int64`、`float32` 这些区分**，全都是 `number`。

而 Go 是强类型语言，`any` 里必须装一个**具体的类型**。标准库只能选一个：

| 候选类型      | 能否装 6.13 | 能否装 42 | 能否装超大整数 |
| ------------- | ----------- | --------- | -------------- |
| `int`         | ❌ 丢小数    | ✅         | ❌ 溢出         |
| `int64`       | ❌ 丢小数    | ✅         | 部分           |
| `float32`     | 精度不足    | ✅         | ❌              |
| **`float64`** | ✅           | ✅         | 大部分         |

**`float64` 是唯一能同时表示整数和小数的类型**，所以标准库选了它。

------

## 三、`float64` 的精度陷阱（真正的坑）

`float64` 是 IEEE 754 双精度浮点数，**只能精确表示 2^53 以内的整数**（约 9007 万亿）。

```go
// 雪花 ID、订单号这类大整数会丢精度！
byt := []byte(`{"id":9007199254740993}`)

var data map[string]any
json.Unmarshal(byt, &data)

fmt.Println(data["id"])
// 输出：9.007199254740992e+15   ← 末尾的 3 变成了 2！
```

**这在处理数据库主键、雪花 ID、时间戳时会直接导致 bug**——ID 对不上了。

------

## 四、四种解决方案

### 方案 1：定义结构体（最推荐）

明确指定类型，编译期就避免问题：

```go
type Response struct {
    Num   float64  `json:"num"`
    Count int      `json:"count"`
    ID    int64    `json:"id"`     // 大整数用 int64
    Strs  []string `json:"strs"`
}

var resp Response
json.Unmarshal(byt, &resp)

fmt.Println(resp.Count)  // 42，类型是 int，可以直接用
```

**这是生产环境的唯一正确做法**。`map[string]any` 只适合"结构完全未知"的场景。

### 方案 2：手动转换（临时用）

```go
n := int(data["count"].(float64))   // 先转 float64，再转 int
f := data["num"].(float64)
```

⚠️ 注意：`int(data["count"].(int))` 是错的，必须先断言成 `float64`。

### 方案 3：用 `json.Number`（保留原始字面量）

开启 `UseNumber()`，数字会以字符串形式保留，不丢失精度：

```go
decoder := json.NewDecoder(bytes.NewReader(byt))
decoder.UseNumber()   // 关键！

var data map[string]any
decoder.Decode(&data)

fmt.Printf("%T %v\n", data["id"], data["id"])
// json.Number 9007199254740993   ← 精度完整保留

// 需要时再按需转换
n, _ := data["id"].(json.Number).Int64()
f, _ := data["num"].(json.Number).Float64()
```

**处理大整数 ID 时必须用这个方案。**

### 方案 4：字段用 `json.RawMessage` 延迟解析

如果某个字段结构复杂且想延后处理：

```go
type Response struct {
    ID    int64
    Extra json.RawMessage `json:"extra"`  // 原样保留，不解析
}

var resp Response
json.Unmarshal(byt, &resp)

// 后续按需解析
var detail map[string]any
json.Unmarshal(resp.Extra, &detail)
```

------

## 五、其他类型的映射关系

`map[string]any` 里，JSON 各类型对应的 Go 类型：

| JSON 类型        | Go 类型          | 备注                               |
| ---------------- | ---------------- | ---------------------------------- |
| `number`         | **`float64`**    | 或 `json.Number`（开了 UseNumber） |
| `string`         | `string`         |                                    |
| `true` / `false` | `bool`           |                                    |
| `null`           | `nil`            |                                    |
| `array`          | `[]any`          | 元素类型递归适用本表               |
| `object`         | `map[string]any` | 嵌套对象也是这个                   |

**注意嵌套结构**：

```go
byt := []byte(`{"user":{"name":"Aceld","age":18}}`)

var data map[string]any
json.Unmarshal(byt, &data)

user := data["user"].(map[string]any)   // 嵌套对象也是 map[string]any
age := int(user["age"].(float64))       // 数字还是 float64
```

------

## 六、安全取值的封装写法

如果确实必须用 `map[string]any`，封装一层避免 panic：

```go
func getInt(m map[string]any, key string) (int, error) {
    v, ok := m[key]
    if !ok {
        return 0, fmt.Errorf("字段 %s 不存在", key)
    }
    f, ok := v.(float64)
    if !ok {
        return 0, fmt.Errorf("字段 %s 不是数字，实际类型 %T", key, v)
    }
    return int(f), nil
}

// 使用
n, err := getInt(data, "count")
if err != nil {
    log.Fatal(err)
}
```

**永远用带 `, ok` 的双返回值断言**，不要直接 `.(float64)`，否则类型不符直接 panic。

------

## 七、一句话记忆法

> **JSON 只有一种 number，Go 的 any 必须选具体类型，所以标准库统一给了 `float64`；大整数会丢精度，要么定义结构体，要么开 `UseNumber()`。**

------

需要我演示一下 `json.Number` 在处理雪花 ID 和金额（避免浮点误差）时的完整用法吗？这两个是实际项目中最容易出线上事故的地方。

# 为什么要转换成[]any类型

**你说得对，我上一轮的表述确实有误导性——但错的是"用词"，不是"结论"。让我把这里说清楚。**

------

## 一、我上一轮哪里说错了

我上一轮写了这句话：

> "而 `dat` 是 `map[string]any`，取出来的值类型是 `any`，而 JSON 数组在 Go 里被解析成 `[]any`，所以**必须先把 `any` 断言成 `[]any` 才能取下标 `[0]`**。"

问题出在**"断言成 `[]any`"**这个说法上——它暗示了"数据被转换成了 `[]any`"，好像原来不是 `[]any`，断言之后才变成 `[]any`。

**你的理解是对的：数据在解析时就已经是 `[]any` 了，断言没有改变数据本身。**

------

## 二、准确的说法应该是什么

`.([]any)` 这个操作，**不改变数据的任何字节**，它只做两件事：

| 动作                 | 说明                                                 |
| -------------------- | ---------------------------------------------------- |
| ① **运行时校验**     | 检查盒子里的动态类型标签是不是 `[]any`，不是就 panic |
| ② **编译期类型收窄** | 让编译器把这个表达式的静态类型从 `any` 变成 `[]any`  |

**数据从头到尾都是同一个 `[]any`，没有发生任何转换或复制。**

------

## 三、术语纠正：这是"类型断言"，不是"类型转换"

你这条消息里用了"**类型转换**"这个词，这里需要区分一下——Go 里这是两个完全不同的机制：

|                  | 类型断言 `x.(T)`        | 类型转换 `T(x)`                  |
| ---------------- | ----------------------- | -------------------------------- |
| **语法**         | `dat["strs"].([]any)`   | `[]byte(str)`                    |
| **作用对象**     | 接口类型（`any`）       | 任意可转换类型                   |
| **是否改变数据** | ❌ 不改，只读标签+取数据 | ✅ 可能复制（如 `string→[]byte`） |
| **是否可能失败** | ✅ 运行时 panic          | ❌ 编译期保证合法                 |
| **本质**         | 从盒子里取出内容        | 把数据重新解释成另一种类型       |

所以准确的说法是：

> **`.([]any)` 是类型断言（type assertion），不是类型转换（type conversion）。它不改变数据，只是让编译器"知道"盒子里装的是什么。**

------

## 四、用内存图看更清楚

```
断言前：
v := dat["strs"]

v (any/eface)                    堆上的实际数据
┌──────────┬──────────┐         ┌─────────────────┐
│ 类型指针  │ 数据指针  │────────→│ []any{"a","b"}  │
│ *[]any   │          │         │  len=2 cap=2    │
└──────────┴──────────┘         │  [0]="a" [1]="b" │
                                └─────────────────┘
静态类型：any
动态类型：[]any  ← 已经是了！


断言后：
strs := dat["strs"].([]any)

strs ([]any)                     同一块堆内存，没有复制
┌─────┬─────┬─────┐            ┌─────────────────┐
│ ptr │ len │ cap │───────────→│  [0]="a" [1]="b" │
└─────┴─────┴─────┘            └─────────────────┘
静态类型：[]any  ← 只有这里变了
```

**断言只是把"类型标签"从盒子里读出来做校验，然后把数据指针直接搬到新的变量里。数据一个字节都没动。**

------

## 五、所以完整的正确表述是

> JSON 解析时，`"strs":["a","b"]` 就已经被构造成一个 `[]any` 值，装进了 `map[string]any` 的 value 里。
>
> 取出来时，`dat["strs"]` 的**动态类型是 `[]any`**，但**静态类型是 `any`**。
>
> 编译器只看静态类型，`any` 不允许索引操作，所以必须用**类型断言** `.([]any)` 让编译器知道它是 `[]any`——**数据本身没有被转换，只是编译期的类型信息被"收窄"了**。

------

## 六、一个能证明"没有转换"的实验

如果断言真的"转换"了数据，那修改断言后的切片应该不影响原数据。但实际上：

```go
byt := []byte(`{"strs":["a","b"]}`)
var dat map[string]any
json.Unmarshal(byt, &dat)

strs := dat["strs"].([]any)
strs[0] = "CHANGED"

fmt.Println(dat["strs"])   // [CHANGED b]  ← 原 map 里的数据也变了！
```

**说明 `strs` 和 `dat["strs"]` 指向的是同一份数据**，断言没有做任何拷贝或转换，只是给了你一个新的"视角"去看它。

------

## 七、总结

| 说法                            | 是否正确                     |
| ------------------------------- | ---------------------------- |
| "解析时用 `any` 封装了 `[]any`" | ✅ 正确                       |
| "断言把 `any` 变成了 `[]any`"   | ❌ 误导，数据本来就是 `[]any` |
| "断言让编译器知道它是 `[]any`"  | ✅ 准确                       |
| "断言是类型转换"                | ❌ 是类型断言，不是类型转换   |

感谢你较真，这个区分确实很重要——**类型断言是"揭示"，不是"改变"**。

------

需要我讲讲 `any` 的底层结构（`eface` 和 `iface`）吗？看完你会明白为什么断言几乎零成本（只是读一个指针），以及为什么 `[]any` 和 `[]string` 之间不能直接断言。

# 流式

**一句话总结：这段讲的是"流式编解码"——不先把整个 JSON 读成 `[]byte` 或 `string` 当中间层，而是直接对接 `io.Writer`（输出）和 `io.Reader`（输入），省掉一次内存拷贝。**

------

## 一、左边文字在说什么

原文翻译：

> "在上面的例子中，我们总是用 `bytes` 和 `strings` 作为数据和 JSON 表示之间的**中间层**。我们也可以直接把 JSON 编码**流式写入** `io.Writer`，比如 `os.Stdout`，甚至是 HTTP 响应体。
>
> 从 `io.Reader`（如 `os.Stdin` 或 HTTP 请求体）**流式读取**，则用 `json.UnmarshalRead`。"

**关键词是"中间层（intermediates）"**——指的是你之前代码里的这个模式：

```go
res1B, _ := json.Marshal(res1D)      // 先生成 []byte（中间层）
fmt.Println(string(res1B))           // 再从 []byte 转 string 打印
```

这里 `[]byte` 就是中间层：数据先在内存里完整生成一份，再写出去。

------

## 二、右边代码逐段解释

### 第 1 段：`json.Marshal` + `bytes.Buffer`（有中间层）

```go
d := map[string]int{"apple": 5, "lettuce": 7}
var buf bytes.Buffer
_ = json.Marshal(&buf, d)      // ⚠️ 注意：这行代码是错的，见下文
fmt.Println(buf.String())
```

**这段代码有问题**，`json.Marshal` 的签名是：

```go
func Marshal(v any) ([]byte, error)
```

它只接收**一个参数**，返回 `[]byte`，**不接受 `io.Writer`**。所以 `json.Marshal(&buf, d)` 编译不通过。

正确的写法应该是：

```go
b, _ := json.Marshal(d)
buf.Write(b)
fmt.Println(buf.String())
```

**图片里这段代码大概率是把 `json.NewEncoder` 的用法和 `json.Marshal` 搞混了。**

### 第 2 段：`json.UnmarshalRead`（也不存在）

```go
res1 := response2{}
_ = json.UnmarshalRead(strings.NewReader(str), &res1)
```

**Go 标准库 `encoding/json` 里没有 `UnmarshalRead` 这个函数。**

标准库真正提供的是 `json.Decoder`：

```go
dec := json.NewDecoder(strings.NewReader(str))
var res1 response2
err := dec.Decode(&res1)
```

**所以图片右边这两段代码都是错的**（可能是某个教程的笔误，或者是伪代码示意）。

------

## 三、标准库真正的流式 API

`encoding/json` 提供流式能力的只有两个类型：

| 类型           | 作用                  | 对接接口    |
| -------------- | --------------------- | ----------- |
| `json.Encoder` | 编码（结构体 → JSON） | `io.Writer` |
| `json.Decoder` | 解码（JSON → 结构体） | `io.Reader` |

### 1. `json.Encoder`：直接写入 `io.Writer`

```go
d := map[string]int{"apple": 5, "lettuce": 7}

// 写入文件
f, _ := os.Create("out.json")
defer f.Close()
json.NewEncoder(f).Encode(d)      // 直接写文件，不经过 []byte

// 写入 HTTP 响应
func handler(w http.ResponseWriter, r *http.Request) {
    json.NewEncoder(w).Encode(d)  // 直接写响应体
}

// 写入标准输出
json.NewEncoder(os.Stdout).Encode(d)

// 写入 bytes.Buffer（如果需要）
var buf bytes.Buffer
json.NewEncoder(&buf).Encode(d)
fmt.Println(buf.String())
```

**优势**：不需要在内存里先攒一个完整的 `[]byte`，边生成边写出。

### 2. `json.Decoder`：直接从 `io.Reader` 读

```go
// 从 HTTP 请求体直接解析，不需要 io.ReadAll
func handler(w http.ResponseWriter, r *http.Request) {
    var user User
    err := json.NewDecoder(r.Body).Decode(&user)
    if err != nil {
        http.Error(w, err.Error(), 400)
        return
    }
    // 直接用 user
}

// 从文件读
f, _ := os.Open("data.json")
defer f.Close()
var data map[string]any
json.NewDecoder(f).Decode(&data)

// 从字符串读
dec := json.NewDecoder(strings.NewReader(str))
var res response2
dec.Decode(&res)
```

------

## 四、流式 vs 非流式对比

### 非流式（`Marshal` / `Unmarshal`）

```go
// 编码：先在内存生成完整 []byte，再写出
b, _ := json.Marshal(hugeData)   // 假设 100MB
w.Write(b)                        // 再写出去
// 内存峰值：100MB（b）+ 内核缓冲区
// 解码：先把整个 Reader 读成 []byte，再解析
body, _ := io.ReadAll(r.Body)    // 100MB 全读进内存
json.Unmarshal(body, &obj)        // 再解析
// 内存峰值：100MB（body）+ 解析后的对象
```

### 流式（`Encoder` / `Decoder`）

```go
// 编码：边生成边写出，内存里只有一小块缓冲
json.NewEncoder(w).Encode(hugeData)
// 内存峰值：几 KB 的缓冲区
// 解码：边读边解析，不需要完整副本
json.NewDecoder(r.Body).Decode(&obj)
// 内存峰值：只有解析后的对象
```

------

## 五、什么时候用哪个

| 场景                           | 推荐                                 |
| ------------------------------ | ------------------------------------ |
| 数据量小（< 几 MB）            | `Marshal` / `Unmarshal`，代码更简洁  |
| 数据量大（几十 MB 以上）       | `Encoder` / `Decoder`，避免内存暴涨  |
| HTTP 接口响应                  | `Encoder`（直接写 `ResponseWriter`） |
| HTTP 请求体解析                | `Decoder`（直接读 `r.Body`）         |
| 需要拿到 JSON 字符串做后续处理 | `Marshal`（必须拿到 `[]byte`）       |
| 写日志文件                     | `Encoder`                            |

**实际项目里，HTTP 接口 90% 用 `Encoder`/`Decoder`**，因为 `http.Request.Body` 本身就是 `io.Reader`，`http.ResponseWriter` 本身就是 `io.Writer`，天然对接。

------

## 六、`Decoder` 的一个额外能力：流式解析数组

如果 JSON 是一个大数组，`Decoder` 可以**逐个元素解析**，不需要一次性加载全部：

```go
// JSON 文件内容：{"items":[{...},{...},{...}]}  假设有 100 万个元素

dec := json.NewDecoder(f)

// 先读到 "items" 字段的左方括号
dec.Token()   // {
dec.Token()   // "items"
dec.Token()   // [

// 逐个解码数组元素
for dec.More() {
    var item Item
    if err := dec.Decode(&item); err != nil {
        log.Fatal(err)
    }
    process(item)   // 处理完就丢弃，内存不累积
}
```

**这是 `Unmarshal` 完全做不到的**——`Unmarshal` 必须把整个数组一次性解析成 `[]Item`，内存直接爆掉。

------

## 七、总结

| 图片里的写法                       | 标准库真实 API                         |
| ---------------------------------- | -------------------------------------- |
| `json.Marshal(&buf, d)` ❌          | `json.NewEncoder(&buf).Encode(d)` ✅    |
| `json.UnmarshalRead(reader, &v)` ❌ | `json.NewDecoder(reader).Decode(&v)` ✅ |

**图片右边代码是错的**，但左边文字描述的"流式编解码"概念是对的——核心思想就是：**让 JSON 数据直接在 `io.Reader`/`io.Writer` 之间流动，不在内存里攒中间副本。**

------

需要我演示一下 `json.Decoder` 流式解析超大 JSON 文件的完整代码吗？这是处理百万级数据时的标准做法。

# 各种json解析方法

**一句话总结：是的，思路完全正确——但要注意一个关键细节：`Decode(&data)` 传的是**指针**，而且根据数组大小不同，有两种接收方式。**

------

## 一、最简单的情况：直接定义切片接收

```go
f, _ := os.Open("data.json")
defer f.Close()

var data []map[string]any
err := json.NewDecoder(f).Decode(&data)
if err != nil {
    log.Fatal(err)
}

for i, item := range data {
    fmt.Println(i, item["name"])
}
```

**JSON 文件内容**：

```json
[
  {"name": "apple", "price": 5},
  {"name": "banana", "price": 3}
]
```

### 关键点：`&data` 必须取地址

```go
json.NewDecoder(f).Decode(&data)   // ✅ 传指针
json.NewDecoder(f).Decode(data)    // ❌ 编译报错或运行时 panic
```

**原因**：`Decode` 需要修改 `data` 变量本身（把解析结果写进去），所以必须传指针。这和 `json.Unmarshal(data, &v)` 是一个道理。

------

## 二、更推荐：用结构体切片

```go
type Fruit struct {
    Name  string  `json:"name"`
    Price float64 `json:"price"`
}

f, _ := os.Open("data.json")
defer f.Close()

var fruits []Fruit
err := json.NewDecoder(f).Decode(&fruits)
if err != nil {
    log.Fatal(err)
}

for _, fruit := range fruits {
    fmt.Println(fruit.Name, fruit.Price)   // 有 IDE 补全，无需类型断言
}
```

**优势**：不用 `map[string]any`，不用类型断言，编译期就能发现字段名拼错。

------

## 三、嵌套数组的情况

### JSON 是二维数组

```json
[[1, 2, 3], [4, 5, 6]]
var data [][]int
json.NewDecoder(f).Decode(&data)
```

### JSON 数组里元素类型混合

```json
["apple", 5, true, null]
var data []any
json.NewDecoder(f).Decode(&data)

for _, v := range data {
    switch val := v.(type) {
    case string:
        fmt.Println("字符串:", val)
    case float64:
        fmt.Println("数字:", val)
    case bool:
        fmt.Println("布尔:", val)
    case nil:
        fmt.Println("空值")
    }
}
```

**注意**：`[]any` 的元素还是 `any`，每个元素都要类型断言（这就是我们前面聊过的话题）。

------

## 四、超大数组：流式逐个解析（重点）

如果 JSON 数组有**几十万、上百万个元素**，用 `Decode(&data)` 一次性加载会**内存爆掉**。

### 方案：用 `Token()` + `More()` 逐个解析

```go
f, _ := os.Open("huge.json")
defer f.Close()

dec := json.NewDecoder(f)

// 1. 读到数组开头的 [
t, err := dec.Token()
if err != nil {
    log.Fatal(err)
}
if d, ok := t.(json.Delim); !ok || d != '[' {
    log.Fatal("期望数组开头 [")
}

// 2. 逐个解析数组元素
count := 0
for dec.More() {
    var item Fruit
    if err := dec.Decode(&item); err != nil {
        log.Fatal(err)
    }
    
    process(item)   // 处理完就丢弃，内存不累积
    count++
}

// 3. 读到数组结尾的 ]
if _, err := dec.Token(); err != nil {
    log.Fatal(err)
}

fmt.Println("总共处理:", count)
```

### 内存对比

```go
// 一次性加载 100 万个元素
var data []Fruit
json.NewDecoder(f).Decode(&data)
// 内存峰值：100 万个 Fruit 全部在内存里（可能几百 MB）

// 流式逐个解析
for dec.More() {
    var item Fruit
    dec.Decode(&item)
    process(item)
}
// 内存峰值：只有 1 个 Fruit（几十字节）
```

------

## 五、`Token()` 和 `More()` 是什么

| 方法          | 作用                                                   |
| ------------- | ------------------------------------------------------ |
| `dec.Token()` | 读取下一个 JSON 标记（`{`、`}`、`[`、`]`、字段名、值） |
| `dec.More()`  | 判断当前数组/对象里是否还有元素                        |

**`json.Delim`** 是一个字符类型，表示 JSON 的结构符号：

```go
type Delim rune

// 四个可能的值：'{' '}' '[' ']'
```

------

## 六、如果 JSON 是"对象包着数组"

```json
{
  "code": 0,
  "data": [
    {"name": "apple"},
    {"name": "banana"}
  ]
}
```

### 方案 1：定义外层结构体

```go
type Response struct {
    Code int     `json:"code"`
    Data []Fruit `json:"data"`
}

var resp Response
json.NewDecoder(f).Decode(&resp)

for _, fruit := range resp.Data {
    fmt.Println(fruit.Name)
}
```

### 方案 2：流式跳到 `data` 字段（大数组推荐）

```go
dec := json.NewDecoder(f)

dec.Token()          // 读到 {
dec.Token()          // 读到 "code"
dec.Token()          // 读到 code 的值（0）
dec.Token()          // 读到 "data"

// 现在读到 data 数组的 [
t, _ := dec.Token()
if d, ok := t.(json.Delim); !ok || d != '[' {
    log.Fatal("data 不是数组")
}

for dec.More() {
    var item Fruit
    dec.Decode(&item)
    process(item)
}
```

------

## 七、完整可运行示例

```go
package main

import (
    "encoding/json"
    "fmt"
    "log"
    "os"
)

type Fruit struct {
    Name  string  `json:"name"`
    Price float64 `json:"price"`
}

func main() {
    // ===== 方式 1：一次性加载（小文件）=====
    f, err := os.Open("data.json")
    if err != nil {
        log.Fatal(err)
    }
    defer f.Close()

    var fruits []Fruit
    if err := json.NewDecoder(f).Decode(&fruits); err != nil {
        log.Fatal(err)
    }
    fmt.Printf("共 %d 个水果\n", len(fruits))

    // ===== 方式 2：流式解析（大文件）=====
    f2, err := os.Open("huge.json")
    if err != nil {
        log.Fatal(err)
    }
    defer f2.Close()

    dec := json.NewDecoder(f2)

    // 跳过开头的 [
    if _, err := dec.Token(); err != nil {
        log.Fatal(err)
    }

    count := 0
    for dec.More() {
        var item Fruit
        if err := dec.Decode(&item); err != nil {
            log.Fatal(err)
        }
        count++
        if count <= 3 {
            fmt.Printf("第 %d 个: %s %.2f 元\n", count, item.Name, item.Price)
        }
    }
    fmt.Printf("流式解析完成，共 %d 个\n", count)
}
```

------

## 八、总结对比

| 场景              | 接收方式                               |
| ----------------- | -------------------------------------- |
| 小数组（< 10MB）  | `var data []Fruit` + `Decode(&data)`   |
| 大数组（> 100MB） | `Token()` + `More()` + 逐个 `Decode`   |
| 结构未知          | `var data []any` 或 `[]map[string]any` |
| 对象包着数组      | 定义外层结构体，或用 `Token()` 跳过    |

**核心要点**：

1. **必须传指针** `&data`
2. **切片类型要和 JSON 结构对应**（`[]Fruit`、`[]map[string]any`、`[]any`）
3. **超大数组用流式解析**，避免内存爆炸

------

需要我给一份完整的、可以直接跑的流式解析超大 JSON 数组的代码（含测试数据生成）吗？这样你能直观看到内存占用的差异。

# bufio

**一句话总结：`bufio.NewReader` 给文件套了一层"内存缓冲区"，让你能"偷看"（Peek）接下来的数据而不真正消耗它，同时把大量零碎的小读取合并成少量系统调用，性能大幅提升。**

------

## 一、左边文字在说什么

原文翻译：

> "bufio 包实现了一个**带缓冲的读取器**，它在两方面很有用：一是处理大量小读取时效率更高，二是它提供了额外的读取方法。
>
> 用完记得关闭文件（通常应该在打开文件后立即用 defer 安排关闭）。"

------

## 二、右边代码逐行解释

```go
r4 := bufio.NewReader(f)
// 给文件 f 套一层缓冲读取器

b4, err := r4.Peek(5)
check(err)
// 偷看接下来 5 个字节，但不移动读取位置

fmt.Printf("5 bytes: %s\n", string(b4))
// 输出偷看到的内容

f.Close()
// 关闭文件
```

------

## 三、`bufio.NewReader` 做了什么

```go
func NewReader(r io.Reader) *Reader
```

**它把原始的 `io.Reader`（比如 `\*os.File`）包装成一个带缓冲区的读取器**：

```
没有缓冲：
你的代码 → Read 系统调用 → 磁盘
（每次读 1 字节就调用一次系统调用，极慢）

有缓冲：
你的代码 → bufio.Reader（内存缓冲区）→ Read 系统调用 → 磁盘
（一次从磁盘读 4096 字节到缓冲区，后续读取直接从内存拿）
```

### 默认缓冲区大小

```go
const defaultBufSize = 4096   // 4KB
```

也可以自定义：

```go
r := bufio.NewReaderSize(f, 64*1024)   // 64KB 缓冲区
```

------

## 四、`bufio.Reader` 的核心优势

### 优势 1：大量小读取的性能提升

```go
// 没有缓冲：读 1000 次，每次 1 字节
f, _ := os.Open("file.txt")
buf := make([]byte, 1)
for i := 0; i < 1000; i++ {
    f.Read(buf)   // 1000 次系统调用，极慢
}

// 有缓冲：读 1000 次，每次 1 字节
r := bufio.NewReader(f)
for i := 0; i < 1000; i++ {
    r.ReadByte()   // 只有第 1 次触发系统调用，后面 999 次从内存拿
}
```

**性能差距可达 100 倍以上**。

### 优势 2：提供额外的读取方法

`*os.File` 只有 `Read`、`ReadAt`、`Seek` 等基础方法，`bufio.Reader` 提供了很多便利方法：

| 方法               | 作用                            |
| ------------------ | ------------------------------- |
| `ReadByte()`       | 读一个字节                      |
| `ReadString('\n')` | 读到指定分隔符为止（按行读取）  |
| `ReadBytes('\n')`  | 同上，返回 `[]byte`             |
| `ReadLine()`       | 读一行（去掉换行符）            |
| `Peek(n)`          | **偷看** n 字节，不消耗         |
| `Discard(n)`       | 丢弃 n 字节                     |
| `ReadRune()`       | 读一个 UTF-8 字符               |
| `WriteTo(w)`       | 把剩余内容全部写到另一个 Writer |

------

## 五、`Peek(n)` 的核心特性：偷看不消耗

这是 `bufio.Reader` 最独特的方法：

```go
r4 := bufio.NewReader(f)

b4, _ := r4.Peek(5)
fmt.Println(string(b4))   // "hello"  ← 偷看到前 5 字节

b5, _ := r4.Peek(5)
fmt.Println(string(b5))   // "hello"  ← 再偷看，还是同样的内容！

// Peek 不移动读取位置，数据还在缓冲区里等着被读
```

**对比 `Read`**：

```go
r := bufio.NewReader(f)

b1, _ := r.Read(make([]byte, 5))
fmt.Println(string(b1))   // "hello"

b2, _ := r.Read(make([]byte, 5))
fmt.Println(string(b2))   // " worl"  ← 位置已经移动了
```

### `Peek` 的典型用途：解析前先看格式

```go
r := bufio.NewReader(f)

// 先偷看前 2 字节，判断文件类型
header, _ := r.Peek(2)
if string(header) == "PK" {
    fmt.Println("这是 ZIP 文件")
} else if string(header) == "\x89P" {
    fmt.Println("这是 PNG 文件")
}

// 判断完后，再正常读取整个文件
data, _ := io.ReadAll(r)
```

------

## 六、`bufio.Reader` 的常用方法示例

### 按行读取文件（最常用）

```go
f, _ := os.Open("file.txt")
defer f.Close()

r := bufio.NewReader(f)
for {
    line, err := r.ReadString('\n')
    if err == io.EOF {
        break
    }
    if err != nil {
        log.Fatal(err)
    }
    fmt.Print(line)   // line 包含换行符
}
```

**更简洁的写法（用 `bufio.Scanner`）**：

```go
scanner := bufio.NewScanner(f)
for scanner.Scan() {
    fmt.Println(scanner.Text())   // Text() 自动去掉换行符
}
```

### 读一个字节

```go
r := bufio.NewReader(f)
b, err := r.ReadByte()   // 读一个字节
r.UnreadByte()           // 退回去（Peek 做不到这个）
```

### 丢弃 n 字节

```go
r := bufio.NewReader(f)
r.Discard(10)   // 跳过前 10 字节
// 等价于 r.Seek(10, io.SeekCurrent)，但更语义化
```

------

## 七、`bufio.Writer`：写缓冲

对应的还有写缓冲：

```go
f, _ := os.Create("out.txt")
defer f.Close()

w := bufio.NewWriter(f)
w.WriteString("hello ")
w.WriteString("world")
w.Flush()   // ⚠️ 必须 Flush，否则数据还在缓冲区里没写进文件
```

**`Flush` 是关键**：

```go
// 危险：没有 Flush，数据可能丢失
w := bufio.NewWriter(f)
w.WriteString("hello")
// 程序结束，缓冲区里的 "hello" 没写进文件

// 正确
w := bufio.NewWriter(f)
defer w.Flush()   // 或者最后手动 Flush
w.WriteString("hello")
```

------

## 八、什么时候用 `bufio`

| 场景                         | 是否用 bufio                |
| ---------------------------- | --------------------------- |
| 按行读取文本文件             | ✅ 必须用                    |
| 大量小读取（逐字节、逐字段） | ✅ 性能提升巨大              |
| 需要 Peek 偷看数据           | ✅ 只有 bufio 提供           |
| 一次性读取整个文件           | ❌ 直接 `os.ReadFile` 更简单 |
| 大块读取（每次 4KB+）        | ❌ 缓冲意义不大              |

------

## 九、一句话记忆法

> **`bufio.NewReader` 给文件套了个 4KB 内存缓冲区，把零碎小读取合并成少量系统调用；`Peek(n)` 能偷看不消耗，是解析文件格式的利器。**

------

需要我讲讲 `bufio.Scanner` 和 `bufio.Reader` 的区别吗？按行读取文件时 `Scanner` 更简洁，但有大行限制（默认 64KB），处理超长行时会出问题。

# Go里面的零值和空值

**一句话总结：是**零值**（zero value），不是"空值"——Go 里没有"空值"这个概念，JSON 里缺失的字段会保持 Go 变量的零值，`json.Unmarshal`/`Decode` **不会**主动去动它。**

------

## 一、先明确术语：Go 里没有"空值"

| 语言       | 概念                   |
| ---------- | ---------------------- |
| Java / C#  | `null`                 |
| JavaScript | `null` / `undefined`   |
| **Go**     | **零值（zero value）** |

Go 的每个类型都有确定的零值：

| 类型                         | 零值             |
| ---------------------------- | ---------------- |
| `int`, `float64`             | `0`              |
| `string`                     | `""`（空字符串） |
| `bool`                       | `false`          |
| `[]T`, `map`, `chan`, `func` | `nil`            |
| `*T`（指针）                 | `nil`            |
| `struct`                     | 每个字段都是零值 |

------

## 二、核心规则：JSON 缺字段 → 保持零值

```go
type User struct {
    Name  string `json:"name"`
    Age   int    `json:"age"`
    Email string `json:"email"`
}

// JSON 里只有 name 和 age，没有 email
jsonData := []byte(`{"name": "Alice", "age": 25}`)

var u User
json.Unmarshal(jsonData, &u)

fmt.Printf("%+v\n", u)
// {Name:Alice Age:25 Email:}   ← Email 是零值 ""
```

**`Email` 是 `""`（空字符串），不是 `nil`，也不是什么"空值"**——因为 `string` 类型的零值就是 `""`。

------

## 三、各类型缺字段时的表现

```go
type Example struct {
    Str     string         `json:"str"`
    Num     int            `json:"num"`
    Float   float64        `json:"float"`
    Bool    bool           `json:"bool"`
    Slice   []int          `json:"slice"`
    Map     map[string]int `json:"map"`
    Ptr     *int           `json:"ptr"`
    Nested  struct{ X int } `json:"nested"`
}

// JSON 是空的 {}
json.Unmarshal([]byte(`{}`), &e)

// 结果：
// Str:    ""
// Num:    0
// Float:  0
// Bool:   false
// Slice:  nil
// Map:    nil
// Ptr:    nil
// Nested: {X:0}
```

------

## 四、关键陷阱：`Decode` 不会清空已有值

这是最容易踩的坑：

```go
type User struct {
    Name  string `json:"name"`
    Email string `json:"email"`
}

// 变量已经有值了
u := User{Name: "OldName", Email: "old@example.com"}

// JSON 里只有 name
json.Unmarshal([]byte(`{"name": "Alice"}`), &u)

fmt.Printf("%+v\n", u)
// {Name:Alice Email:old@example.com}   ← Email 保持原值！
```

**原因**：`Unmarshal`/`Decode` 只处理 JSON 里**存在**的字段，JSON 里没有的字段**根本不会被触碰**，保持变量原来的值。

### 正确做法：解析前用零值

```go
var u User   // 零值：{Name:"" Email:""}
json.Unmarshal([]byte(`{"name": "Alice"}`), &u)
// 结果：{Name:Alice Email:""}   ← 符合预期
```

------

## 五、如何区分"字段缺失"和"字段是零值"

这是实际开发中最常见的问题：

```go
type User struct {
    Name string `json:"name"`
    Age  int    `json:"age"`
}

// 情况 A：JSON 里没有 age
jsonA := []byte(`{"name": "Alice"}`)

// 情况 B：JSON 里 age 是 0
jsonB := []byte(`{"name": "Alice", "age": 0}`)

var a, b User
json.Unmarshal(jsonA, &a)   // {Name:Alice Age:0}
json.Unmarshal(jsonB, &b)   // {Name:Alice Age:0}

// 完全无法区分！
```

### 解决方案 1：用指针

```go
type User struct {
    Name string `json:"name"`
    Age  *int   `json:"age"`
}

var a, b User
json.Unmarshal(jsonA, &a)   // {Name:Alice Age:nil}      ← 字段缺失
json.Unmarshal(jsonB, &b)   // {Name:Alice Age:0x...}    ← 值是 0

if a.Age == nil {
    fmt.Println("age 字段不存在")
}
if b.Age != nil {
    fmt.Println("age 是", *b.Age)
}
```

**缺点**：用起来要解引用，容易 nil 指针 panic。

### 解决方案 2：用 `json.RawMessage`

```go
type User struct {
    Name string          `json:"name"`
    Age  json.RawMessage `json:"age"`
}

var u User
json.Unmarshal(jsonA, &u)

if u.Age == nil {
    fmt.Println("age 字段不存在")
} else {
    var age int
    json.Unmarshal(u.Age, &age)
    fmt.Println("age 是", age)
}
```

**优点**：延迟解析，能拿到原始 JSON 字节。

### 解决方案 3：先解析成 `map`

```go
var raw map[string]any
json.Unmarshal(jsonA, &raw)

if _, exists := raw["age"]; !exists {
    fmt.Println("age 字段不存在")
}
```

**缺点**：失去了结构体的类型安全。

### 解决方案 4：用 `omitempty` + 业务约定

```go
type User struct {
    Name string `json:"name"`
    Age  int    `json:"age,omitempty"`
}
```

**注意**：`omitempty` 只影响**编码**（`Marshal` 时零值字段会被省略），**不影响解码**。

------

## 六、`Decoder` 和 `Unmarshal` 行为一致

```go
// 两者行为完全一样
var u1 User
json.Unmarshal([]byte(`{"name":"Alice"}`), &u1)

var u2 User
json.NewDecoder(strings.NewReader(`{"name":"Alice"}`)).Decode(&u2)

// u1 == u2，Email 都是零值 ""
```

------

## 七、严格模式：禁止未知字段

如果你希望 JSON 里有结构体没定义的字段就报错：

```go
dec := json.NewDecoder(f)
dec.DisallowUnknownFields()   // 开启严格模式

var u User
err := dec.Decode(&u)
// 如果 JSON 里有 "phone" 但 User 没这个字段 → 报错
```

**注意**：这只管"JSON 多了字段"，不管"JSON 少了字段"。**Go 标准库没有"必须有某字段"的选项**，需要自己校验：

```go
type User struct {
    Name string `json:"name"`
    Age  int    `json:"age"`
}

func (u *User) Validate() error {
    if u.Name == "" {
        return errors.New("name 不能为空")
    }
    if u.Age == 0 {
        return errors.New("age 必须提供")
    }
    return nil
}

// 使用
var u User
if err := json.NewDecoder(f).Decode(&u); err != nil {
    return err
}
if err := u.Validate(); err != nil {
    return err
}
```

------

## 八、总结表

| 情况                    | 结果                                      |
| ----------------------- | ----------------------------------------- |
| JSON 缺字段，变量是零值 | 字段保持零值（`0`、`""`、`false`、`nil`） |
| JSON 缺字段，变量已有值 | **字段保持原值**（不会被清空！）          |
| JSON 字段是 `null`      | 指针/切片/map → `nil`；其他类型保持不变   |
| JSON 字段是 `0` / `""`  | 正常赋值（和"缺失"无法区分）              |
| 想区分"缺失"和"零值"    | 用指针 `*int` 或 `json.RawMessage`        |

------

## 九、一句话记忆法

> **JSON 缺字段 → Go 字段保持零值；但 `Unmarshal`/`Decode` 不会清空已有值，所以解析前一定要用 `var u User` 声明零值变量。想区分"缺失"和"零值"，用指针。**

------

需要我讲讲 `null` 在 JSON 解析时的特殊行为吗？`null` 和"字段缺失"在 Go 里的处理其实不一样，这是个容易混淆的点。

# 遮蔽

**遮蔽(shadowing)指：在内层作用域里重新使用了外层已有的名字，导致内层新声明的名字隐藏了外层的同名标识符。**

例如你的代码：

```go
type finding struct { ... }          // 外层作用域：finding 是类型

for _, finding := range findings {   // 循环变量也叫 finding，内层重新声明
    finding.Severity                 // 这里 finding 是变量(值)
}
```

在循环体内部，`finding` 现在是一个**值**，不再是类型。因此以下写法会编译失败：

```go
for _, finding := range findings {
    var x finding   // ❌ finding is not a type
}
```

报错会提示“finding 不是类型”；实际上，外层的 `finding` 类型被循环变量遮蔽了。

`kv` 同理：

```go
type kv struct{ host string; count int }
for _, kv := range kvs {
    fmt.Println(kv)   // kv 是变量
    // var x kv        // ❌ kv is not a type
}
```

**这不影响程序运行**：今天能编译、能跑，`go vet` 也不报错。但存在两个代价：

1. **可读性**：读循环体时，`kv` 和 `kv{...}` 看起来像同一个名字，读者需要先判断这里用的是类型还是值。
2. **容易出错**：例如在循环体里写 `var x kv`，会直接编译失败；改用 `finding{item.Host, ...}` 也会被工具误读。

## 更典型的遮蔽问题

包名被变量名遮蔽时问题更明显：

```go
json := loadSomething()       // 把 json 这个包名遮蔽了
json.Unmarshal(data, &v)      // ❌ json.Unmarshal undefined (json is a variable)
```

## 遮蔽并不一定是坏事

Go 常用的写法本身就会发生遮蔽：

```go
if err := f(); err != nil {   // 这里的 err 也会遮蔽外层的 err
    return err
}
```

这种做法是惯例，语义清楚，也没有遮蔽有用的标识符。因此，判断标准是：遮蔽后是否妨碍当前作用域使用外层的那个名字，或让代码更难读。当前完全允许这样做，但不够整洁，所以可以修改。

## 修改方式

循环变量改用简短名称，类型名使用大驼峰形式：

```go
for _, item := range findings { ... }
for _, item := range kvs { ... }
```

顺带把 `type finding` 改成 `type Finding`（类型名使用大驼峰，这是 Go 的惯例），这样循环里的 `finding` 就不会让人误以为它指向类型。

如果要检查这类问题，可以使用 `staticcheck` 或 `shadow` 分析器；它们能报出 `declaration of "x" shadows declaration at ...`。现在不必安装，等代码量大了再说。

# flag的以后使用方法,gofmt

三个问题分别针对「能跑就行」和「别人/以后也能用」，都是后面会补的工程习惯。逐条说明。

---

## 1. 文件名写死

`os.Open("findings.json")` 中的 `"findings.json"` 是写死的：工具只能读当前目录下的这一个文件，换文件就必须改代码并重新编译。

`-min` 已经是参数，文件名也可照此处理：

```go
func run() error {
    minSeverityFlag := flag.String("min", "low", "严重级别")
    file := flag.String("file", "findings.json", "要分析的 JSON 文件")   // ← 新增
    flag.Parse()

    f, err := os.Open(*file)   // ← 用 *file 取值
```

**`flag.String` 返回的是 `*string`，不是 `string`**，所以要用 `*file` 取值；`-min` 的 `*minSeverityFlag` 同理。默认值仍是 `"findings.json"`，所以 `go run .` 的行为不变。

细节：

- **工具换参数后，默认值不应变**；不传 `-file` 时的行为要保持兼容。
- **`os.Open` 的相对路径相对于运行时的当前目录**，不是相对于 `.go` 文件所在目录。`go run .` 时当前目录是执行命令的目录。昨天在临时目录中测试“文件不存在”，就是这个原因。
- 两个 flag 可以连用：`go run . -min=high -file other.json`。
- 现在不必改：本工具已固定使用这个文件名，收益不大；知道加一个 flag 需要改三行即可。

---

## 2. `gofmt -l .` 输出 `CLI.go`

gofmt 是 Go 自带的格式化工具，其规则固定，不按个人喜好调整。执行 `gofmt -w .` 后，所有 Go 代码都会变成同一种格式：空格数、import 顺序、对齐方式、是否保留空行都有统一答案。

```bash
gofmt -l .     # 列出"格式不对"的文件 → 我这边输出 CLI.go
gofmt -w .     # 原地改好
go fmt ./...   # 等价于 gofmt,更 Go 一点
```

你的文件格式问题包括：

1. **import 没排序**：`errors`、`slices`、`cmp`、`flag` 混在标准库块中。go fmt 会按字母顺序排列为 `"cmp" "encoding/json" "errors" "flag" "fmt" "os" "slices"`。
2. **`if 	err := run()` 中间多了一个 Tab**。
3. **`switch{` 没空格**，应为 `switch {`。
4. **结构体字段 `Host     string` 的对齐**：我上次执行过一次 gofmt，这次又出现，可能是新写了代码。
5. **空行过多**：`run()` 中有三处连续空行。

**为什么重要**：Go 代码库几乎都经过 gofmt 检查；提交未经格式化的代码，diff 会因空格变化而显得杂乱，也不利于他人阅读。面试官查看仓库代码时，这属于最直观的“工程习惯”信号。

**提交前运行一次 `gofmt -w .` 即可**；VS Code 安装 Go 插件后，勾选 `editor.formatOnSave`，保存时就会自动格式化。

---

## 3. `run()` 里调 `flag.Parse()` 的全局状态

`flag` 包维护包级全局对象 `flag.CommandLine`，所有 `flag.String(...)`、`flag.Parse()` 都作用在它上面。后果是：

**整个进程只能解析一轮 flag**；第二次调用 `flag.String("min", ...)` 会**重复注册参数并直接 panic**：

```
flag redefined: min
panic: flag redefined: min
```

**最大风险在写测试时**。`go test` 会先调用 `flag.Parse()` 解析自己的参数（如 `-run`、`-v`），若 `run()` 又在测试里被调用，两套参数会冲突。你连续 `go test` 两次，或用一个测试运行三种 `-min` 分支，第二次就会触发上述报错或得到难以理解的结果。

**切换方案（写测试时再改）**：

```go
func run(args []string) error {
    fs := flag.NewFlagSet("go-cli", flag.ContinueOnError)
    minSeverityFlag := fs.String("min", "low", "严重级别")
    file := fs.String("file", "findings.json", "要分析的 JSON 文件")
    if err := fs.Parse(args); err != nil {
        return err
    }
    ...
}
```

```go
func main() {
    if err := run(os.Args[1:]); err != nil {
        ...
        os.Exit(1)
    }
}
```

两点说明：

| 项         | `flag.CommandLine`(现在用的)         | `flag.NewFlagSet`(以后)                     |
| ---------- | ------------------------------------ | ------------------------------------------- |
| 作用域     | 整个进程共享                         | 函数内私有,可重复调用                       |
| 参数写错时 | `flag` 包自己打印用法并 `os.Exit(2)` | **返回一个 error**,由你的 `main` 统一处理   |
| 测试       | 会与 `go test` 的标志冲突            | 可 `run([]string{"-min", "high"})` 直接调用 |
| 什么时候   | 现在够用                             | **第一次写 `go test` 时**                   |

> `flag.ContinueOnError` 是重点：默认 `ExitOnError` 会直接终止进程，绕过你在 `main` 里的 `switch { errors.Is ... os.Exit(1) }` 这套精心写的错误处理。参数解析的错误也要走同一条路径。

---

## 一句话总结

| 项                  | 现在                    | 以后                                             |
| ------------------- | ----------------------- | ------------------------------------------------ |
| 文件名写死          | 可以                    | 加 `-file` flag,3 行                             |
| 没有 gofmt          | **提交前 `gofmt -w .`** | 编辑器保存自动格式化                             |
| `flag.Parse()` 全局 | 可以                    | 写测试前换 `flag.NewFlagSet` + `ContinueOnError` |

这三条都不算“写错了”，属于“能跑”和“别人愿意看”之间的差距。今天先改昨天那三个 P0（退出码、`-min` 过滤、非法值），这几个放一放。