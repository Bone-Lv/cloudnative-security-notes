# Jenkins 流水线:从零到能跑(完整操作路径)

> **这份是操作手册**,按顺序做。语法查 [Jenkinsfile-速查](Jenkinsfile-速查.md)。
> **目标:仓库里存一份 Jenkinsfile → Jenkins 从仓库读它 → 拉代码 → 编译 → 打镜像 → 推 Harbor。**
> 全程约 90 分钟(第一次)。每一步都有"看到什么算成功",卡住就对照。

---

## 第 0 步:环境自检(5 分钟,别跳过)

**在 Jenkins 里新建一个临时任务**,类型 Pipeline,粘贴这段,点构建:

```groovy
pipeline {
    agent any
    stages {
        stage('自检') {
            steps {
                sh '''
                    echo "===== 我是谁 ====="
                    whoami
                    echo "===== docker ====="
                    docker version --format '{{.Server.Version}}' 2>/dev/null || echo "❌ 没有 docker"
                    echo "===== git ====="
                    git --version || echo "❌ 没有 git"
                    echo "===== mvn ====="
                    mvn -v 2>/dev/null | head -1 || echo "❌ 没有 mvn"
                    echo "===== 工作目录 ====="
                    pwd
                '''
            }
        }
    }
}
```

**看输出,记下四件事:**

| 看到什么 | 影响什么 |
|---|---|
| `whoami` = `root` | docker 命令不用加 sudo |
| `whoami` = `jenkins` | docker 要加 sudo,或者把用户加进 docker 组 |
| `❌ 没有 docker` | 见下方"环境补救" |
| `❌ 没有 mvn` | 不用装,后面用 maven 容器跑 |

### 环境补救

| 问题 | 解法 |
|---|---|
| Jenkins 是 Docker 容器的,里面没 docker | 重建容器加 `-v /var/run/docker.sock:/var/run/docker.sock` 和 `-v /usr/bin/docker:/usr/bin/docker` |
| 没有 mvn,也不想装 | Jenkinsfile 里用 `agent { docker { image 'maven:3.9-eclipse-temurin-17' } }` |
| 没有 git | 装:`yum install -y git` 或 `apt install -y git` |

---

## 第 1 步:仓库该怎么摆(这步决定后面所不所有)

### 核心答案:Jenkinsfile 放在**仓库根目录**,文件名就叫 `Jenkinsfile`(没有后缀)

```
你的仓库/
├── Jenkinsfile          ← 放这里,文件名不能变
├── pom.xml              ← Maven 项目
├── Dockerfile
└── src/
```

**为什么是根目录:** Jenkins 的 Script Path 默认值就是 `Jenkinsfile`。放根目录,**这一栏你都不用改**。

**如果业务需要放子目录**(比如 Jenkinsfile 要和代码分开),那就:
- 文件可以放 `ci/Jenkinsfile`
- Jenkins 里 **Script Path** 填 `ci/Jenkinsfile`
- 二选一,别两边都猜

### 仓库里还得有一个能编译的项目

**只有笔记的仓库跑不了 `mvn package`。** 最小可用的 Java 项目长这样,建在 `projects/demo-java/`:

**`projects/demo-java/pom.xml`**

```xml
<project xmlns="http://maven.apache.org/POM/4.0.0">
  <modelVersion>4.0.0</modelVersion>
  <groupId>com.example</groupId>
  <artifactId>demo-java</artifactId>
  <version>1.0</version>
  <packaging>jar</packaging>
  <properties>
    <maven.compiler.source>17</maven.compiler.source>
    <maven.compiler.target>17</maven.compiler.target>
  </properties>
</project>
```

**`projects/demo-java/src/main/java/com/example/App.java`**

```java
package com.example;

public class App {
    public static void main(String[] args) {
        System.out.println("hello from demo-java");
    }
}
```

**注意:`pom.xml` 在 `projects/demo-java/` 里,不在仓库根。** 所以后面 `mvn` 命令要带 `-f` 或先 `cd`。

---

## 第 2 步:建任务(3 个选项,选第 3 个)

