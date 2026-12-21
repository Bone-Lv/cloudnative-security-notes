#  GitHub Actions 速查(Jenkins 迁移版)

> **这份只讲"和 Jenkins 不一样的地方"。** 你已经会 Jenkinsfile 了,Actions 不是新东西,是同一个东西换个语法。
> **学习时间:约 2.5 小时**(不是 2 天,因为你有 Jenkins 底子)

---

## 一、学到什么程度(先说清边界)

| 档位 | 能力 | 要不要 |
|---|---|---|
| L1 | 能读懂别人的 workflow yml | ✅ 必须 |
| **L2** | **能自己写一个:push 触发 → 构建 → 推镜像** | ✅ **目标就到这** |
| L2.5 | 会用 matrix 构建多版本、会 cache 依赖 | ⚠️ 知道有这回事 |
| L3 | 写 reusable workflow、自建 Runner | ❌ **不学** |

**三条验收(做到就停):**

1. 能看懂 `.github/workflows/ci.yml` 里**每一行在干什么**
2. 能写出"push 到 main → `mvn package` → `docker build` → push Harbor"的 workflow
3. 能说清 **Jenkins 和 Actions 的三个核心差异**(见第二节)

**不需要学:** 自建 Runner、复杂矩阵构建、reusable workflow、把 Marketplace 逛一圈。

---

## 二、和 Jenkins 的映射表(看完这个,学习时间从 2 天降到 2 小时)

| 你熟悉的(Jenkins) | GitHub Actions | 差异要点 |
|---|---|---|
| `Jenkinsfile` | `.github/workflows/xxx.yml` | **位置固定在 `.github/workflows/`**,不在仓库根目录 |
| `pipeline { }` | 整个 yml 文件 | 没有根块,YAML 顶层就是配置 |
| `stage('Build')` | `jobs: build: steps:` | **job 才是并行单位**;Jenkins 的 stage 默认串行 |
| `steps { sh '...' }` | `- run: ...` | 一步一个 list 元素 |
| `agent any` | `runs-on: ubuntu-latest` | **必须指定环境**,没有"任意" |
| `environment { }` | `env: { }` | |
| `withCredentials([...])` | `${{ secrets.XXX }}` | secrets 存在**仓库设置**里,不在文件里 |
| `post { failure { } }` | `if: failure()` | 用条件,不是固定块 |
| `pollSCM()` / webhook | `on: push` / `on: pull_request` | **原生事件驱动**,不用轮询 |
| 装 Jenkins 插件 | `uses: actions/xxx@v4` | 用别人写好的 action |
| `${BUILD_NUMBER}` | `${{ github.run_number }}` | |
| Jenkins workspace | `${{ github.workspace }}` | |

**一句话总结差异:Jenkins 是"脚本(Groovy)+ 插件",Actions 是"YAML + 复用别人的 action"。**

---

## 三、完整例子(对应你的 Harbor 场景)

**文件路径必须是 `.github/workflows/ci.yml`**(`workflows` 是复数):

```yaml
name: build-and-push

on:
  push:
    branches: [main]
  workflow_dispatch:            # 允许在网页上手动点一下触发

env:
  HARBOR: 192.168.4.171:80
  REPO: jenkins/demo-java
  APP_DIR: projects/demo-java

jobs:
  build:
    runs-on: ubuntu-latest
    steps:
      - name: Checkout
        uses: actions/checkout@v4

      - name: Set up JDK 17
        uses: actions/setup-java@v4
        with:
          java-version: '17'
          distribution: 'temurin'

      - name: Build
        run: |
          cd ${{ env.APP_DIR }}
          mvn -B clean package -DskipTests

      - name: Login Harbor
        run: |
          echo "${{ secrets.HARBOR_PASS }}" | \
            docker login -u "${{ secrets.HARBOR_USER }}" --password-stdin ${{ env.HARBOR }}

      - name: Build and Push Image
        run: |
          cd ${{ env.APP_DIR }}
          TAG=${{ github.run_number }}
          docker build -t ${{ env.HARBOR }}/${{ env.REPO }}:$TAG .
          docker push ${{ env.HARBOR }}/${{ env.REPO }}:$TAG
          echo "✅ 已推送 ${{ env.HARBOR }}/${{ env.REPO }}:$TAG"
```

### 三个语法要点

| 要点 | 说明 |
|---|---|
| `${{ }}` 是 Actions 表达式 | Jenkins 用 `${}`,**别混** |
| `run: \|` 后面是多行 shell | 缩进必须对齐 |
| `secrets.XXX` | 只能引用,日志自动打码成 `***` |

---

## 四、secrets 怎么配

**仓库 → Settings → Secrets and variables → Actions → New repository secret**

| Name | Value |
|---|---|
| `HARBOR_USER` | 你的 Harbor 用户名 |
| `HARBOR_PASS` | 你的 Harbor 密码 |

配完在 workflow 里写 `${{ secrets.HARBOR_USER }}`。

