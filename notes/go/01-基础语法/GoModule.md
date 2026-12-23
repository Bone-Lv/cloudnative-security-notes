# GoPath的弊端

![image-20261217130723032](../assets/image-20261217130723032.png)

![image-20261217131451867](../assets/image-20261217131451867.png)

# GoModule

![image-20261217131556136](../assets/image-20261217131556136.png)

## 环境变量

![image-20261217131605060](../assets/image-20261217131605060.png)

![image-20261217131950824](../assets/image-20261217131950824.png)

![image-20261217132059594](../assets/image-20261217132059594.png)

> `direct`:如果代理地址拉取不到的话,就去官方源拉取

![image-20261217132832186](../assets/image-20261217132832186.png)

> 设置了GOPROXY的话就不用再进行设置了,会用GOPROXY进行校验

![image-20261217132817497](../assets/image-20261217132817497.png)

![image-20261217133312954](../assets/image-20261217133312954.png)

> 这里用了GOPRIVATE指定的网址,如果访问它的话就不会走GOPROXY和GOSUMDB

![image-20261217133626390](../assets/image-20261217133626390.png)

## 以前的初始化方式

![image-20261217140044675](../assets/image-20261217140044675.png)

![image-20261217135938690](../assets/image-20261217135938690.png)

> 1. 现在的版本都是用`go mod tidy`会自动根据import帮你导包
> 2. 了解一下这个`go.sum`

![image-20261217140531104](../assets/image-20261217140531104.png)

> 用`go mod edit -replace`可以修改包的版本



# 现在主流的使用方法

现在的主流做法已经**完全不需要设置任何环境变量**了，核心就是三个文件 + 几个命令。

------

### 一、 标准工作流（90% 场景够用）

#### 第 1 步：初始化模块

```bash
mkdir myproject && cd myproject
go mod init github.com/yourname/myproject
```

**模块路径的命名规则**：

- 要发布到 GitHub：用完整仓库地址 `github.com/user/repo`
- 公司内部项目：用内部域名 `corp.example.com/project`
- 纯本地练习：随便写 `myproject` 也行

生成 `go.mod`：

```go
module github.com/yourname/myproject

go 1.25
```

#### 第 2 步：写代码，直接 import

```go
package main

import (
    "github.com/gin-gonic/gin"
)

func main() {
    r := gin.Default()
    r.Run()
}
```

**关键变化**：现在**不需要手动 `go get`**，直接写 import 就行。

#### 第 3 步：整理依赖

```bash
go mod tidy
```

这一条命令会：

- 扫描所有 `.go` 文件（包括 `_test.go`）
- 自动下载缺失的依赖
- 移除代码里已经不再使用的依赖
- 生成/更新 `go.sum`

**`go mod tidy` 是现在最核心的命令**，几乎替代了老教程里的 `go get`。

------

### 二、 `go get` 的行为变化（老教程最大的坑）

| 版本           | `go get` 的行为                         |
| -------------- | --------------------------------------- |
| Go 1.15 及之前 | 下载依赖 + 自动写入 `go.mod`            |
| **Go 1.16+**   | **只下载，不改 `go.mod`**（除非加参数） |

**现在 `go get` 主要用于「升级版本」，不是「添加依赖」**：

```bash
# 升级到最新补丁版本
go get github.com/gin-gonic/gin

# 升级到最新小版本
go get github.com/gin-gonic/gin@minor

# 升级到最新版（含大版本）
go get github.com/gin-gonic/gin@latest

# 锁定到指定版本
go get github.com/gin-gonic/gin@v1.9.1
```

**日常添加依赖的正确姿势**：写 import → `go mod tidy`。

------

### 三、 两个核心文件

#### `go.mod`（要提交到 Git）

```go
module github.com/yourname/myproject

go 1.25

require (
    github.com/gin-gonic/gin v1.9.1        // 直接依赖
    github.com/go-redis/redis/v8 v8.11.5   // 直接依赖
)

require (
    github.com/bytedance/sonic v1.9.1 // indirect  ← 间接依赖
    github.com/goccy/go-json v0.10.2  // indirect
)

replace github.com/xxx/yyy => ../local/yyy  // 本地替换（调试用）
```

