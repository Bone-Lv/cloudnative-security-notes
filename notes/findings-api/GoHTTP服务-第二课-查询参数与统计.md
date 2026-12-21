# Go HTTP 服务第二课:查询参数过滤 + `/stats` 统计接口(W3 Day2)

> 这是 W3 Day2 的配套教程,前置是第一课(`GET /health`、`GET /findings` 返回 JSON、POST→405)。今天只改 `code/findings-api`,只用标准库;**不碰 POST 请求体、Dockerfile、Gin、数据库**。
> 今天真正新的东西只有三样:`r.URL.Query()` 从 URL 读参数、`strconv.Atoi` 把字符串转成整数、用 **400** 区分"客户端传错了"和 **500** "服务端自己坏了"。
> 主线:把 Go-CLI 的**过滤 + 统计**逻辑搬进 HTTP 接口。

---

## 0. 今天的 API 契约(先看这个,写完照着验)

### `GET /findings`——新增 3 个可选的查询参数

| 参数 | 类型 / 取值 | 默认 | 含义 |
|---|---|---|---|
| `min` | `low` / `medium` / `high` | `low` | **最低级别**:只返回该级别及以上的 findings(和 Go-CLI 的 `-min` 一样) |
| `host` | 字符串 | 不传 = 不过滤 | 主机**精确匹配** |
| `port` | 整数 1–65535 | 不传 = 不过滤 | 端口**精确匹配** |

- 三个参数可以同时传,**同时满足才留下(AND)**。
- **参数非法 → `400 Bad Request`**:`min` 不在三档里;`port` 不是整数(如 `abc`)、或不在 1–65535。用 `http.Error(w, "原因", http.StatusBadRequest)` 返回纯文本即可。
- **没有任何匹配 → 仍然是 `200`**,body 必须是 `[]`,**不能是 `null`**。
- 不带参数的 `/findings` 行为和 Day1 完全一样(5 条)。

### `GET /stats`——新增统计接口

不带参数,统计全部 findings。`200` + `Content-Type: application/json`,body 形如:

```json
{
  "total": 5,
  "unique_cve": 3,
  "by_severity": { "high": 2, "medium": 2, "low": 1 },
  "by_host": [
    { "host": "10.0.0.1", "count": 3 },
    { "host": "10.0.0.2", "count": 1 },
    { "host": "10.0.0.3", "count": 1 }
  ]
}
```

| 字段 | 怎么算 |
|---|---|
| `total` | 总条数 |
| `unique_cve` | 非空 `cve` 去重后的个数(`cve == ""` 不算,和 CLI 一样) |
| `by_severity` | 每个级别各几条;**三个 key 永远都在**,没有的给 0 |
| `by_host` | 每台主机各几条;数组顺序:**count 降序,count 相同按 host 升序**(和 CLI 一样) |

> 实际 `json.NewEncoder` 输出的是紧凑一行,而且 map 的 key 会按字母序排成 `high`、`low`、`medium`——**JSON 对象不讲究 key 顺序**,别拿字符串逐字比对。

`POST /stats` 同样要 **405**;`POST /findings?min=high` 仍然是 **405**(先查方法,再看参数)。

---

## 1. 查询参数在哪:`r.URL.Query()`

一个带参数的请求:

```
GET /findings?min=high&host=10.0.0.1 HTTP/1.1
               └────── query string ──────┘
```

- `r.URL.Path` 仍然是 `"/findings"`——**query 不参与路由**,所以 `mux.HandleFunc("/findings", findings)` 不用改,加了参数照样进同一个 handler。
- query 部分被 `net/http` 解析进 `r.URL.Query()`,类型是 `url.Values`(`map[string][]string`)。用 `.Get(name)` 取第一个值:

```go
q := r.URL.Query()
min := q.Get("min")    // 传了 high 就是 "high";没传就是 ""
host := q.Get("host")  // 没传就是 ""
```

`.Get` **只给你一个字符串**——它不会帮你判断 `high` 合不合法,也不会把 `"22"` 变成整数。**校验和转换都要自己写。**

> 同一个名字可能出现多次(`?port=22&port=80`),`Get` 只取第一个。今天的契约不处理多值,知道这回事就行。

---

## 2. 校验:`min` 查表,`port` 用 `strconv.Atoi`

### 2.1 `min`:当成等级序号

