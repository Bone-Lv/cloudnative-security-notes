# Go 笔记目录

> 这里原来有 15 篇 `.md` 平铺在一起,2026-12-23 按学习阶段整理成 5 个文件夹。
> **读的顺序:** `01 → 02 → 03`;`04` 是项目实战记录,`05` 是随用随查的参考。图片统一放在 [`assets/`](assets/),各子目录文章里用 `../assets/...` 引用。

## 01-基础语法

从安装到能写小工具之前的基础。

| 文件 | 内容 |
|---|---|
| [简介.md](01-基础语法/简介.md) | Go 的安装、IDE、语言简介 |
| [基础.md](01-基础语法/基础.md) | 变量/常量、函数返回值、函数作参数、import 别名/匿名导包、指针、defer、Slice 等语法笔记 |
| [init.md](01-基础语法/init.md) | Linux/Windows 下的项目目录习惯、`go mod init`、入口文件、标准项目结构 |
| [GoModule.md](01-基础语法/GoModule.md) | GOPATH 的弊端、Go Module 工作流、`go.mod`/`go.sum`、`go get` 变化、GOPROXY、版本升级、`go.work`、vendor |

## 02-并发与错误处理

Go 的并发模型、并发工具速查,以及 error 体系。

| 文件 | 内容 |
|---|---|
| [并发.md](02-并发与错误处理/并发.md) | 单进程/并发概念、GMP、goroutine、channel(含缓冲/关闭/range)等学习笔记 |
| [Go并发收尾-速查.md](02-并发与错误处理/Go并发收尾-速查.md) | `WaitGroup`、`Mutex`、data race、`go run -race`、`select` 超时、`context` 取消速查 |
| [Go并发验收与context超时-第三课.md](02-并发与错误处理/Go并发验收与context超时-第三课.md) | `http.Get` 的 `http.Response`(StatusCode/Header/Body)、goroutine 收齐结果、`start` channel、`context.WithTimeout`、`errors.Is`/`%w` |
| [Go错误处理-速查.md](02-并发与错误处理/Go错误处理-速查.md) | error 接口、`errors.Is`/`errors.As`、`fmt.Errorf("%w")`、panic 与错误的区别、常见坑 |

## 03-HTTP服务

W3 主线:从 `net/http` 到能 `docker run` 的 findings 服务。按课次顺序读。

| 文件 | 内容 |
|---|---|
| [GoHTTP服务-第一课.md](03-HTTP服务/GoHTTP服务-第一课.md) | `net/http`、`ServeMux`、Handler 签名、JSON 响应、405、读取 findings.json;`GET /health`、`GET /findings` |
| [GoHTTP服务-第二课-查询参数与统计.md](03-HTTP服务/GoHTTP服务-第二课-查询参数与统计.md) | `r.URL.Query()`、`strconv.Atoi`、400 校验、`min`/`host`/`port` 过滤、nil slice → `null` 坑、`/stats` 统计与排序 |
| [GoHTTP服务-第三课-POST写入与Mutex.md](03-HTTP服务/GoHTTP服务-第三课-POST写入与Mutex.md) | 内存共享 `allFindings`、`sync.Mutex`、锁内快照、`POST /findings` 解码/校验/201、405 方法分发 |
| [GoHTTP服务-第四课-错误处理与Dockerfile.md](03-HTTP服务/GoHTTP服务-第四课-错误处理与Dockerfile.md) | 统一 JSON 错误 `{"error":"..."}`、`writeJSON`/`writeError`、404/405+Allow、`http.MaxBytesReader`→413、README 写法、多阶段 Dockerfile |
| [GoHTTP服务-第五课-容器构建与验收.md](03-HTTP服务/GoHTTP服务-第五课-容器构建与验收.md) | 在 Linux VM 里 `docker build`/`docker run`、端口映射、容器内 curl 验收、非 root/重启数据重置、AI 对抗性审查模板 |

> 服务实现在 [`code/findings-api`](../../code/findings-api/);同名的部分教程在 `notes/findings-api/` 也有一份副本,查笔记以本目录为准。

## 04-项目实战

边做边记的项目笔记;属于生产层,遇到忘了查。

| 文件 | 内容 |
|---|---|
| [GO-CLI.md](04-项目实战/GO-CLI.md) | Go-CLI 项目里的 json 编解码、`os.Open`、`bufio`、文件读取、错误处理等笔记与踩坑 |

## 05-参考资料

| 文件 | 内容 |
|---|---|
| [Effective-Go-中英双语.md](05-参考资料/Effective-Go-中英双语.md) | Effective Go 中英双语合订;**当字典查,不要从头背**(上游:https://github.com/gqcn/effective-go-zh-en ) |

## 维护约定

- 新笔记放进对应编号文件夹,并在本页对应表格加一行。
- 图片仍统一放 `assets/`,子目录里的 Markdown 用 `../assets/图片名` 引用;原文件里的 `assets/` 已批量改好。
- 跨文件链接用相对路径(例如 `../02-并发与错误处理/Go错误处理-速查.md`),避免以后移动目录时断链。
- 与具体项目实现绑定的记录(验收、踩坑、复查)放 `04-项目实战/` 或对应项目目录,不要把命令输出堆在基础语法里。