**`indirect` 标记**：表示这是依赖的依赖，不是你代码直接 import 的。

#### `go.sum`（也要提交到 Git）

记录每个依赖的哈希值，防止依赖被篡改。**不要手动改，不要加到 `.gitignore`**。

------

### 四、 国内必配：GOPROXY

这是现在唯一需要手动设置的东西：

```bash
# 设置国内代理（七牛云维护）
go env -w GOPROXY=https://goproxy.cn,direct

# 私有仓库不走代理
go env -w GOPRIVATE=*.corp.example.com,git.internal.com

# 验证
go env GOPROXY
```

**`direct` 的含义**：代理找不到的模块，直接走 Git 拉取。

------

### 五、 进阶：`go work`（多模块联调）

这是 Go 1.18 引入的新特性，解决「本地多个模块互相依赖」的痛点。

**场景**：你在开发 `myproject`，同时也在改它依赖的 `mylib`，不想每次都发版。

**老办法**（用 `replace`）：

```go
// go.mod
replace github.com/you/mylib => ../mylib
```

缺点：容易忘记删掉，提交上去会污染别人的构建。

**新办法**（`go work`）：

```bash
# 在项目根目录创建 workspace
go work init ./myproject ./mylib
```

生成 `go.work`：

```go
go 1.25

use (
    ./myproject
    ./mylib
)
```

**优势**：

- `go.work` **加到 `.gitignore`**，不影响别人
- 本地开发时自动使用本地版本的 `mylib`
- 不需要改任何 `go.mod`

**常用命令**：

```bash
go work init ./mod1 ./mod2   # 创建
go work use ./mod3           # 追加模块
go work edit -dropuse ./mod1 # 移除
go work sync                 # 同步依赖版本
```

------

### 六、 进阶：`vendor`（离线构建）

把依赖源码复制到项目里，构建时不访问网络：

```bash
go mod vendor
```

生成 `vendor/` 目录，里面有所有依赖的源码。

**什么时候用**：

- CI/CD 环境网络受限
- 公司要求依赖必须可审计
- 需要完全离线的可复现构建

**什么时候不用**：

- 普通开源项目（Go 的模块代理和校验数据库已经够可靠）
- 项目体积会显著变大

**注意**：一旦存在 `vendor/` 目录，Go 会**自动启用 `-mod=vendor`**，构建时不再读模块缓存。

------

### 七、 常用命令速查

```bash
# 依赖管理
go mod init <path>      # 初始化模块
go mod tidy             # 整理依赖（最常用）
go mod download         # 下载所有依赖到本地缓存
go mod verify           # 校验依赖完整性
go mod vendor           # 生成 vendor 目录
go mod graph            # 打印依赖关系图
go mod why <pkg>        # 解释为什么需要某个依赖
go mod edit -replace    # 修改 go.mod（脚本友好）

# 版本升级
go list -m -u all       # 列出所有可升级的依赖
go get -u ./...         # 升级所有依赖（谨慎使用）

# 清理缓存
go clean -modcache      # 清空模块缓存（慎用）
```

------

### 八、 完整实战示例

```bash
# 1. 配置代理（只需一次）
go env -w GOPROXY=https://goproxy.cn,direct

# 2. 创建项目
mkdir demo && cd demo
go mod init github.com/yourname/demo

# 3. 写代码
cat > main.go << 'EOF'
package main

import "github.com/gin-gonic/gin"

func main() {
    r := gin.Default()
    r.GET("/ping", func(c *gin.Context) {
        c.JSON(200, gin.H{"message": "pong"})
    })
    r.Run(":8080")
}
EOF

# 4. 整理依赖（自动下载 gin）
go mod tidy

# 5. 运行
go run main.go
```

------