Jenkins 首页 → **新建 Item** → 输入名字(如 `demo-pipeline`)→ 选类型 → OK。

| 类型 | 流水线代码存在哪 | `checkout scm` | 选它吗 |
|---|---|---|---|
| Freestyle project | 界面点步骤 | ❌ | ❌ 老做法 |
| Pipeline(选 "Pipeline script") | **Jenkins 自己的数据库里** | ❌ **会报你这几天遇到的错** | ⚠️ 只能临时调试 |
| **Pipeline(选 "Pipeline script from SCM")** | **你的 Git 仓库** | ✅ | ✅ **选这个** |

**"Pipeline script" 和 "Pipeline script from SCM" 是同一个任务类型下的两个选项**,在任务配置页往下的 **Pipeline** 段里,有个 **Definition** 下拉框:

- `Pipeline script` ← 你之前用的,代码粘在文本框
- `Pipeline script from SCM` ← **改成这个**

---

## 第 3 步:配置 SCM(把 Jenkins 指向你的仓库)

选 `Pipeline script from SCM` 之后,下面会出现:

| 配置项 | 填什么 | 注意 |
|---|---|---|
| **SCM** | `Git` | |
| **Repository URL** | `https://github.com/你的用户名/cloudnative-security-notes.git` | 用 https,不要用 ssh(ssh 要额外配 key) |
| **Credentials** | 公开仓库留空;私有仓库选你建的 GitHub 凭据 | 见第 6 步 |
| **Branch Specifier** | `*/main` | 你仓库主分支可能是 `master`,先确认 |
| **Script Path** | `Jenkinsfile` | 放根目录就不用改 |

**保存。**

**验收信号:** 保存后直接点 **Build Now**,如果 Jenkinsfile 还没提交到仓库,会报:

```
ERROR: Couldn't find any revision to build
```
或
```
ERROR: File not found: Jenkinsfile
```

**这个错误是好事** —— 说明 SCM 通了,只是文件还没提交。→ 进第 4 步。

---

## 第 4 步:写 Jenkinsfile 并提交

**在你的本地仓库根目录建 `Jenkinsfile`(无后缀),写这个能跑的版本:**

```groovy
pipeline {
    agent any

    environment {
        HARBOR  = '192.168.4.171:80'
        REPO    = 'jenkins/maven-docker'
        TAG     = "${BUILD_NUMBER}"
        APP_DIR = '.'
    }

    options {
        timeout(time: 20, unit: 'MINUTES')
        buildDiscarder(logRotator(numToKeepStr: '10'))
    }

    stages {
        stage('Checkout') {
            steps {
                checkout scm          // 现在能用了:任务类型是 from SCM
            }
        }

        stage('Build') {
            steps {
                sh """
                    cd ${APP_DIR}
                    mvn -B clean package -DskipTests
                """
            }
        }

        stage('Image') {
            steps {
                withCredentials([usernamePassword(
                    credentialsId: 'harbor-cred',
                    usernameVariable: 'HARBOR_USER',
                    passwordVariable: 'HARBOR_PASS'
                )]) {
                    sh """
                        cd ${APP_DIR}
                        echo "\$HARBOR_PASS" | docker login -u "\$HARBOR_USER" --password-stdin ${HARBOR}
                        docker build -t ${HARBOR}/${REPO}:${TAG} .
                        docker push ${HARBOR}/${REPO}:${TAG}
                    """
                }
            }
        }
    }

    post {
        success { echo "✅ 已推送 ${HARBOR}/${REPO}:${TAG}" }
        failure { echo "❌ 失败,往上翻找第一个 ERROR" }
    }
}
```

**还需要一个 `Dockerfile`,放在 `projects/demo-java/Dockerfile`:**

```dockerfile
FROM eclipse-temurin:17-jre
WORKDIR /app
COPY target/demo-java-1.0.jar app.jar
ENTRYPOINT ["java", "-jar", "app.jar"]
```

**然后提交:**

```bash
git add Jenkinsfile projects/demo-java
git commit -m "ci: add jenkinsfile and demo java project"
git push
```

**⚠️ 这一步不能省。** Jenkinsfile 不提交,"Pipeline script from SCM" 就永远拉不到。