```go
var severityOrder = []string{"low", "medium", "high"}

min := q.Get("min")
if min == "" {
	min = "low" // 默认值:不传等于 low,全部返回
}
minRank := slices.Index(severityOrder, min)
if minRank < 0 {
	http.Error(w, "invalid min: use low, medium or high", http.StatusBadRequest)
	return
}
```

- `slices.Index` 找到返回下标(`low`=0/`medium`=1/`high`=2),**找不到返回 -1**。这正是 Go-CLI 里用过的写法。
- "该级别及以上"就是 `数据的 rank >= minRank`:`min=medium` 留下 medium 和 high。
- `minRank < 0` 就是非法值(`urgent`、`HIGH` 等),直接 400,**`return` 不能忘**。

### 2.2 `port`:字符串 → int

```go
port := 0 // 0 表示"没传 port,不过滤"
if s := q.Get("port"); s != "" {
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 || n > 65535 {
		http.Error(w, "invalid port", http.StatusBadRequest)
		return
	}
	port = n
}
```

- `strconv.Atoi("22")` → `22, nil`;`strconv.Atoi("abc")` → 错误;**要检查 `err`**。
- **先判 `s != ""`** 再 `Atoi`:不传 port 时 `q.Get` 返回 `""`,`Atoi("")` 会报错,不能把"没传"当"传错了"。
- 用一个 `port := 0` 做哨兵:数据里合法端口都 ≥1,所以 `port != 0` 就说明真的传了。

### 2.3 400 和 500 是两种错

| 状态码 | 谁的错 | 例子 |
|---|---|---|
| **400 Bad Request** | 客户端传错了 | `min=urgent`、`port=abc`、`port=70000` |
| **405 Method Not Allowed** | 客户端用了错的方法 | `POST /stats` |
| **500 Internal Server Error** | 服务端自己坏了 | `findings.json` 打不开 / 解析失败 |

**所有参数校验都要在写 JSON 之前做完**:一旦 `Encode` 开始写 body,状态码就改不了了,再 `http.Error` 只会得到 "superfluous response.WriteHeader" 和坏响应。

---

## 3. 过滤:一个 `for` + 三个 `continue`

把"要不要留下"写成三个互不相关的条件,任何一个不满足就跳过:

```go
func filterFindings(list []Finding, minRank int, host string, port int) []Finding {
	out := make([]Finding, 0) // ← 注意这里,不是 var out []Finding
	for _, f := range list {
		idx := slices.Index(severityOrder, f.Severity)
		if idx < minRank { // 不够级别(数据里未知级别 idx=-1 也会在这里被跳过)
			continue
		}
		if host != "" && f.Host != host {
			continue
		}
		if port != 0 && f.Port != port {
			continue
		}
		out = append(out, f)
	}
	return out
}
```

然后在 `findings` handler 里:校验完参数 → `LoadFindings` → `filterFindings(...)` → 设 header → `Encode(out)`。

### 一个必须记住的小坑:nil slice 会变 `null`

```go
var a []Finding          // nil 切片
b := make([]Finding, 0)  // 空切片,len=0,但不是 nil
```

`json` 编码时 **nil 切片 → `null`**,**非 nil 空切片 → `[]`**。过滤后一条都不剩时,`var out []Finding` 会让客户端拿到 `null`,破坏"返回数组"的契约。所以用 `make([]Finding, 0)`(或 `[]Finding{}`)。同理:`by_host` 没有主机时也要是 `[]`。

---

## 4. `/stats`:把 CLI 的统计搬过来

建议新建 `stats.go`,在 `main.go` 里注册一行 `mux.HandleFunc("/stats", stats)`。流程是:**查方法 → 读文件 → 聚合 → 排序 → 写 JSON**。

### 4.1 聚合:三个"计数器"

```go
unique := make(map[string]struct{}) // set 写法,CLI 的 CVEMap 你还记得
bySeverity := map[string]int{"high": 0, "medium": 0, "low": 0}
byHost := make(map[string]int)

for _, f := range list {
	if f.CVE != "" {
		unique[f.CVE] = struct{}{}
	}
	bySeverity[f.Severity]++
	byHost[f.Host]++
}
```

- `map[string]struct{}{}` 做集合:只关心"在不在",`struct{}` 不占空间。
- `bySeverity` **先塞好三个 key 为 0**——这样即使某个级别一条都没有,JSON 里也有 `"low":0`;直接 `map[string]int{}` 再 `++` 就只会有出现过的 key。
- 这里的统计是**全量**,不带过滤参数。