> **为什么不能写死密码:** workflow 文件在仓库里,写死等于把密码提交进 git 历史。Actions 的 secrets 加密存储,日志自动打码。

---

## 五、四个常见坑

| 坑 | 现象 | 解法 |
|---|---|---|
| **连不到内网 Harbor** | 登录超时 | **GitHub 托管的 runner 在公网,访问不到你的 192.168.x.x** |
| **文件位置错** | workflow 完全不触发 | 必须在 `.github/workflows/` 下,`workflows` 是**复数** |
| **YAML 缩进错** | `Invalid workflow file` | 只能用 2 个空格,不能用 Tab |
| secrets 在 PR 里为空 | fork 来的 PR 读不到 secrets | 这是**安全设计**,不是 bug |

**第一个坑最关键,而且一定会在你身上发生:**

你的 Harbor 在 `192.168.4.171`,是内网地址。GitHub 的 `ubuntu-latest` runner 跑在微软的机房,**根本连不到这个 IP**。

| 解法 | 适合 |
|---|---|
| **只用 Actions 做 build,不 push** | ✅ **最省事,推荐现在这样** |
| 自建 Runner(本地机器装,`runs-on: self-hosted`) | 想跑完整流程 |
| 内网穿透(ngrok/frp) | 不安全,别在生产用 |

**建议:第一版只用 Actions 跑 `mvn package`,不碰 Harbor。** 验证"push 能自动触发构建"就够了。要推镜像,回 Jenkins 那边跑。

---

## 六、安全视角(阶段 2 会展开,现在只要知道有)

**GitHub Actions 是供应链攻击的重灾区**,四个真实风险:

| # | 风险 | 一句话 |
|---|---|---|
| 1 | 第三方 action 能读你的环境 | `uses: someone/action@v1` 那行代码跑在你的 job 里,能碰 secrets |
| 2 | **`pull_request_target` 是著名陷阱** | 它让来自 fork 的 PR 代码运行在**有 secrets 的上下文**,是历史高危漏洞的源头 |
| 3 | **action 版本没锁定** | `@v4` 是移动标签(作者可以改),`@a1b2c3d`(commit hash)才不可变 |
| 4 | **workflow 文件本身是代码** | PR 能改它 → 和 Jenkinsfile 投毒一模一样的攻击面 |

**这四条正好是你阶段 2 W2「镜像与供应链安全」的活教材。**

现在不用深入,但记住一句话:**CI/CD 系统本身就是攻击面,不只是"用来自动构建的工具"。**

---

## 七、学习路径(2.5 小时)

| 时长 | 做什么 | 产出 |
|---|---|---|
| 30min | 读官方 Quickstart,只看结构不看细节 | 知道 workflow 长什么样 |
| 30min | 对着第二节映射表,把每个概念对上号 | 能用 Jenkins 的话解释每一行 |
| 60min | **复制**第三节的 workflow(先删掉 Harbor 两步),提交到仓库 | 触发一次构建 |
| 30min | 看 Actions 页面日志,对照第五节排错 | 绿色 ✅ |

> **不用手抄。** YAML 的缩进只有 2 个空格,手抄必错(尤其容易变成 Tab),而且现实中所有人都是复制粘贴 + 改。
>
> **但复制之后必须做"破坏性验证",否则等于没学:**

### 破坏性验证(20 分钟,比手抄有效 10 倍)

复制完之后,**故意改坏 3 处,看它怎么报错,再改回来**:

| # | 改什么 | 预期现象 | 学到什么 |
|---|---|---|---|
| 1 | 目录名 `.github/workflows/` → `.github/workflow/`(**少个 s**) | push 后 Actions 页面**毫无反应** | 路径必须精确,**错了没有任何报错** |
| 2 | 把某行缩进改成 **Tab** | 报 `Invalid workflow file` | YAML 只认空格 |
| 3 | `on: push` → `on: pull_request` | push 不再触发,提 PR 才触发 | 触发器决定一切 |

**三个都试完,你对 Actions 的理解就超过"能跑通"了。** 这三个坑以后天天遇到。

**验收:仓库 → Actions 标签页 → 看到一次绿色 ✅ 的 workflow run,点进去能看到 `mvn` 的输出。**

---

## 八、官方资料(只看前两个)

| 用途 | 链接 |
|---|---|
| 快速开始(先看这个) | [docs.github.com/actions/quickstart](https://docs.github.com/en/actions/quickstart) |
| workflow 语法参考 | [docs.github.com/actions/using-workflows/workflow-syntax-for-github-actions](https://docs.github.com/en/actions/using-workflows/workflow-syntax-for-github-actions) |
| 安全加固(阶段 2 再看) | [docs.github.com/actions/security-guides](https://docs.github.com/en/actions/security-guides) |

**不要看视频。** Actions 的 YAML 语法比 Jenkinsfile 简单,看文档 30 分钟比看视频 2 小时有效。