---

## 第 5 步:跑第一次

Jenkins 任务页 → **Build Now** → 点构建号 → **Console Output**。

### 成功的样子

```
[Pipeline] stage
[Pipeline] { (Checkout)
[Pipeline] checkout
...
[Pipeline] { (Build)
[INFO] BUILD SUCCESS
[Pipeline] { (Image)
Login Succeeded
...
[Pipeline] { (Declarative: Post Actions)
✅ 已推送 192.168.4.171:80/jenkins/demo-java:3
Finished: SUCCESS
```

### 失败时按阶段停在哪判断

| 停在哪 | 大概率原因 | 看速查第七节 |
|---|---|---|
| Checkout | 仓库地址/分支/凭据 | 先确认 Branch Specifier |
| Build | `pom.xml` 路径错(注意 `cd ${APP_DIR}`) | 日志里往上找 `[ERROR]` |
| Image | `harbor-cred` 没建 / Harbor 端口 | `unauthorized` |
| Image | 容器里没 docker | 第 0 步自检结果 |

---

## 第 6 步:建凭据(Image 阶段之前必须做)

```
Jenkins → Manage Jenkins → Credentials → System → Global credentials → Add Credentials
  Kind:     Username with password
  ID:       harbor-cred        ← 必须一字不差,Jenkinsfile 里引用的就是这个
  Username: 你的 Harbor 用户名
  Password: 你的 Harbor 密码
```

**验收:** 建完在列表里能看到 ID 是 `harbor-cred` 的那条。

> **为什么要 ID 而不是明文:** 明文密码会进 git 历史,一旦仓库公开就泄露。`withCredentials` 只在这一段 shell 里注入环境变量,不落盘。

---

## 第 7 步:让 push 自动触发(可选,但面试会问)

**你现在是手点 Build Now。自动化有三种,按可行性排序:**

| 方式 | 怎么做 | 前提 |
|---|---|---|
| **轮询 SCM**(最简单) | Jenkinsfile 的 `options` 里加 `pollSCM('H/5 * * * *')` | 无,5 分钟查一次 |
| **GitHub webhook** | 仓库 Settings → Webhooks → 填 `http://你的Jenkins地址/github-webhook/` | Jenkins 要能被 GitHub 访问到(公网或内网穿透) |
| 多分支流水线 | 任务类型换成 Multibranch | 适合多分支 |

**你现在的 Jenkins 在本地,公网访问不到,所以用第一种:**

```groovy
options {
    timeout(time: 20, unit: 'MINUTES')
    buildDiscarder(logRotator(numToKeepStr: '10'))
    pollSCM('H/5 * * * *')      // 每 5 分钟检查一次有没有新提交
}
```

加了之后,**改代码 → push → 等 5 分钟 → Jenkins 自己跑**。这就是"提交即触发"。



> 这里ai写错了

你说得对，是我给错了。

前面那份 Jenkinsfile 示例里，我把 `pollSCM('H/5 * * * *')` 直接塞进了 `options {}` 块，还配了句注释说"每 5 分钟检查一次"，看起来煞有介事，实际是错的。你照着写完，Jenkins 直接抛 `Invalid option type "pollSCM"`，白折腾一趟。

错误原因很简单：我把"轮询 SCM"这个概念和"构建选项"混在一起了，没去核对 Jenkins 到底把它归在哪一类。实际上 `options` 管的是构建行为（超时、日志保留、并发控制），`triggers` 管的才是触发条件（定时、SCM 轮询、Webhook），两者不能混放。

正确写法就是上面那份：

```groovy
options {
    timeout(time: 20, unit: 'MINUTES')
    buildDiscarder(logRotator(numToKeepStr: '10'))
}

triggers {
    pollSCM('H/5 * * * *')
}
```

另外提醒一句：`pollSCM` 要**至少成功构建过一次**才会真正开始轮询，因为得先有基线 commit 才能对比有没有新提交。所以改完先手动点一次"立即构建"，跑通了再等它自动触发。

后面我给代码示例会更谨慎，不确定的语法先说清楚，不再凭印象写。