### 4.2 `by_host` 要排序:map 遍历顺序是随机的

先把 map 转成切片,再用 `slices.SortFunc`(CLI 里用过,配 `cmp.Compare`):

```go
type hostCount struct {
	Host  string `json:"host"`
	Count int    `json:"count"`
}

counts := make([]hostCount, 0, len(byHost))
for host, n := range byHost {
	counts = append(counts, hostCount{Host: host, Count: n})
}
slices.SortFunc(counts, func(a, b hostCount) int {
	if c := cmp.Compare(b.Count, a.Count); c != 0 { // 次数降序
		return c
	}
	return cmp.Compare(a.Host, b.Host) // 次数相同,host 升序
})
```

对当前数据:10.0.0.1 有 3 条排第一;10.0.0.2 和 10.0.0.3 各 1 条,按 host 升序 → .2 在前。**只按 count 排序的话,后两个的顺序每次可能不一样。**

### 4.3 响应结构体

```go
type statsResponse struct {
	Total      int            `json:"total"`
	UniqueCVE  int            `json:"unique_cve"`
	BySeverity map[string]int `json:"by_severity"`
	ByHost     []hostCount    `json:"by_host"`
}
```

用 struct + json tag 规定字段名,和 `Finding` 一样。填值:

```go
resp := statsResponse{
	Total:      len(list),
	UniqueCVE:  len(unique),
	BySeverity: bySeverity,
	ByHost:     counts,
}
w.Header().Set("Content-Type", "application/json")
json.NewEncoder(w).Encode(resp)
```

`stats` handler 同样要:先 `if r.Method != http.MethodGet` → 405 + `return`;`LoadFindings` 出错 → log + 500 + `return`(照抄 `findings` 的错误处理就行)。

---

## 5. 怎么验收(终端 1 `go run .`,终端 2 在 `code/findings-api` 目录)

```powershell
$base = "http://localhost:8080"
curl.exe -i "$base/findings?min=high"
curl.exe -i "$base/findings?min=medium"
curl.exe -i "$base/findings?host=10.0.0.1"
curl.exe -i "$base/findings?host=10.0.0.1&port=22"
curl.exe -i "$base/findings?min=high&host=10.0.0.2"
curl.exe -i "$base/findings?port=22"
curl.exe -i "$base/findings?min=urgent"
curl.exe -i "$base/findings?port=abc"
curl.exe -i "$base/findings?port=70000"
curl.exe -i "$base/findings?host=10.0.0.9"
curl.exe -i "$base/stats"
curl.exe -i -X POST "$base/stats"
curl.exe -i http://localhost:8080/findings
```

| 请求 | 期望 |
|---|---|
| `?min=high` | 200,2 条(10.0.0.1:22、10.0.0.2:22) |
| `?min=medium` | 200,4 条(只剩 low 的 10.0.0.1:443 被排除) |
| `?host=10.0.0.1` | 200,3 条 |
| `?host=10.0.0.1&port=22` | 200,1 条 |
| `?min=high&host=10.0.0.2` | 200,1 条(10.0.0.2:22) |
| `?port=22` | 200,2 条 |
| `?min=urgent` | **400**(纯文本错误 body,不是 JSON 数组) |
| `?port=abc` | **400** |
| `?port=70000` | **400** |
| `?host=10.0.0.9` | **200**,body 恰好是 `[]` |
| `/stats` | 200:total=5,unique_cve=3,high=2/medium=2/low=1,by_host 顺序 10.0.0.1(3)、10.0.0.2(1)、10.0.0.3(1) |
| `POST /stats` | **405** |
| 不带参数 `/findings` | 200,5 条(没被改坏) |

**用 PowerShell 看数字比肉眼数 JSON 靠谱:**

```powershell
(curl.exe -s "$base/findings?min=high" | ConvertFrom-Json).Count   # 2
$s = curl.exe -s "$base/stats" | ConvertFrom-Json
$s.total            # 5
$s.unique_cve       # 3
$s.by_severity.high # 2
$s.by_host | Format-Table
```

**收尾检查(在 `findings-api` 目录):**

```powershell
gofmt -l .      # 无输出;有就 gofmt -w .
go vet ./...    # 无输出
go build ./...
```