### 九、 和老教程的对照表

| 老做法（已过时）                    | 现在做法                  |
| ----------------------------------- | ------------------------- |
| `go env -w GO111MODULE=on`          | 不用管，默认就是 `on`     |
| `export GO111MODULE=on`             | 不用管                    |
| 代码放 `$GOPATH/src` 下             | 任意目录                  |
| `go get -u github.com/xxx` 添加依赖 | 写 import + `go mod tidy` |
| `dep ensure`（第三方工具）          | `go mod tidy`             |
| `glide` / `govendor`                | 全部废弃                  |
| 手动写 `replace` 联调               | `go work`                 |

------

### 总结

| 要点          | 说明                                   |
| ------------- | -------------------------------------- |
| 环境变量      | 只需配 `GOPROXY`，`GO111MODULE` 不用管 |
| 核心命令      | `go mod init` + `go mod tidy`          |
| `go get` 定位 | 用于**升级版本**，不是添加依赖         |
| 提交 Git      | `go.mod` 和 `go.sum` 都要提交          |
| 多模块联调    | 用 `go work`，不用 `replace`           |
| 离线构建      | 用 `go mod vendor`                     |

**一句话记忆**：`go mod init` 建项目，写 import，`go mod tidy` 装依赖，完事。

------

需要我帮你看看 `go.mod` 里 `replace`、`exclude`、`retract` 这几个指令的实际使用场景吗？

# modul名有啥用

**两个问题分开答：模块路径是「这个模块的身份 ID + 别人 import 你的前缀」；`go mod tidy` 绝对不会提交任何东西到远程仓库。**

------

### 一、 模块路径到底有什么用

`go mod init github.com/yourname/myproject` 里那个路径，作用有三个：

#### 1. 它决定了别人怎么 import 你

```go
// go.mod
module github.com/yourname/myproject
```

那么别人要用你的包，必须写：

```go
import "github.com/yourname/myproject/mypkg"
//              └────── 模块路径 ──────┘└─子目录─┘
```

**模块路径 = 所有包路径的公共前缀。** 这是硬绑定关系。

#### 2. 它决定了 Go 去哪里下载你

当别人执行 `go get github.com/yourname/myproject` 时，Go 会：

1. 把路径当作 URL，去访问 `https://github.com/yourname/myproject?go-get=1`
2. 读取返回的 HTML 里的 `<meta name="go-import">` 标签
3. 拿到真实的 Git 仓库地址，然后 `git clone`

**所以如果你写的路径不对应真实仓库，别人就拉不到你的代码。**

#### 3. 它是模块缓存里的目录名

下载下来的依赖会存在：

```
$GOPATH/pkg/mod/github.com/yourname/myproject@v1.2.3/
```

路径直接由模块名 + 版本号拼出来。

------

### 二、 那本地练习项目要怎么写

**分三种情况：**

#### 情况 A：纯本地练习，不发布

随便写，不需要对应真实仓库：

```bash
go mod init myproject
```

然后代码里：

```go
import "myproject/mypkg"  // 直接用短名
```

**完全能跑**，因为没人会去远程拉你的模块。

#### 情况 B：要发到 GitHub

必须写成完整的仓库地址，且**要和实际仓库路径一致**：

```bash
# 仓库地址是 github.com/zhangsan/blog
go mod init github.com/zhangsan/blog
```

如果写成 `go mod init blog`，别人 `go get github.com/zhangsan/blog` 时会报错：

```
module declares its path as: blog
but was required as: github.com/zhangsan/blog
```

#### 情况 C：公司内部项目

用内部域名 + 配置 `GOPRIVATE`：

```bash
go mod init git.internal.com/team/service
go env -w GOPRIVATE=git.internal.com
```

------

### 三、 模块名 ≠ 目录名

这是个常见误解。模块路径和你在磁盘上放的目录名**完全无关**：

```bash
mkdir /tmp/abc123 && cd /tmp/abc123
go mod init github.com/yourname/myproject
```