---

## 第 8 步:让业务服务器拿到新镜像(CD,第一版漏了)

### 先分清你现在到哪

```
拉代码 → 编译 → 打镜像 → 推 Harbor    ← CI,你到这里为止
                              ↓
                    部署到业务服务器    ← CD,缺这一步
```

**镜像推进 Harbor 只意味着"安装包准备好了",不等于"线上跑新版本"。**

### 两种部署模式(面试常问)

| 模式 | 谁主动 | 怎么实现 | 优点 | 缺点 |
|---|---|---|---|---|
| **Push** | **Jenkins 主动连业务服务器** | SSH 执行命令 / `kubectl set image` | 实时、可控、能回滚 | Jenkins 要能连到服务器 |
| **Pull** | **业务服务器自己检查** | Watchtower 定时拉 / Argo CD | 服务器不用暴露端口 | 有延迟(轮询间隔) |

**记住这张表。** 这是理解后面 K8s 部署、GitOps、Argo CD 的地基。

---

### 方案 A:SSH 部署(Push 模式,项目里最常用)

#### 前置两件事(只做一次)

**① Jenkins 能免密 SSH 到业务服务器**

```bash
# 在 Jenkins 这台机器上执行
ssh-keygen -t rsa -N "" -f ~/.ssh/id_rsa      # 已有 key 就跳过
ssh-copy-id root@192.168.4.172                # 换成你的业务服务器 IP
ssh root@192.168.4.172 'echo ssh-ok'          # 必须看到 ssh-ok
```

**② 业务服务器先登录一次 Harbor**

```bash
# 在业务服务器上执行,凭据会落盘到 ~/.docker/config.json
docker login 192.168.4.171:80 -u 你的Harbor用户 -p 你的Harbor密码
```

> 为什么先在服务器上登录:这样 Jenkinsfile 里的 ssh 命令**不需要带密码**,日志里也不会出现明文。

#### Jenkinsfile 加一段

```groovy
stage('Deploy') {
    steps {
        sh """
            ssh -o StrictHostKeyChecking=no root@192.168.4.172 '
                docker pull ${HARBOR}/${REPO}:${TAG}
                docker stop demo-java 2>/dev/null || true
                docker rm   demo-java 2>/dev/null || true
                docker run -d --name demo-java --restart unless-stopped \
                    -p 8081:8080 ${HARBOR}/${REPO}:${TAG}
            '
        """
    }
}
```

![image-20261208181423433](assets/image-20261208181423433.png)

#### 引号是怎么回事(这里最容易错)

```groovy
sh """
    ssh root@host '
        docker pull ${HARBOR}/${REPO}:${TAG}
    '
"""
```

| 引号 | 谁在处理 | 变量展不展开 |
|---|---|---|
| 外层 `"""` | Groovy | `${HARBOR}` `${TAG}` **在这里展开成真实值** |
| 内层 `'...'` | 业务服务器的 shell | `$` 原样传给远端,不展开 |

**结果是远端收到的是 `docker pull 192.168.4.171:80/jenkins/demo-java:7`。这正是我们要的。**

#### 验收

```
① ssh root@192.168.4.172 → docker ps → 看到 demo-java,tag 是新的
② 浏览器开 http://192.168.4.172:8081 → 返回你的服务
```

---

### 方案 B:Watchtower(Pull 模式,最省事,但有坑)

业务服务器上跑一个 watcher 容器:

```bash
docker run -d --name watchtower \
  -v /var/run/docker.sock:/var/run/docker.sock \
  containrrr/watchtower --interval 300 --cleanup
```

它每 300 秒检查一次"我跑的镜像在仓库里有没有变",变了就 pull + 重启。

#### ⚠️ 大坑:它只认同名 tag

你现在每次用 `BUILD_NUMBER` 当 tag(`:3`、`:4`、`:5`)。业务服务器上的容器指着 `:3`,**`:3` 的内容永远不会变**,所以 Watchtower 永远不会更新。

#### 解法:每次推两个 tag