做完在 `今日.md`「本周已完成」记一行,例如:`12/21 晚 W3 Day2 提前:?min/?host/?port 过滤 + /stats;四类用例通过,用时 __min`。

---

## 6. 常见错误对照

| 现象 | 原因 / 修法 |
|---|---|
| PowerShell 报 `&` 相关错误 | URL 里有 `&`,**整条 URL 必须加双引号**;`cmd` 里也一样 |
| 查 `?port=22` 返回 400 | `Atoi("")` 报错——忘了先判 `s != ""` 再转换 |
| `port=abc` 没报 400 反而 500 或 0 条 | 没检查 `Atoi` 的 `err`,或者把非法值当成 0 继续过滤 |
| 无匹配时 body 是 `null` | 用了 `var out []Finding`;改成 `make([]Finding, 0)` |
| `/stats` 404 | 忘了 `mux.HandleFunc("/stats", stats)`;或注册在了另一个 mux 上 |
| 错误信息里冒出 `superfluous response.WriteHeader` | `http.Error` 之后没 `return`,继续写了 JSON |
| `by_host` 顺序不稳定 | 没排序,或只按 count 排,没加同数量的 host 升序 |
| 某个级别没有时 `/stats` 少了那个 key | `bySeverity` 没预先初始化三个 key 为 0 |
| `?min=medium` 把 low 也返回了 | 比较方向写反了,应是 `idx < minRank` 才跳过 |
| POST 带参数仍返回 200 | 方法检查在参数之后,或忘了 `return` |

---

## 7. 自测(能答出来再做下一课)

1. `r.URL.Query()` 返回什么类型?`.Get("port")` 返回什么?没传时是什么?
2. `strconv.Atoi("22")` 和 `strconv.Atoi("abc")` 分别返回什么?为什么必须检查 `err`?
3. 为什么无匹配时要用 `make([]Finding, 0)` 而不是 `var out []Finding`?
4. 举一个该返回 400 的例子、一个该返回 500 的例子。
5. 不带参数的 `/findings` 为什么和带 `?min=low` 等价?
6. 为什么 `by_host` 必须排序?不排序会怎样?
7. 为什么给 `/findings` 加 query 参数不需要重新注册路由?
8. (选做)如果还想加一个精确的 `?severity=high`,在现在的 `filterFindings` 里要动哪两处?

<details>
<summary>参考答案</summary>

1. `url.Values`(本质上 `map[string][]string`);`.Get` 返回 `string`,同名多个只取第一个;没传是 `""`。
2. `"22"` → `22, nil`;`"abc"` → `0, 非 nil error`。不检查 `err` 就会把非法输入当端口 0,返回错误结果而不是 400。
3. nil 切片编成 JSON 是 `null`,非 nil 空切片是 `[]`;接口契约要求数组。
4. 400:`min=urgent` 或 `port=abc`(客户端传错);500:`findings.json` 读不到或解析失败(服务端问题)。
5. `min` 默认 `low`,rank=0;所有已知级别 rank 都 ≥0,全部留下。
6. map 的遍历顺序在 Go 里是随机的;不排序输出顺序每次可能不同,而且无法满足"count 降序、count 相同 host 升序"的契约。
7. ServeMux 用 `r.URL.Path` 匹配路由;query string 不在 path 里,同一个 `/findings` 路由照样命中。
8. 在解析 `min` 的附近读 `severity := q.Get("severity")`,非空时校验它在 `severityOrder` 里(否则 400),并作为参数传进 `filterFindings`;循环里加 `if severity != "" && f.Severity != severity { continue }`。

</details>

---

## 8. 做到什么算完(清单)

- [x] `GET /findings` 支持 `min` / `host` / `port`,可组合,结果正确(上表 6 条过滤用例全对)
- [x] `GET /stats` 返回 `total`、`unique_cve`、`by_severity`、`by_host`,数值与顺序正确
- [x] 非法参数返回 400;`POST /stats` 返回 405;无匹配返回 `200 []`
- [x] 不带参数的 `/findings`、`/health` 仍然正常
- [x] `gofmt -l .`、`go vet ./...`、`go build ./...` 通过
- [x] 记一行到 `今日.md`「本周已完成」

> 今天的范围就到这里。**POST `/findings`、请求体校验、Mutex 是明天 Day3 的事,别提前写。**
