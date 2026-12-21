# 介绍

## 历史

![image-20261206215432524](./assets/image-20261206215432524.png)

## 功能

![image-20261206215725764](./assets/image-20261206215725764.png)

![image-20261206220205479](./assets/image-20261206220205479.png)

# Jenkins CI/CD的流程

![image-20261206230519590](./assets/image-20261206230519590.png)

![image-20261206230738785](./assets/image-20261206230738785.png)

# 部署Jenkins

![image-20261206231114310](./assets/image-20261206231114310.png)

> 也可以直接用docker拉取

### 具体命令

```powershell
# ① 确认 Docker 活着
docker ps

# ② 拉镜像(最慢的一步,拉起来就去做概率论)
docker pull jenkins/jenkins:lts

# ③ 一小时后回来,起容器
docker run -d --name jenkins -p 8080:8080 -p 50000:50000 `
  -v jenkins_home:/var/jenkins_home `
  jenkins/jenkins:lts

# ④ 等 30 秒,拿初始密码
docker exec jenkins cat /var/jenkins_home/secrets/initialAdminPassword

# ⑤ 浏览器开 http://localhost:8080,粘贴密码
722e69299e024e5d8e5914f265995b0c
```

![image-20261207131151681](assets/image-20261207131151681.png)

![image-20261207131215522](assets/image-20261207131215522.png)

![image-20261207134741622](assets/image-20261207134741622.png)

![image-20261207134806701](assets/image-20261207134806701.png)

![image-20261207140318228](assets/image-20261207140318228.png)

> 容器配置一般都是很这样的

# Jenkins的使用

![image-20261207140531557](assets/image-20261207140531557.png)

## 权限分配

![image-20261207142320110](assets/image-20261207142320110.png)

![image-20261207142642508](assets/image-20261207142642508.png)

