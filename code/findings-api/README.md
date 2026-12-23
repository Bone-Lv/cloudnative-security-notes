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