```groovy
stage('Image') {
    steps {
        withCredentials([usernamePassword(
            credentialsId: 'harbor-cred',
            usernameVariable: 'HARBOR_USER',
            passwordVariable: 'HARBOR_PASS'
        )]) {
            sh """
                cd ${APP_DIR}
                echo "\$HARBOR_PASS" | docker login -u "\$HARBOR_USER" --password-stdin ${HARBOR}
                docker build \
                    -t ${HARBOR}/${REPO}:${TAG} \
                    -t ${HARBOR}/${REPO}:latest .
                docker push ${HARBOR}/${REPO}:${TAG}
                docker push ${HARBOR}/${REPO}:latest
            """
        }
    }
}
```

业务服务器上的容器用 `:latest` 启动,Watchtower 才会跟着更新。

**代价:`latest` 不可追溯** —— 你不知道线上跑的是第几次构建。所以生产环境一般不用它,只适合个人项目/测试环境。

---

### 方案 C:K8s 部署(阶段 1/2 再学)

```bash
kubectl set image deployment/demo demo=${HARBOR}/${REPO}:${TAG}
kubectl rollout status deployment/demo
```

**K8s 帮你做的事:不用 SSH、不用手 stop/rm/run、滚动更新、健康检查、自动回滚。** 这也是为什么后面要学 K8s——它把 CD 这段标准化了。

---

### 回滚:部署绕不开的问题

| 场景 | 怎么回滚 |
|---|---|
| 单机 Docker | 把 Jenkinsfile 里的 `TAG` 改回上一个构建号,重跑 |
| K8s | `kubectl rollout undo deployment/demo` |

**原则:任何一次部署都必须能退回去。** 现在只有"改 tag 重跑"这一个手段,够用,但要知道它是手动的。

---

## 第 9 步:验收清单(全部打勾才算完成)

- [x] 仓库根目录有 `Jenkinsfile`,已提交到 git
- [x] 任务类型是 **Pipeline script from SCM**
- [x] `checkout scm` 不再报错
- [x] Build 阶段 `mvn package` 成功
- [x] 凭据 `harbor-cred` 在 Jenkins 里可见
- [x] Image 阶段能 `docker login` / `build` / `push`
- [x] Console Output 里出现 `✅ 已推送 ...`
- [x] Harbor 网页里能看到这个 tag
- [x] **Deploy 阶段执行成功,业务服务器上 `docker ps` 能看到新容器**
- [x] **浏览器访问业务服务器端口,能打开你的服务**
- [x] (可选)改了代码 push 后,轮询自动触发了一次构建

---

## 附:整条路径一图流

```
你本地                          GitHub                      Jenkins
──────                          ──────                      ───────
写代码 + Jenkinsfile
   │                                │                          │
   └── git push ──────────────────► │                          │
                                    │ ◄── 1. 拉 Jenkinsfile ───┤ (from SCM)
                                    │ ◄── 2. 拉代码 ───────────┤ (checkout scm)
                                    │                          │
                                    │                    3. mvn package
                                    │                          │
                                    │                    4. docker build
                                    │                          │
                                    │                    5. docker login (harbor-cred)
                                    │                          │
                                    ▼                          ▼
                                                              Harbor
                                                           (镜像仓库)
```

---

## 卡住的时候给我什么

发这三样,我能直接定位:

1. **Console Output 里第一个 `ERROR` 往上 5 行**
2. **停在第几个 stage**(Checkout / Build / Image)
3. 第 0 步自检的输出

**不要只发"失败了"三个字** —— 日志里那句报错通常就是答案。

# 片段生成器

**一句话总结**：这是 Jenkins 自带的**声明式语法生成器**——你在下拉框里选指令、填参数，它帮你生成正确的 Jenkinsfile 代码，避免手写语法出错。

## 核心用法（三步）

1. **Sample Directive** 下拉框选你要的指令（如 `options`、`triggers`、`environment`）
2. 下方表单填参数
3. 点 **Generate Declarative Directive** → 代码出现在下面文本框 → 复制粘贴到 Jenkinsfile

## 用它解决你刚踩的两个坑

### ① 生成 triggers（pollSCM 正确写法）

