# Go HTTP 服务第五课:在 Linux VM 里 `docker build` / `docker run` 验收(W3 Day5)

> 前置:Day4 的 README、Dockerfile 初稿、`.dockerignore` 已提交(`d5b3c98`)。
> **你的 Docker 在 Linux 虚拟机里,Windows 本地没有 `docker` 命令(我查过 Windows PATH 没有)**——今天就在那台 Linux VM 里构建和运行,不需要为了这一步安装 Docker Desktop。
> 今天:修 Dockerfile 一个小拼写 → 提交 → VM `git pull` → `docker build` → `docker run` → 在 VM 里验收 → 把实测过的 Docker 命令写回 README → 提交;最后 LC 136 + 一个 AI 对抗性审查练习。

---

## 0. 先修:你今天的 Dockerfile 有一个会让 build 直接失败的拼写

`code/findings-api/Dockerfile` 第 14 行现在是:

```dockerfile
RUN addusr -D -H -u 10001 appuser
```

Alpine 里创建用户的命令是 **`adduser`**,不是 `addusr`;不改的话 `docker build` 到这一层会 `addusr: not found` 退出。改成:

```dockerfile
RUN adduser -D -H -u 10001 appuser
```

顺手处理今天没收尾的:
- `code/suanfa/` 里 `gofmt -l .` 还报了 `climbStairs.go`、`main.go`、`maxprofit.go`、`plusone.go` → `gofmt -w .`
- `code/suanfa/maxprofit.go` 和 `code/suanfa/main.go` 还没 commit(LC121 算法我验证过 4 组用例全对;你只是没提交/没格式化)
- README 里 `进攻学习/演示用途` 是错别字 → `仅供学习/演示用途`;curl 示例代码块标的是 `bash` 但内容是 PowerShell(`curl.exe`、反引号续行)→ 改成 `powershell`;那个 `-d '{\"...\"}'` 写法要在全新 PowerShell 里实际跑一遍,不行就换成写临时 body 文件 + `--data-binary "@文件"`(Day4 教程 §7.1)。

**先修 → `git add` → `git commit` → `git push`,VM 里才拉得到。**

---

## 1. 从 Windows 到 VM:git 是唯一同步通道

```powershell
# Windows:提交今天所有改动
cd C:\Users\Bone\Desktop\github\cloudnative-security-notes
git status --short
git add code/findings-api code/suanfa notes/go
git commit -m "修复Dockerfile adduser拼写,补LC121"
git push
```

```bash
# Linux VM
cd ~/cloudnative-security-notes        # 路径按你的 VM 实际来
git pull
git log --oneline -3                    # 确认最新 commit 到了
docker version                          # 能看到 Client 和 Server 两段
```

- 若 `docker` 报 permission denied:`sudo usermod -aG docker $USER`,退出重新登录(或临时用 `sudo docker ...`)。
- 若 VM 里还没有这个仓库:`git clone <你的 GitHub 地址>`。
- **别在 VM 的旧副本上直接改**;Windows 改完必须 commit+push,VM 先 pull。

---

## 2. Build:`docker build`

```bash
cd ~/cloudnative-security-notes/code/findings-api
docker build -t findings-api:dev .
```

- `.` 是 build context(当前目录 = `findings-api`),Docker 会按 `.dockerignore` 排除 `*.exe`、`*.test`、`loadcheck/`、`README.md`。
- 第一次会拉 `golang:1.27-alpine` 和 `alpine:3.22`,可能要几分钟;正常会看到每步 `=> ...` 的层,最后是 `naming to docker.io/library/findings-api:dev` 之类。
- 成功后看镜像大小:

```bash
docker images findings-api:dev
```

- 确认没有把 exe / 源码带进最终镜像(可选):

```bash
docker history findings-api:dev
```

**常见失败:**

| 报错 | 原因 / 处理 |
|---|---|
| `addusr: not found` | Dockerfile 拼写错;改成 `adduser` 再 build |
| `pull access denied` / `not found` / `context deadline exceeded` | 拉基础镜像失败:先单独 `docker pull golang:1.27-alpine` 看具体错误;配置 VM 里 Docker 的代理/镜像源;确认 tag 存在。别急着换乱七八糟的镜像 |
| `COPY ... not found` | 你在错的目录 build(不是 `code/findings-api`),或文件没提交/pull 下来 |
| `cannot connect to the Docker daemon` | Docker 服务没起:`sudo systemctl start docker` / `sudo systemctl status docker` |
| `permission denied ... docker.sock` | 当前用户不在 docker 组;见 §1 |