照样能跑。目录叫 `abc123` 无所谓，模块名是 `github.com/yourname/myproject`。

**唯一约束**：模块路径里不能有中文、空格、大写字母（大写在 URL 里会出问题）。

------

### 四、 `go mod tidy` 会不会提交代码

**绝对不会。`go mod tidy` 是一个纯本地操作。**

它做的事情只有：

| 动作            | 说明                                   |
| --------------- | -------------------------------------- |
| 扫描 `.go` 文件 | 找出所有 import 语句                   |
| 下载缺失依赖    | 从 GOPROXY 拉到本地模块缓存            |
| 更新 `go.mod`   | 添加缺失的 require，移除没用的 require |
| 更新 `go.sum`   | 写入/清理依赖的哈希值                  |
| 解析间接依赖    | 补全 `// indirect` 标记                |

**它不会**：

- ❌ 执行 `git commit`
- ❌ 执行 `git push`
- ❌ 往 GitHub 上传任何东西
- ❌ 修改远程仓库

**唯一会访问网络的动作**：从 GOPROXY **下载**依赖（只读，不写）。

------

### 五、 真正会「提交上去」的是什么

只有你手动执行 Git 命令才会推送：

```bash
git add .
git commit -m "xxx"
git push origin main
```

**这时候 `go.mod` 和 `go.sum` 会被推上去**——而且**这是必须的**，因为：

- `go.mod` 告诉别人你的项目依赖什么
- `go.sum` 保证别人下载到的依赖和你的一致

**这两个文件必须提交到 Git，不能加 `.gitignore`。**

------

### 六、 什么情况下会「自动发布」

只有一种：**你给代码打了 Git tag 并推送**。

```bash
git tag v1.0.0
git push origin v1.0.0
```

推送 tag 后，别人就能：

```bash
go get github.com/yourname/myproject@v1.0.0
```

**Go 模块的「发布」机制就是 Git tag**，没有额外的发布步骤，不需要 `npm publish` 这种命令。

**规则**：

- tag 必须是语义化版本格式：`v1.2.3`（**必须带 `v` 前缀**）
- 打 tag 后**不能修改**，Go 会缓存版本内容，改了会导致校验失败
- 要改就打新 tag：`v1.2.4`

------

### 七、 完整流程演示

```bash
# 1. 本地开发
mkdir myproject && cd myproject
go mod init github.com/yourname/myproject

# 2. 写代码
cat > main.go << 'EOF'
package main

import "fmt"

func main() {
    fmt.Println("hello")
}
EOF

# 3. 整理依赖（纯本地，不联网提交）
go mod tidy

# 4. 提交到 Git（这一步才上传）
git init
git add go.mod go.sum main.go
git commit -m "init"
git remote add origin https://github.com/yourname/myproject.git
git push -u origin main

# 5. 打 tag 发布（别人才能 go get）
git tag v1.0.0
git push origin v1.0.0
```

------

### 八、 总结

| 你的疑问                 | 答案                                                      |
| ------------------------ | --------------------------------------------------------- |
| 模块路径有什么用？       | ① 别人 import 的前缀 ② Go 下载代码的地址 ③ 模块缓存目录名 |
| 本地练习要写真实地址吗？ | 不用，`go mod init myproject` 就行                        |
| 要发布到 GitHub 呢？     | 必须写 `github.com/user/repo`，且和实际仓库一致           |
| `go mod tidy` 会提交吗？ | ❌ 完全不会，纯本地操作，只从代理**下载**依赖              |
| 什么会上传到远程？       | 只有你手动 `git push`                                     |
| 怎么「发布」模块？       | 打 Git tag（`v1.0.0` 格式）并推送                         |

**一句话记忆**：模块路径是「身份证 + 门牌号」，`tidy` 只是本地整理依赖，发布靠 Git tag。

------

需要我帮你梳理一下大版本模块（`v2`、`v3`）的路径规则和 `/v2` 后缀的坑吗？这是发版时最容易出错的地方。