| 操作             | 选择                 |
| ---------------- | -------------------- |
| Sample Directive | `triggers: Triggers` |
| 找到 SCM 轮询项  | 填 `H/5 * * * *`     |

生成结果：

```groovy
triggers {
    pollSCM('H/5 * * * *')
}
```

**这就验证了 pollSCM 属于 triggers 而不是 options**——你在下拉框里翻 options 是找不到 pollSCM 的。

### ② 生成 options

| 操作             | 选择                     |
| ---------------- | ------------------------ |
| Sample Directive | `options: Options`       |
| 勾选             | Timeout、Build Discarder |

生成结果：

```groovy
options {
    timeout(time: 20, unit: 'MINUTES')
    buildDiscarder(logRotator(numToKeepStr: '10'))
}
```

## 左侧几个菜单的用途

| 菜单                                 | 干什么用                                                     |
| ------------------------------------ | ------------------------------------------------------------ |
| **片段生成器**（Snippet Generator）  | 生成**脚本式**步骤代码，比如 `checkout`、`withCredentials`、`sh` |
| **Declarative Directive Generator**  | 生成**声明式**指令块（agent/options/triggers/environment）   |
| **Declarative Online Documentation** | 声明式语法完整文档                                           |
| **步骤参考**（Steps Reference）      | 所有 `sh`、`echo` 等步骤的参数说明                           |
| **全局变量参考**                     | `BUILD_NUMBER`、`GIT_COMMIT` 等内置变量列表                  |

## 生成 checkout 代码（片段生成器）

你 Jenkinsfile 里那段 Git 检出代码，也可以用工具生成，不用手写：

1. 左侧点 **片段生成器**
2. 示例步骤下拉框搜 `checkout: Checkout SCM`
3. 填：
   - Repository URL：`https://github.com/Bone-Lv/maven-docker.git`
   - Credentials：选你配的 `github-token`
   - Branch：`*/main`
4. 点 **生成** → 复制代码

## 生成 withCredentials（部署时用）

之前 SSH 认证失败，如果要改用凭据方式，可以在片段生成器里搜 `withCredentials`，选 `Specific credentials`，选你的 SSH 凭据，它会自动生成：

```groovy
withCredentials([usernamePassword(credentialsId: 'deploy-ssh', 
                                   usernameVariable: 'USER', 
                                   passwordVariable: 'PASS')]) {
    // ...
}
```

## 实际建议

| 场景                                          | 用哪个                               |
| --------------------------------------------- | ------------------------------------ |
| 不确定某个指令放哪、参数怎么写                | **Directive Generator**              |
| 要写 checkout / withCredentials / docker 步骤 | **Snippet Generator**                |
| 想查 `BUILD_NUMBER` 有哪些变量                | **全局变量参考**                     |
| 语法报错想核对正确格式                        | **Declarative Online Documentation** |

## 一个完整示例的生成顺序

按这个顺序生成，拼起来就是完整 Jenkinsfile：

```
1. Directive Generator → agent: any
2. Directive Generator → options（timeout + buildDiscarder）
3. Directive Generator → triggers（pollSCM）
4. Directive Generator → environment（自定义变量）
5. Snippet Generator → checkout（Git 检出）
6. Snippet Generator → sh（mvn package）
7. Snippet Generator → sh（docker build）
8. Snippet Generator → withCredentials + sh（推送 Harbor）
9. Snippet Generator → sh（ssh 远程部署）
```

把生成的片段按 `pipeline { agent ... options ... triggers ... environment ... stages { stage { steps { ... } } } }` 结构拼起来即可。

## 注意

- 生成器只生成**片段**，不会帮你生成完整的 `pipeline {}` 外壳，需要自己套进去
- 生成后**检查一下缩进和括号**，粘贴时容易错位
- 变量名（如 `credentialsId`）生成器会留空或给默认值，记得改成你自己的

------

想验证 pollSCM 的正确位置，就在 Sample Directive 下拉框选 `triggers`，填 `H/5 * * * *` 生成一次，对比一下之前写在 options 里的错误版本，印象会更深。需要我帮你把生成器输出的片段拼成完整 Jenkinsfile 吗？