第二三次 build 有缓存会很快;改了代码要重新 `docker build -t findings-api:dev .`(同一个 tag 覆盖)。

---

## 3. Run:`docker run`,注意 8080 可能被 Jenkins 占了

先看 VM 的 8080 有没有占用:

```bash
ss -lntp | grep :8080
```

- 被占(比如 Jenkins)→ **宿主机端口用 18080,容器里还是 8080**:
  ```bash
  docker run --rm -d --name findings-api-test -p 18080:8080 findings-api:dev
  ```
- 8080 空闲:
  ```bash
  docker run --rm -d --name findings-api-test -p 8080:8080 findings-api:dev
  ```

然后看日志:

```bash
docker logs findings-api-test
# 应看到: listening on :8080
```

要点:
- `-p 宿主机:容器`;`EXPOSE 8080` 只是文档,真正映射靠 `-p`。
- `-d` 后台跑;`--rm` 停止后自动删除容器(日志也跟着没);`--name` 方便 logs/stop。
- 想前台看输出:去掉 `-d` 直接 `docker run --rm -p 18080:8080 --name findings-api-test findings-api:dev`(占住终端,Ctrl+C 停)。
- `address already in use` → 换宿主机端口或停掉占用它的容器/进程。

---

## 4. 容器验收(都在 VM 里,`$PORT` 换成你映射的宿主机端口)

```bash
PORT=18080
curl -i http://localhost:$PORT/health
curl -i http://localhost:$PORT/findings
curl -i http://localhost:$PORT/stats
```

| 检查 | 预期 |
|---|---|
| `/health` | 200 JSON `{"status":"ok"}` |
| `/findings` | 200,5 条 |
| `/stats` | total 5、unique_cve 3、high 2/medium 2/low 1 |

合法 POST(Linux bash 用 here-doc 写文件,避免引号问题):

```bash
cat > /tmp/body-valid.json <<'EOF'
{"host":"10.0.0.4","port":8443,"severity":"high","cve":"CVE-2024-0006"}
EOF
curl -i -X POST "http://localhost:$PORT/findings" \
  -H "Content-Type: application/json" \
  --data-binary @/tmp/body-valid.json
```

应 201 + JSON 回显;之后:
- `curl -s "http://localhost:$PORT/findings"` → **6 条**;
- `/stats` → total 6、unique_cve 4、high 3/medium 2/low 1。

错误路线:
```bash
curl -i "http://localhost:$PORT/findings?min=urgent"      # 400 JSON {"error":...}
curl -i "http://localhost:$PORT/nope"                    # 404 JSON
curl -i -X PUT "http://localhost:$PORT/findings"          # 405 JSON + Allow: GET,POST
curl -i -X POST "http://localhost:$PORT/findings" -H "Content-Type: application/json" --data-binary '{"host":"x"}'   # 400 JSON
```

安全/进程/状态:
```bash
docker inspect --format '{{.Config.User}}' findings-api-test   # appuser(非 root)
docker exec findings-api-test id                                # uid=10001
docker port findings-api-test                                   # 8080/tcp -> 0.0.0.0:18080
docker logs findings-api-test                                   # 看服务端日志
docker restart findings-api-test                                # 重启
sleep 1; curl -s "http://localhost:$PORT/findings"              # 回到 5 条:只写内存,重启丢失,预期
docker stop findings-api-test                                   # 停;因 --rm 容器自动删
```

> 容器里的 `findings.json` 是镜像里带的**样例 5 条**,和宿主机的那个不是一份文件(没挂 volume)。POST 只改内存;`docker restart` 后回到 5 条是正确行为,不是 bug。

---

## 5. 把实测过的 Docker 命令写回 README

现在 README 的 `# Docker` 是空的——**等你真的 build/run 通再写**。至少包含:

- 前提:已装 Docker(本次在 Linux VM 验证,镜像基于 Linux;Windows 无 Docker 不影响)。
- 在 `code/findings-api` 目录:
  ```bash
  docker build -t findings-api:dev .
  docker run --rm -p 8080:8080 findings-api:dev
  ```
- 8080 被占时用 `-p 18080:8080`,并给对应 `curl` 端口。
- 容器里是 `findings.json` 的 5 条样例;POST 只写内存、重启容器回到 5 条,无 volume 持久化。
- 可以附你实际验证的环境:`Docker version xx`、`uname -a` 的 Linux 发行版(简洁一行)。

顺手修:README 里 `进攻学习` → `仅供学习`;curl 代码块改成 `powershell`(或统一成 bash,与你的截图一致)。改完 commit + push。

---

## 6. 【可AI辅助】今天的 Step:让 AI 做"对抗性审查",但先别让它改代码

这是你练 agent 用法的第一个固定动作——**不是让 AI 帮你写新功能**,而是让它挑毛病,你当裁判。

**发给 AI 的模板(可以直接用,把文件内容贴进去/或 @ 文件):**

```text
只做审查,不要改文件。
上下文:这是个 Go 1.27 标准库 HTTP 服务,用多阶段 Dockerfile 打包;在 Linux VM 上跑 Docker;构建前目录是 code/findings-api,里面还有 *.exe 构建产物和 loadcheck/ 子目录。
约束:不要建议改业务功能、不要建议引入新依赖;只审查 Dockerfile、.dockerignore 和 README 的 Docker 段。
请输出:
1) 会让 docker build/docker run 失败的点;
2) 镜像安全/体积问题(如 root、多余文件、缓存);
3) README 命令实际跑不通的点。
每条给:触发条件 / 为什么 / 怎么验证 / 你的信心等级(高/中/低或需要验证)。不要泛泛而谈。
```

**你自己要做的:**
- 逐条判断:是事实、是错的、还是需要验证?每条至少用 `docker build`/`docker run`/`docker inspect`/实际执行 README 命令来验证;不盲信,也不要不看就全否。
- 只采纳你验证过的问题,自己动手改;改完重跑 build/run 和至少核心 curl。
- 记录 1–2 条"AI 提醒后我验证发现的问题"(或"AI 说错了")——这就是面试可讲的 AI 使用经验。

**这一步在教什么:** 怎么用"上下文 + 约束 + 要求可验证/标注不确定"的提示词;怎么先用审查模式而不是生成模式;怎么把 AI 当"对手"而不是答案机。详见 `速查/AI时代学习方法-速查.md`。

---

## 7. 算法:只出现一次的数字(LC 136,25min)

- 文件:`code/suanfa/singleNumber.go`;签名 `func singleNumber(nums []int) int`
- 题意:数组里除了某个元素只出现一次,其余每个元素都出现两次;找出只出现一次的那个。
- 用例:`[2,2,1]→1`,`[4,1,2,1,2]→4`,`[1]→1`,`[1,1,2]→2`
- 提示(卡住才看):**异或**——`a^a=0`,`a^0=a`,`0^n=n`;把所有数异或起来,成对的消掉,剩下的就是答案。O(n) 时间、O(1) 空间。
- 做完在 `code/suanfa/main.go` 的 switch 加一个 case;`gofmt -w .`。

---

## 8. 今天做到什么算完

- [ ] Dockerfile 拼写修好(`adduser`),LC121 已提交,`gofmt` 干净
- [ ] VM `git pull` 后 `docker build -t findings-api:dev .` 成功;记录 image ID/大小
- [ ] `docker run` 起来,VM 内 curl:health / findings 5 / stats 5 3 2 2 1 / 合法 POST→201＋6 条 / 非法→400 JSON / 404 / 405 / 413 抽查
- [ ] 非 root(uid 10001)、`docker restart` 回到 5 条(预期)、`docker stop` 后容器消失
- [ ] README Docker 段写的是实测命令;`进攻`→`仅供` 修好;commit+push
- [ ] 【可AI辅助】对抗性审查做了一轮:每条都验证过,记录真假
- [ ] LC136 通过;全部改动 push;`git status` 干净
