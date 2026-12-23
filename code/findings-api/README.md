# 简介

> 本产品在主机搭建起服务监听8080端口,提供三个接口,通过访问接口可以实现以下功能
>
> 1. 查看服务健康状态
> 2. 统计json文件信息 
> 3. 根据条件查询对应的bug信息 
> 4. 添加bug信息

# 快速开始

> !!!Go 版本要求 : 1.27.5

```powershell
cd code/findings-api
go run .
# 显示listening on 8080
# 必须在当前目录运行因为json文件在该目录中
```

# 接口

## GET /health

```powershell
curl.exe -i -X GET http://localhost:8080/health
```

![image-20261223125821446](assets/image-20261223125821446.png)

## GET /findings

> - min: 可为空,默认为low, 阈值: low < medium < high
> - host: 可为空,默认不筛选
> - port: 1 - 65535 

```powershell
curl.exe -i -X GET http://localhost:8080/findings?min=medium
```

![image-20261223130408390](assets/image-20261223130408390.png)

## POST /findings

### 合法body:

> {"port":8080,"host":"10.0.0.1","severity":"low"}

### 校验规则

| 参数     | 默认值        | 校验规则        |
| -------- | ------------- | --------------- |
| port     | 必填          | 1 - 65535       |
| host     | 必填          | 无              |
| severity | 必填          | low/medium/high |
| cve      | 可选,默认为"" | 无              |

### 状态码: 201

```powershell
curl.exe -i -X POST http://localhost:8080/findings `  
-H "Content-Type: application/json" `  
-d '{\"port\":8080,\"host\":\"10.0.0.1\",\"severity\":\"low\"}'
```

![image-20261223132149963](assets/image-20261223132149963.png)

## GET /stats

### 返回参数

| 参数名      | 意义                                      |
| ----------- | ----------------------------------------- |
| total       | 共有多少个finding                         |
| unique_cve  | 唯一cve的数量                             |
| by_severity | 根据severity降序排列并统计数量            |
| by_host     | 根据findings数量进行降序排序,host升序排列 |

```powershell
 curl.exe -i http://localhost:8080/stats
```

![image-20261223132430990](assets/image-20261223132430990.png)

# 错误响应

> 统一返回{"error":"......"}

| 状态码 | 意义                                 |
| ------ | ------------------------------------ |
| 400    | "bad request"用户请求错误            |
| 404    | "not found"访问到了未知路由          |
| 405    | "method not allowed"用了错误的方法   |
| 413    | "request body too large" body大于1mb |

# 数据与限制

> 1. 目前只将新加入的数据读取到内存中,没实现数据持久化,一旦关机数据重置
> 2. 启动读一次到内存
> 3. 无认证,tls,单进程
> 4. 仅供学习/演示用途

# 项目结构

>main.go
>
>handler.go
>
>finding.go
>
>response.go
>
>findings.json
>
>Dockerfile
>
>.dockerignore
>
>loadcheck/
>
>​	/main.go

# Docker

## 前提

> - 安装docker本次基于linux中的docker验证
> - 运行前先确认`8080`是否被`占用`

## 操作过程

```bash
# 进入工作目录(从仓库根目录执行该命令)
cd code/findings-api

# 依据dockerfile构建镜像
docker build -t findings-api:dev .
docker run --rm -p 8080:8080 --name findings-api-test findings-api:dev
```

> 如果`容器名字重复`,将同名的容器删掉,再重新起一个
>
> ```bash
> docker rm -f findings-api-test && docker run --rm -p 8080:8080 --name findings-api-test findings-api:dev
> ```

## 注意事项

> - 8080端口如果被占用了就尝试用别的端口-p 18080:8080
> - 容器里的findings.json是5条样例;`POST`只写内存,重启容器回到5条,没有持久化

## 运行环境

>Docker version 29.10.1, build c48360f
>
>Linux docker 5.14.0-687.10.1.el9_8.0.1.x86_64 #1 SMP PREEMPT_DYNAMIC Sun May 24 12:01:19 UTC 2026 x86_64 x86_64 x86_64 GNU/Linux

## 测试

> 这里的port应为`实际监听`的端口号

```bash
PORT=8080
curl -i http://localhost:$PORT/health
curl -i http://localhost:$PORT/findings
curl -i http://localhost:$PORT/stats

# post
cat > /tmp/body-valid.json <<'EOF'
{"host":"10.0.0.4","port":8443,"severity":"high","cve":"CVE-2024-0006"}
EOF
curl -i -X POST "http://localhost:$PORT/findings" \
  -H "Content-Type: application/json" \
  --data-binary @/tmp/body-valid.json
  
# 错误路线:
curl -i "http://localhost:$PORT/findings?min=urgent"      # 400 JSON {"error":...}
curl -i "http://localhost:$PORT/nope"                    # 404 JSON
curl -i -X PUT "http://localhost:$PORT/findings"          # 405 JSON + Allow: GET,POST
curl -i -X POST "http://localhost:$PORT/findings" -H "Content-Type: application/json" --data-binary '{"host":"x"}'   # 400 JSON

# 安全/进程/状态:
docker inspect --format '{{.Config.User}}' findings-api-test   # appuser(非 root)
docker exec findings-api-test id                                # uid=10001
docker port findings-api-test                                   # 8080/tcp -> 0.0.0.0:18080
docker logs findings-api-test                                   # 看服务端日志
docker restart findings-api-test                                # 重启
sleep 1; curl -s "http://localhost:$PORT/findings"              # 回到 5 条:只写内存,重启丢失,预期
docker stop findings-api-test                                   # 停;因 --rm 容器自动删

```

