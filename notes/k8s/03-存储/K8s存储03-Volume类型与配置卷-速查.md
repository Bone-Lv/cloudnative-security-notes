# K8s 存储(三):Volume 类型与配置卷(补存储前半 Day1)

> **用在哪**:2027-01-03(Day8)补存储前半 Day1。配套:笔记 `笔记03-Volume类型与配置卷.md`、实验 `实验03-ConfigMap与Secret配置卷.md`。
> **先说明**:01/02 已学的是 emptyDir、hostPath、PV/PVC 静态绑定、StorageClass + local-path 动态供给(存储后半)。今天补的是 **Volume 基础细节 + 配置类卷(ConfigMap / Secret / downwardAPI / projected)**;明天(1/4)补 NFS / local PV / CSI / ephemeral。**今天不重做 01/02 的实验。**
> 官方原文:[卷(Volumes)](https://kubernetes.io/zh-cn/docs/concepts/storage/volumes/) · [ConfigMap](https://kubernetes.io/zh-cn/docs/concepts/configuration/configmap/) · [Secret](https://kubernetes.io/zh-cn/docs/concepts/configuration/secret/) · [Downward API](https://kubernetes.io/docs/concepts/workloads/pods/downward-api/) · [Projected Volumes](https://kubernetes.io/docs/concepts/storage/projected-volumes/)。

## 0. 今天在整个存储图里的位置

| 卷类型 | 数据从哪来 | 删除 Pod 后数据 | 更新行为 |
|---|---|---|---|
| emptyDir | 节点临时目录(随 Pod) | 删 | 不涉及(可读写) |
| hostPath | 节点上的路径 | 还在(同节点) | 文件系统实时 |
| local PV | 节点本地路径 + PV nodeAffinity | 看 PV/PVC(本地数据还在) | 文件系统实时 |
| NFS | 外部 NFS 服务器 | 看 NFS server | 存储侧实时 |
| **ConfigMap / Secret** | API 对象(配置/敏感数据) | 对象还在;挂载内容随 Pod 消失 | **最终更新**(有延迟);env/subPath 不更新 |
| **downwardAPI** | Pod 元数据(name/labels/annotations…) | Pod 没了就没了 | Pod 元数据变了最终更新 |
| **projected** | 多个源合并进同一目录 | 源对象还在 | 同各源 |
| PVC(PV 后端) | 后端存储(hostPath/local/NFS/云盘/CSI…) | 看 PV/PVC 生命周期 | 看后端 |

**一句话**:ConfigMap/Secret/projected 是"把配置当文件/环境变量送进容器",不是持久化存储;PV/PVC 是"申请一块存储"。

## 1. Volume 基础细节(之前只带过一句)

- Volume 定义在 **Pod** 的 `spec.volumes`;容器通过 `spec.containers[].volumeMounts` 把某个 volume 挂到容器里的路径。**一个 Pod 里多个容器可以用不同的 mountPath 挂同一个 volume。**
- `volumeMounts[].name` 必须对应 `volumes[].name`;**同一个容器里 `mountPath` 不能重复**(要挂多个文件可以用 `items` + 不同 `path`,或 `subPath` 挂到不同文件名)。
- `readOnly: true`:把这个挂载点在容器里设成只读(ConfigMap/Secret 卷本身也是只读的;`hostPath`/`emptyDir` 可写)。
- `subPath`:只挂 volume 里的某个子目录或单个文件(如 `mountPath: /etc/greeting.txt`,`subPath: greeting.txt`)。
  - **坑:ConfigMap/Secret 的更新不会传播到 `subPath` 挂载的副本**;需要自动更新的配置用整卷挂载(`mountPath: /etc/app-config`)。
  - `subPathExpr` 可以用环境变量拼 subPath(知道即可)。
- 容器**重启**(Pod 不删)时,volume 数据仍在;Pod **删除/重建**时,各类型按自己的生命周期处理(见上表)。
- 查字段:`kubectl explain pod.spec.volumes`、`kubectl explain pod.spec.containers.volumeMounts`。

## 2. ConfigMap 卷

- ConfigMap 是 API 对象(`v1/ConfigMap`),`data` 放 UTF-8 字符串、`binaryData` 放 base64 二进制;每个 key 在挂载目录里变成**一个文件**(文件内容是该 key 的值)。
- 常用字段:

| 字段 | 默认/取值 | 作用 |
|---|---|---|
| `configMap.name` | 必填 | 引用同 namespace 的 ConfigMap |
| `configMap.items[]` | 全部 key | 用 `key` + `path` 只映射部分 key/改相对路径 |
| `configMap.defaultMode` | `0644` | 挂载文件的权限(八进制);目录权限不受它控制 |
| `configMap.optional` | `false` | true 时 ConfigMap 不存在也能起 Pod(挂载目录为空) |
| `ConfigMap.immutable` | `false` | true 后不能改 data/binaryData,也不能删了重建同名的来改 |

- 挂载的 ConfigMap 是**只读**的;Pod 和 ConfigMap 必须在同一 namespace。
- **更新传播**:已经在卷里使用的 ConfigMap 被更新后,kubelet 会周期性同步 + 缓存,文件内容**最终更新**,不是瞬时(可能几十秒到一两分钟;官方说最大延迟 ≈ kubelet 同步周期 + 缓存传播延迟)。
- **为什么 `ls -l` 看到 `lrwxrwxrwx`**:kubelet 用 atomic writer 组织 ConfigMap/Secret 卷目录:`/etc/app-config/greeting.txt` 是指向 `..data/greeting.txt` 的**符号链接**,`..data` 又指向 `..<timestamp>/` 目录;真正带 `defaultMode` 权限的文件在那个时间戳目录里。Linux 上符号链接的权限永远显示 `lrwxrwxrwx`(且不生效),**看真实权限用 `ls -lL` 或 `ls -l /etc/app-config/..data/`**;更新时 kubelet 原子切换 `..data` 链接。
- **不更新**的两种情况:① 作为环境变量(`envFrom` / `valueFrom.configMapKeyRef`)注入的,容器启动时就固定了;② `subPath` 挂载的副本不更新。
- 典型用途:挂 nginx.conf、app.properties、feature flags、初始化配置。
- 例子:

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: app-config
  namespace: storage-lab
data:
  greeting.txt: "hello-v1"
  app.properties: "mode=dev"
---
# Pod 里:
volumes:
  - name: config
    configMap:
      name: app-config
      defaultMode: 0640
      # items:
      #   - key: greeting.txt
      #     path: greeting.txt
# container 里:
volumeMounts:
  - name: config
    mountPath: /etc/app-config
    readOnly: true
```

## 3. Secret 卷

- Secret 是 API 对象(`v1/Secret`),用来放密码、token、证书等敏感小数据。`data` 的值是 **base64 编码**;`stringData` 可以直接写明文(合并进 data 时会编码)。
- **base64 不是加密**,只是编码;`kubectl get secret -o yaml` 里看到一串 base64 不代表安全。etcd 里是否加密取决于集群是否配置了 encryption at rest;默认不加密。真正的保护靠 RBAC(限制谁能 get/list/watch Secret)+ 不提交到 Git + 必要时 etcd 加密。
- 卷挂载:`volumes[].secret.secretName`;挂载后容器里看到的文件内容是**解码后的原文**;默认权限 0644(`defaultMode` 可改);Secret 卷由 kubelet 存在 **tmpfs(内存)** 里,不写到节点持久磁盘。
- 更新传播:与 ConfigMap 类似,最终更新;环境变量 / `subPath` 不更新。
- 例子:

```yaml
# 创建(不把明文写进 YAML):
kubectl -n storage-lab create secret generic db-secret \
  --from-literal=username=app --from-literal=password='s3cr3t-demo'
---
# Pod 里:
volumes:
  - name: secret
    secret:
      secretName: db-secret
      defaultMode: 0400
# container 里:
volumeMounts:
  - name: secret
    mountPath: /etc/db-secret
    readOnly: true
```

- 安全提醒(后面 RBAC/准入会展开):Secret 的 `get/list/watch` 权限很敏感;普通应用不要挂 `default` SA 的 token;能不用 Secret 明文 env 就不用;用 `readOnly` + 最小权限;Secret 更新不是加密轮换。

## 4. downwardAPI(把 Pod 元数据写进文件)

- `downwardAPI` 卷把 Pod 自身的元数据暴露成文件;可用字段常见:
  - `metadata.name`、`metadata.namespace`、`metadata.uid`
  - `metadata.labels['<KEY>']`、`metadata.annotations['<KEY>']`(某个 label/annotation 的值)
- 写法:`items[].path` + `items[].fieldRef.fieldPath`;`defaultMode` 设权限。
- **env 与 volume 的差别**:体积/文件可以批量暴露且能被程序读取;env 在容器启动时固定,volume 文件会随 Pod 元数据变化最终更新。另有一部分字段只支持 env(如 `spec.nodeName`、`status.podIP` 等),不要死记,查官方往下看。
- 例子:

```yaml
volumes:
  - name: podinfo
    downwardAPI:
      defaultMode: 0644
      items:
        - path: "name"
          fieldRef:
            fieldPath: metadata.name
        - path: "team"
          fieldRef:
            fieldPath: metadata.labels['team']
        - path: "owner"
          fieldRef:
            fieldPath: metadata.annotations['owner']
# container:
volumeMounts:
  - name: podinfo
    mountPath: /etc/podinfo
    readOnly: true
```

## 5. projected(把多个源合并进一个目录)

- `projected` 卷把多个已有卷源 **映射到同一个目录**:常见 sources 有 `configMap`、`secret`、`downwardAPI`、`serviceAccountToken`(客户端 token 会自动轮换,知道即可)。
- 每个 source 可以有自己的 `items` + `path`;projected 卷顶层的 `defaultMode` 可以统一设默认权限。
- 与"单独挂多个卷"的区别:文件都在同一目录、一个 `volumeMount` 就能拿到多来源配置;适合把配置 + 密钥 + Pod 信息拼在一个目录(如 `/etc/app/`)。
- 例子:

```yaml
volumes:
  - name: all
    projected:
      defaultMode: 0644
      sources:
        - configMap:
            name: app-config
            items:
              - key: greeting.txt
                path: config/greeting.txt
        - secret:
            name: db-secret
            items:
              - key: username
                path: secret/username
        - downwardAPI:
            items:
              - path: podinfo/name
                fieldRef:
                  fieldPath: metadata.name
# container:
volumeMounts:
  - name: all
    mountPath: /etc/all
    readOnly: true
```

## 6. 易错点速记

| 易错点 | 正确理解 |
|---|---|
| "ConfigMap/Secret 改了就立刻生效" | 整卷挂载最终更新,有延迟;env / subPath 不更新 |
| "Secret 的 base64 就是加密" | 只是编码;保护靠 RBAC/etcd 加密/权限 |
| "ConfigMap 可以在别的 namespace 引用" | 必须同 namespace;不存在且非 optional → Pod 卡 ContainerCreating |
| "挂进去的 ConfigMap 可以改" | 挂载卷只读;要改改 API 对象,不是改文件 |
| "subPath 和整卷一样会自动更新" | subPath 不接收更新;需要更新就别用 subPath |
| "downwardAPI 能暴露所有字段" | 只支持部分字段;env 与 volume 支持范围不同 |
| "卷目录里 ls -l 全是 lrwxrwxrwx,defaultMode 没生效" | 那是符号链接,权限显示恒为 777;真实权限看 `ls -lL` 或 `..data/` 里的目标文件,0640/0400 仍生效 |

## 7. 实验 03(Day8 1/3,约 90min):ConfigMap / Secret / subPath / downwardAPI / projected

**前置状态自检**:`kubectl get ns storage-lab` 期望 NotFound(若在,先 `kubectl delete ns storage-lab` 等它消失);三台节点 Ready;`git status --short` 干净。**不需要 local-path / PVC**(01/02 已学,不重做);不动其他 namespace。

**A. 建 namespace + ConfigMap + Secret + Pod `config-demo`**

```bash
kubectl create namespace storage-lab
```

`config-demo.yaml`(完整可 apply):

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: app-config
  namespace: storage-lab
data:
  greeting.txt: "hello-v1"
  app.properties: "mode=dev"
---
apiVersion: v1
kind: Secret
metadata:
  name: db-secret
  namespace: storage-lab
type: Opaque
stringData:
  username: app
  password: s3cr3t-demo
---
apiVersion: v1
kind: Pod
metadata:
  name: config-demo
  namespace: storage-lab
  labels:
    team: blue
  annotations:
    owner: lab
spec:
  containers:
    - name: app
      image: nginx:alpine
      command: ["sleep", "3600"]
      volumeMounts:
        - name: config
          mountPath: /etc/app-config
          readOnly: true
        - name: secret
          mountPath: /etc/db-secret
          readOnly: true
        - name: greeting
          mountPath: /etc/greeting.txt
          subPath: greeting.txt
          readOnly: true
        - name: podinfo
          mountPath: /etc/podinfo
          readOnly: true
  volumes:
    - name: config
      configMap:
        name: app-config
        defaultMode: 0640
    - name: secret
      secret:
        secretName: db-secret
        defaultMode: 0400
    - name: greeting
      configMap:
        name: app-config
        items:
          - key: greeting.txt
            path: greeting.txt
    - name: podinfo
      downwardAPI:
        defaultMode: 0644
        items:
          - path: "name"
            fieldRef:
              fieldPath: metadata.name
          - path: "team"
            fieldRef:
              fieldPath: metadata.labels['team']
          - path: "owner"
            fieldRef:
              fieldPath: metadata.annotations['owner']
```

```bash
kubectl apply -f config-demo.yaml
kubectl -n storage-lab get pod config-demo -o wide -w     # 等 Running(Ctrl+C 退出)
```

**应看到**:
- `kubectl -n storage-lab get configmap app-config -o yaml` 有 `greeting.txt`、`app.properties`;
- `kubectl -n storage-lab get secret db-secret -o yaml` 里 `data` 是 base64(不是明文);`stringData` 合并进 data 后不再显示;
- Pod `config-demo` Running。

**B. 读文件、看权限(验证"key→文件/解码/defaultMode")**

```bash
kubectl -n storage-lab exec config-demo -- ls -lL /etc/app-config /etc/db-secret /etc/podinfo
# 也可以看真实文件: ls -l /etc/app-config/..data/
kubectl -n storage-lab exec config-demo -- cat /etc/app-config/greeting.txt; echo
kubectl -n storage-lab exec config-demo -- cat /etc/app-config/app.properties; echo
kubectl -n storage-lab exec config-demo -- cat /etc/db-secret/username; echo
kubectl -n storage-lab exec config-demo -- cat /etc/db-secret/password; echo
kubectl -n storage-lab exec config-demo -- cat /etc/greeting.txt; echo
kubectl -n storage-lab exec config-demo -- cat /etc/podinfo/name; echo
kubectl -n storage-lab exec config-demo -- cat /etc/podinfo/team; echo
kubectl -n storage-lab exec config-demo -- cat /etc/podinfo/owner; echo
```

**应看到**:用 `ls -lL`(解引用软链)看到 `/etc/app-config` 下有两个文件(greeting.txt/app.properties),权限 `-rw-r-----`(0640);`/etc/db-secret` 下两个文件,权限 `-r--------`(0400);`/etc/podinfo` 下三个文件,权限 `-rw-r--r--`(0644);输出 `hello-v1`、`mode=dev`、`app`、`s3cr3t-demo`、`hello-v1`、`config-demo`、`blue`、`lab`。**直接 `ls -l` 会看到 `lrwxrwxrwx ... -> ..data/...`(符号链接),不是真实权限;真实文件在 `..data/` 指向的时间戳目录里。Secret 文件里是解码后的明文(仅用于本地学习实验)。**

**C. 改 ConfigMap:整卷最终更新,subPath 不更新**

```bash
kubectl -n storage-lab patch configmap app-config --type merge -p '{"data":{"greeting.txt":"hello-v2"}}'
sleep 60
kubectl -n storage-lab exec config-demo -- cat /etc/app-config/greeting.txt; echo
kubectl -n storage-lab exec config-demo -- cat /etc/greeting.txt; echo
# 若第一行还没变成 hello-v2:再等 30–60s 重查(同步有延迟,最多可能 1–2 分钟);
# 第二行(subPath)应一直是 hello-v1
```

**应看到**:`/etc/app-config/greeting.txt` 最终 **hello-v2**(整卷挂载);`/etc/greeting.txt`(subPath)**仍然 hello-v1**。这就是"配置文件热更新"和"subPath 例外"。

**D. projected 卷 (`projected-demo`)**

`projected-demo.yaml`:

```yaml
apiVersion: v1
kind: Pod
metadata:
  name: projected-demo
  namespace: storage-lab
spec:
  containers:
    - name: app
      image: nginx:alpine
      command: ["sleep", "3600"]
      volumeMounts:
        - name: all
          mountPath: /etc/all
          readOnly: true
  volumes:
    - name: all
      projected:
        defaultMode: 0644
        sources:
          - configMap:
              name: app-config
              items:
                - key: greeting.txt
                  path: config/greeting.txt
          - secret:
              name: db-secret
              items:
                - key: username
                  path: secret/username
          - downwardAPI:
              items:
                - path: podinfo/name
                  fieldRef:
                    fieldPath: metadata.name
```

```bash
kubectl apply -f projected-demo.yaml
kubectl -n storage-lab get pod projected-demo -o wide -w     # 等 Running(Ctrl+C 退出)
kubectl -n storage-lab exec projected-demo -- find /etc/all -type f
kubectl -n storage-lab exec projected-demo -- sh -c 'cat /etc/all/config/greeting.txt; echo; cat /etc/all/secret/username; echo; cat /etc/all/podinfo/name; echo'
```

**应看到**:`find` 列出 `config/greeting.txt`、`secret/username`、`podinfo/name`;输出 `hello-v2`(因为 C 已更新 ConfigMap)、`app`、`projected-demo`。projected 把三个来源合到一个 `/etc/all` 目录。

**E. 清理**

```bash
kubectl delete namespace storage-lab
kubectl get ns storage-lab        # 期望 NotFound
```

**每组记录**:命令 + 关键真实输出 + 一句自己的结论 → 写进 `实验03-ConfigMap与Secret配置卷.md`。

**异常先停**:Pod 卡 `ContainerCreating` → `kubectl -n storage-lab describe pod config-demo` 看 Events(多半是 ConfigMap/Secret 名字/namespace 不对);`cat` Permission denied → 检查 `defaultMode`/`readOnly`;文件没更新 → 等够时间、确认是整卷(不是 subPath)、不是 env;`kubectl get secret` 显示 base64 正常;`patch` 后看 `kubectl -n storage-lab get configmap app-config -o yaml` 是否确实改了。拿不准把输出发我,不要硬删别的对象。

## 8. 自测 5 问(先合上速查写,再对答案)

1. ConfigMap 卷里每个 key 变成什么?怎么只把某一个 key 挂到指定文件路径?整卷挂载和 `subPath` 挂载在更新行为上有什么不同?
2. ConfigMap/Secret 卷的更新传播什么时候生效?哪些方式不会更新?
3. Secret 的 base64 是加密吗?挂进容器后文件内容是 base64 还是解码后?Secret 卷存在节点的什么位置?默认权限是多少、怎么改成只读更严格?
4. `downwardAPI` 卷可以暴露 Pod 的哪些字段?env 注入和 volume 挂载的区别是什么?
5. `projected` 卷是什么?把 ConfigMap + Secret + downwardAPI 合并挂载有什么好处?

## 9. 参考答案(先自己写完再看)

1. 每个 key 变成挂载目录下的一个同名文件,文件内容是该 key 的值;只挂某一个 key 用 `configMap.items` 写 `key` + `path`(再配 `volumeMounts` 的 `mountPath`/`subPath` 或不配 subPath)。整卷挂载的 ConfigMap 更新会最终传播到文件;`subPath` 挂载的是副本,不会更新;env 注入也不更新。
2. 卷挂载的会最终更新(有延迟,可能几十秒到 1–2 分钟;kubelet 周期同步+缓存);env、`subPath` 不更新;`immutable: true` 的 ConfigMap/Secret 不能改;Pod 启动后再改 API 对象才可能看到更新,但 subPath 永不更新。
3. base64 只是编码不是加密;挂载进容器后看到的是 base64 解码后的原文(Secret 体积在 API 里是 base64);Secret 卷由 kubelet 存在 tmpfs(内存),不写节点持久磁盘;默认 0644,可用 `defaultMode: 0400` 更严格(并建议 `readOnly: true`);保护还靠 RBAC 限制谁能读 Secret,以及 etcd encryption at rest。
4. 常见 `metadata.name`、`metadata.namespace`、`metadata.uid`、`metadata.labels['key']`、`metadata.annotations['key']` 等;env 在容器启动时固定,volume 文件随 Pod 元数据变化最终更新;另有一些字段只支持 env(如 `spec.nodeName`、`status.podIP` 等),以官方文档为准。
5. `projected` 是一个卷把多个源(configMap/secret/downwardAPI/serviceAccountToken 等)映射到同一目录;好处是配置、密钥、Pod 信息拼在一个目录/一个 volumeMount,不用挂多个卷;每个 source 可单独 `items`/`path`;更新行为同各自的源。

## 10. 官方文档

- 卷(Volumes):https://kubernetes.io/zh-cn/docs/concepts/storage/volumes/
- ConfigMap:https://kubernetes.io/zh-cn/docs/concepts/configuration/configmap/
- Secret(含 security / least privilege):https://kubernetes.io/zh-cn/docs/concepts/configuration/secret/
- Downward API(Pod 信息通过文件暴露):https://kubernetes.io/docs/concepts/workloads/pods/downward-api/
- Projected Volumes:https://kubernetes.io/docs/concepts/storage/projected-volumes/

> 以上核对自 Kubernetes 官方文档(2026-12 抓取);字段/行为与你集群版本不一致时以 `kubectl explain` 为准,先停、先发我。
