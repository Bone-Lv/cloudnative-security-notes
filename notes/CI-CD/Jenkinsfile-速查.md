# Jenkinsfile 速查(30 分钟能上手)

> **为什么单独写这份:** 主教材 BV1UM4y127X1 只教到"界面建 Job + 推 Harbor",**完全不讲 Jenkinsfile**。但 W1 的计划要求"Jenkinsfile → L2"。这是资源缺口,不是你的问题。
> **读这份 == 补上那节课缺的部分。**

---

## 一、这是什么,为什么非学不可

**一句话:把流水线写成代码,和业务代码一起放在仓库里。**

| | 界面上点(你已会的) | Jenkinsfile |
|---|---|---|
| 怎么改流程 | 登录 Jenkins 点界面 | 改文件、提交、走 code review |
| 能回溯吗 | 改了就没了,不知道谁改的 | git log 里全有 |
| 换分支/换仓库 | 重新配一遍 | 复制文件即可 |
| 面试怎么说 | "我会用 Jenkins" | **"我做 Pipeline as Code"** |

**面试官听到第二句会继续问,听到第一句就换话题了。**

---

## 二、两种写法,用哪个

| 语法 | 长什么样 | 什么时候用 |
|---|---|---|
| **Declarative(声明式)** | 最外层是 `pipeline { }` | ✅ **用这个**。结构固定、好读、官方主推 |
| Scripted(脚本式) | 最外层是 `node { }` | 老写法,Groovy 全自由。看到能认出来就行,不用写 |

---

## 三、骨架就五块(记住这个就够)

```groovy
pipeline {                 // ① 根,声明式必须有
    agent any              // ② 在哪跑

    stages {               // ③ 阶段集合
        stage('第一步') {
            steps {        // ④ 这一步干什么
                sh 'echo hello'
            }
        }
        stage('第二步') {
            steps {
                sh 'echo world'
            }
        }
    }

    post {                 // ⑤ 结束后干什么(可选)
        success { echo '成功' }
        failure { echo '失败' }
    }
}
```

**没有这五块结构,Declarative 会直接报语法错。**

---

## 四、常用指令速查

| 你想干什么 | 写什么 |
|---|---|
| 在任意可用节点跑 | `agent any` |
| 指定打了标签的节点 | `agent { label 'linux' }` |
| 整个阶段跑在某个容器里 | `agent { docker { image 'maven:3.9-eclipse-temurin-17' } }` |
| 设环境变量 | `environment { TAG = "${BUILD_NUMBER}" }` |
| 超时保护 | `options { timeout(time: 20, unit: 'MINUTES') }` |
| 只保留最近 10 次构建 | `options { buildDiscarder(logRotator(numToKeepStr: '10')) }` |
| 只在 main 分支跑 | `when { branch 'main' }` |
| 拉当前任务的代码 | `checkout scm` |
| 拉指定仓库 | `git branch: 'main', url: 'https://github.com/x/y.git'` |
| 执行 shell | `sh 'mvn clean package'` |
| 用凭据(不写明文) | `withCredentials([usernamePassword(...)]) { }` |
| 不管成功失败都执行 | `post { always { ... } }` |
| 手动确认再继续 | `input '确认要发布到生产吗?'` |

**内置变量**(不用定义直接用):`${BUILD_NUMBER}` `${BRANCH_NAME}` `${WORKSPACE}` `${env.BUILD_URL}`

---

## 五、完整例子:直接对应你现在做的事

**你的流程:拉代码 → mvn package → docker build → push Harbor**

```groovy
pipeline {
    agent any

    environment {
        HARBOR = '192.168.4.171:80'          // 注意带 :80,不带会默认走 https
        REPO   = 'jenkins/maven-docker'
        TAG    = "${BUILD_NUMBER}"           // 用构建号,不用时间戳更好追溯
    }

    options {
        timeout(time: 20, unit: 'MINUTES')
        buildDiscarder(logRotator(numToKeepStr: '10'))
    }

    stages {
        stage('Checkout') {
            steps {
                checkout scm                 // 用任务配置里那个 Git 源
            }
        }

        stage('Build') {
            steps {
                sh 'mvn clean package -DskipTests'
            }
        }

        stage('Image') {
            steps {
                withCredentials([usernamePassword(
                    credentialsId: 'harbor-cred',        // 在 Jenkins 里建这个凭据
                    usernameVariable: 'HARBOR_USER',
                    passwordVariable: 'HARBOR_PASS'
                )]) {
                    sh '''
                        echo "$HARBOR_PASS" | docker login -u "$HARBOR_USER" --password-stdin ${HARBOR}
                        docker build -t ${HARBOR}/${REPO}:${TAG} .
                        docker push ${HARBOR}/${REPO}:${TAG}
                    '''
                }
            }
        }
    }

    post {
        success { echo "✅ 已推送 ${HARBOR}/${REPO}:${TAG}" }
        failure { echo "❌ 构建失败,往上翻日志找第一个 ERROR" }
    }
}
```

### 用之前要做的两件事

1. **建凭据**:Jenkins → Manage Jenkins → Credentials → 添加 `Username with password`,ID 填 `harbor-cred`
2. **任务类型选「Pipeline」**,不是「Freestyle project」

### 但你第一次跑,用这个最小版本(2026-12-08 补充)

**上面的完整例子有两个坑会立刻卡住新手:**

| 坑 | 现象 |
|---|---|
| `checkout scm` | 任务类型是 **Pipeline script** 时报错:没有 SCM 上下文 |
| `mvn package` | 仓库里没有 `pom.xml` 就直接失败 |

**所以第一版用这个,先确认 pipeline 语法和凭据链路通:**

```groovy
pipeline {
    agent any

    stages {
        stage('Checkout') {
            steps {
                git branch: 'main',
                    url: 'https://github.com/你的用户名/你的仓库.git'
            }
        }
        stage('Build') {
            steps {
                sh 'echo "build ok - $(date)"'
            }
        }
    }

    post {
        success { echo '✅ 跑通' }
        failure { echo '❌ 失败,往上翻找第一个 ERROR' }
    }
}
```

**跑通这个之后再升级:**
1. 换成有 `pom.xml` 的真实仓库 → Build 改回 `sh 'mvn clean package -DskipTests'`
2. 加 Image 阶段(见上面第五节)
3. 把整段存进仓库根目录的 `Jenkinsfile`,任务改成 **Pipeline script from SCM** → 这时 `checkout scm` 才可用

---

## 六、不会写的步骤,让 Jenkins 自己生成

浏览器开:**`http://localhost:8080/pipeline-syntax/`**

这是 **Snippet Generator(片段生成器)**:

1. 左边选步骤(比如 `sh`、`git`、`withCredentials`)
2. 填参数
3. 点 **Generate Pipeline Script**
4. 直接复制生成的代码

**你不需要背语法。** 知道"有这个东西"就够了——面试时说"我用 Snippet Generator 生成,手写只做微调",比背语法可信。

---

## 七、最常见四个报错

| 报错 | 原因 | 怎么修 |
|---|---|---|
| `Expected a step` | 用了 `sh` 但没包在 `steps { }` 里 | 每层 block 都要有 `steps` |
| `No such DSL method` | 拼错指令名,或用了 Scripted 的写法 | 查第四节表;Declarative 里不能用任意 Groovy |
| `docker: command not found` | Jenkins 容器里没装 docker | 挂载 `/var/run/docker.sock`,或改在宿主机跑 |
| `unauthorized: authentication required` | 没登录 Harbor,或端口写错 | 检查 `docker login` 和端口号 |
| **`'checkout scm' is only available when using "多分支流水线" or "Pipeline script from SCM"`** | 任务类型是 **Pipeline script**(代码粘在文本框),**没有 SCM 上下文** | ① 临时:换成显式 `git branch: 'main', url: 'https://...'`;② 正式:把 Jenkinsfile 提交进仓库,任务配置改成 **Pipeline script from SCM** |

---

## 八、30 分钟学习路径

| 分钟 | 做什么 |
|---|---|
| 0–10 | 读第三节骨架 + 第四节表,不用背 |
| 10–20 | 把第五节的例子抄进 Jenkins,只改 `HARBOR` 和 `REPO` |
| 20–30 | 点"立即构建",看哪一步红,对照第七节修 |

**验收标准:构建日志里能看到 `✅ 已推送 192.168.4.171:80/jenkins/maven-docker:3`。**

---

## 九、官方文档(卡住了才看)

| 用途 | 链接 |
|---|---|
| 声明式语法完整参考 | [jenkins.io/doc/book/pipeline/syntax](https://www.jenkins.io/doc/book/pipeline/syntax/) |
| Pipeline 总览 | [jenkins.io/doc/book/pipeline](https://www.jenkins.io/doc/book/pipeline/) |
| 凭据绑定 | [jenkins.io/doc/pipeline/steps/credentials-binding](https://www.jenkins.io/doc/pipeline/steps/credentials-binding/) |

> **只看 Declarative 那一章。** Scripted、Shared Library、Docker Pipeline 这些,等真需要了再说——你不是要成为 Jenkins 专家。
