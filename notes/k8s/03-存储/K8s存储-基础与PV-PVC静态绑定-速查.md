# K8s 存储(一):Volume 基础与 PV/PVC 静态绑定(1/1 Day6)

> 2027-01-01(周五)配套速查。先读 §1–§5,再做实验 07(§6)。**今天不安装任何 provisioner,也不做动态供给实验**;`StorageClass` 先学概念。
> 官方原文:[卷(Volumes)](https://kubernetes.io/zh-cn/docs/concepts/storage/volumes/) · [持久卷(Persistent Volumes)](https://kubernetes.io/zh-cn/docs/concepts/storage/persistent-volumes/) · [存储类(StorageClass)](https://kubernetes.io/zh-cn/docs/concepts/storage/storage-classes/) · [动态卷供给](https://kubernetes.io/zh-cn/docs/concepts/storage/dynamic-provisioning/) · 教程:[配置 Pod 以使用 PersistentVolume 作为存储](https://kubernetes.io/zh-cn/docs/tasks/configure-pod-container/configure-persistent-volume-storage/)。
>
> 实验设计核对过:官方教程的 hostPath PV + PVC 静态绑定**不要求存在同名 StorageClass 对象**;关键顺序是 **先 PV、后 PVC**。

---

## 0. 今天要建立的整张图

你要能回答一句话:**数据存在哪、跟谁一起生灭、Pod 删了还在不在、能不能跨节点。**

```
Pod.spec.volumes(定义在 Pod 上,容器用 volumeMounts 挂进挂载点)
 ├─ emptyDir ─────────── 随 Pod 创建/删除;同一 Pod 的容器共享;Pod 删 → 数据删
 ├─ hostPath ─────────── 节点上的一个目录/文件;删 Pod 还在;只在那台节点上
 └─ persistentVolumeClaim
        │  namespace 内(PVC 是用户/应用侧的"存储申请")
        │  绑定(1 对 1)
        ▼
       PV(集群级,管理员/供给方提供的一块存储)
        │  后端是 hostPath / local / NFS / 云盘 / CSI 卷……
        │  回收策略 Retain / Delete
        ▼
     真实存储(本实验:node01 上的 /tmp/k8s-storage-lab/pv)

动态供给(后面再学):PVC 写 storageClassName → StorageClass + provisioner 自动创建 PV/后端存储
静态绑定(今天):管理员先建好 PV → PVC 按条件匹配并绑定它
```

**三种"生命周期"对照(先有个印象,做完实验回来能自己填这张表):**

| 存储方式 | 定义在哪 | 数据实际在哪 | 删除 Pod 后数据 | 换节点会怎样? | 用途/注意 |
|---|---|---|---|---|---|
| `emptyDir` | Pod 的 volumes | kubelet 给该 Pod 分配的节点本地临时目录 | **删除**(Pod 被移除时) | Pod 换节点会新建空目录 | 临时缓存、同 Pod 容器间共享;不是持久存储 |
| `hostPath` | Pod 的 volumes | **节点**上的指定路径 | **还在**(只要还是同一节点同一路径) | 另一台节点是另一个目录/另一份数据 | 节点级、单节点测试、系统代理;生产慎用 |
| PV/PVC(本实验后端 hostPath) | PV 集群级 / PVC 命名空间 | 后端存储(本实验是 node01 的 hostPath) | **Pod 删了还在**(PVC 还在,PV 还 Bound) | hostPath PV 不自动带节点亲和,Pod 不钉节点可能看到别的节点目录 | PV Retain:删 PVC 后数据还在;Released 后要手工回收 |
| StorageClass | 集群级(模板) | 由 provisioner 创建 PV/后端存储 | 取决于 PV 回收策略(动态 PV 默认 Delete) | 取决于 provisioner/拓扑 | 动态供给;**今天只学概念,不做实验** |

> `hostPath` 单独让 Pod 直接用是"节点目录";把 hostPath 包装成 PV 只是借用这个后端来做"PV/PVC 绑定"实验。**不要误以为 hostPath PV 是生产可用的共享存储。**

---

## 1. Volume 基础

- Volume 定义在 **Pod** 的 `spec.volumes`;容器通过 `volumeMounts` 把某个 volume 挂到容器里的路径(`mountPath`)。
- Volume 属于 Pod(不是容器)。**同一 Pod 的多个容器可以共享同一个 volume**;容器重启(Pod 不删)时 volume 数据保留。
- Volume 的类型决定生命周期:emptyDir / hostPath / PVC / ConfigMap / Secret / projected ……
- `kubectl explain pod.spec.volumes`、`kubectl explain pod.spec.containers.volumeMounts` 可查字段。
- 一个 Pod 里 `volumeMounts[].name` 要对应 `volumes[].name`;`mountPath` 是容器内的挂载点;`subPath` 可以只挂目录/文件的一部分(今天不用)。
- 容器内看到的 `/data` 是挂载点;写 `/data/x` 就是写到对应的 volume,不是容器镜像的可写层。

---

## 2. emptyDir

- **什么时候创建:** Pod 被调度到节点后,kubelet 为该 Pod 创建 emptyDir;只要 Pod 在该节点运行,这个目录就存在。Pod 中的容器都能读写同一份数据。
- **什么时候删:** Pod 从节点被删除(删除 Pod、或 Pod 被重建到别的节点)时,emptyDir 的数据被**永久删除**。容器**重启**不会删 emptyDir;节点上的环境和数据可靠性与节点磁盘有关,不要用于持久数据。
- 默认介质是节点磁盘;`emptyDir.medium: Memory` 表示用内存(tmpfs),会算进内存使用;`sizeLimit` 可限制容量(用磁盘时限制磁盘用量,用内存时限制内存用量)。
- 典型用途:临时缓存、检查点/恢复用的临时目录、同一 Pod 内多容器(如 sidecar)共享文件。
- YAML 形态:

```yaml
volumes:
  - name: shared
    emptyDir: {}
# 容器里:
volumeMounts:
  - name: shared
    mountPath: /data
```

---

## 3. hostPath

- `hostPath` 把**节点**上的文件或目录挂进 Pod;数据在节点磁盘上,**删 Pod 不会删**。
- **只与节点绑定**:同一个 Pod spec 在 node01 和 node02 上会看到各自节点的路径(可能是两份不同的数据)。所以多节点做这种实验必须用 `nodeSelector` 把 Pod 钉在某一台,别让调度器乱放。
- `type` 字段(常用):

| type | 行为 |
|---|---|
| 不写 / `""` | 不做检查,直接挂载 |
| `DirectoryOrCreate` | 路径不存在则创建空目录(kubelet 权限 0755) |
| `Directory` | 必须是已存在的目录 |
| `FileOrCreate` | 不存在则创建空文件(0644;父目录必须存在) |
| `File` | 必须是已存在的文件 |
| `Socket` / `CharDevice` / `BlockDevice` | 必须是已存在的对应类型设备文件 |

- **安全:** hostPath 让容器能访问节点文件系统,权限大;生产环境不要给普通应用用;后面学 Pod Security/准入时会看到"禁 hostPath"策略。官方只在单节点开发/测试里用它模拟存储。
- **hostPath PV 的坑**:把 hostPath 写进 PV 后,PV 是集群级对象,但后端仍在某台节点的本地路径;**PV 不会自动获得 nodeAffinity**(需要自己加节点亲和或用 local 卷),如果 Pod 没有钉在对应节点,可能落到另一台看到另一个本地目录。本实验用 `nodeSelector` 把使用它的 Pod 都钉在 `k8s-node01`。

---

## 4. PV / PVC(今天的重点)

### 4.1 角色与作用域

| 对象 | 作用域 | 谁创建 | 作用 |
|---|---|---|---|
| **PersistentVolume (PV)** | **集群级**(没有 namespace;`kubectl get pv`) | 管理员/存储供给方(或动态供给的 provisioner) | 代表一块集群级存储资源:容量、访问模式、后端类型、回收策略、storageClassName |
| **PersistentVolumeClaim (PVC)** | **有命名空间**(`kubectl get pvc -n storage-lab`) | 用户/应用 | 代表"我要一块满足这些要求的存储":容量请求、访问模式、storageClassName;绑定到某个 PV |
| **使用 PVC 的 Pod** | 有命名空间 | 用户/控制器 | `volumes[].persistentVolumeClaim.claimName: <PVC 名>`;Pod 与 PVC 必须在**同一个 namespace** |

- Pod **只引用 PVC,不直接引用 PV**。PV 与 PVC 是**一对一的绑定**关系。
- 绑定后:PVC 的 `spec.volumeName` 记录 PV 名;PV 的 `spec.claimRef` 记录 `namespace/name`。

### 4.2 绑定(PVC 怎么找到 PV)

静态绑定时,PV 控制器给未绑定的 PVC 找一个**匹配**的 PV,条件至少包括:

1. **`storageClassName` 相同**(字符串一致);
2. **访问模式**能覆盖 PVC 请求(`accessModes` 至少包含 PVC 要的模式);
3. **容量** ≥ PVC 的 `resources.requests.storage`(本实验 PV 1Gi,PVC 要 512Mi → 可以绑);
4. `volumeMode` 匹配(默认 `Filesystem`;块设备是 `Block`);
5. 如果 PVC 写了 `selector`,PV 的 **labels** 要匹配;
6. PV 当前是 Available(未绑定)。

**重要(今天不要被它绕住):** 对静态绑定来说,PV/PVC 上的 `storageClassName` 是**匹配用的字符串**。今天 PV 和 PVC 都写 `storageClassName: storage-lab-manual`,但集群里**没有**叫这个名字的 StorageClass 对象,这是**正常**的:静态绑定不需要同名 StorageClass 对象存在;只有动态供给时才需要 StorageClass 对象和它的 provisioner。
**顺序:先建 PV,再建 PVC**。先把 PVC 建出来控制器可能尝试动态供给并报 `storageclass ... not found` 之类的事件;按顺序来最干净。

**容量**:绑定后 PVC 拿到的是整个 PV。PV 容量 1Gi、PVC 请求 512Mi → 绑定后 PVC 的 `status.capacity` 显示 **1Gi**(不能把 PV "切出 512Mi",一个 PV 只能绑一个 PVC)。

### 4.3 访问模式(AccessModes)

| 模式 | 缩写 | 约束 | 说明 |
|---|---|---|---|
| `ReadWriteOnce` | RWO | **单个节点**读写挂载 | 同节点上的多个 Pod 可以同时用;不是"单个 Pod",跨节点不行 |
| `ReadOnlyMany` | ROX | 多个节点只读 | |
| `ReadWriteMany` | RWX | 多个节点读写 | 需要后端支持(网络存储);hostPath 不支持多节点共享 |
| `ReadWriteOncePod` | RWOP | **单个 Pod** 读写 | 粒度到 Pod;需要 CSI 卷支持 |

> 不是所有存储插件都支持所有模式;hostPath PV 本实验只用 RWO + 单节点 Pod。

### 4.4 回收策略(Reclaim Policy)与 PV 状态

| 策略 | 删除 PVC 后 | 数据 | 说明 |
|---|---|---|---|
| **Retain** | PV 变为 **Released**(不再绑定新 PVC) | **保留**在后端存储(如 hostPath 目录) | 需要管理员手工清理/回收;重新使用:清掉数据、删除重建 PV(或移除 claimRef)并重新建 PVC(大致步骤;v1.29 里 Released 的 PV 不会再自动绑定) |
| **Delete** | PV 对象被删除,后端存储也被 provisioner 删除 | 删 | 动态供给的 PV 默认 Delete(取决于 StorageClass 的 reclaimPolicy);静态 hostPath 实验不用它 |
| Recycle | (已弃用) | 基本清空 | 不要再用;了解名字即可 |

PV 的常见状态(**`kubectl get pv` 的 STATUS 列**):

| 状态 | 含义 |
|---|---|
| `Available` | 空闲,可以绑定给 PVC |
| `Bound` | 已绑定到某个 PVC |
| `Released` | PVC 已删除,PV 还保留(Retain),但不会再自动绑定新 PVC;需要管理员处理 |
| `Failed` | 自动回收失败;需要管理员处理 |

PVC 的常见状态:`Pending`(未绑定)、`Bound`(已绑定)、`Lost`(绑定的 PV 没了)。

**保护 finalizer**:PVC 正被 Pod 使用时加了 `kubernetes.io/pvc-protection`,直接删 PVC 会停在 Terminating,直到没有 Pod 用它;PV 正被 PVC 绑定时有 `kubernetes.io/pv-protection`,删 PV 也会被拖住。所以顺序是:**先删 Pod → 删 PVC → 删 PV**。

---

## 5. StorageClass 与动态供给(今天只学概念,不做实验)

- **StorageClass** 是**集群级**对象,描述"这一类存储怎么被动态创建":`provisioner`(哪个供给方来创建 PV/后端存储)、`parameters`(如类型/区域/路径)、`reclaimPolicy`、`volumeBindingMode`、`allowVolumeExpansion` 等。
- **动态供给流程**:用户只建 PVC(写 `storageClassName`) → PV 控制器/provisioner 发现未绑定的 PVC → 调用该 provisioner 创建 PV 和后端存储 → 绑定 PVC → Pod 使用 PVC。
- **前提**:集群里必须真的有对应的 **provisioner** 在运行(CSI 驱动 + external-provisioner,如 local-path-provisioner、NFS subdir、云盘 CSI 等)。**只在 YAML 里写一个 StorageClass 不等于有 provisioner**;没有 provisioner 的 PVC 会一直 Pending(事件里会说等待 provisioner 创建卷之类的话,具体以实际为准)。
- `volumeBindingMode`:
  - `Immediate`:PVC 一创建就尝试绑定/供给(默认)。
  - `WaitForFirstConsumer`:**等到有 Pod 使用这个 PVC 时才绑定/供给**,这样本地卷可以创建在 Pod 实际要去的节点;本地 PV/local-path 常用它。
- 默认 StorageClass:注解 `storageclass.kubernetes.io/is-default-class: "true"`。没有默认类时,不写 `storageClassName` 的 PVC 不会自动拿到动态供给。
- `kubernetes.io/no-provisioner`:用于"只有静态 local PV、不动态供给"的场景(以后做 local PV 时再见到)。
- **本实验的 `storage-lab-manual` 不是 StorageClass 对象**,只是 PV/PVC 的匹配字符串;`kubectl get storageclass` 里没有它很正常。**今天不要创建 StorageClass,也不要建"想靠 SC 自动供给"的 PVC**;等下一讲准备好了 provisioner 再做动态供给。

---

## 6. 实验 07:emptyDir / hostPath / PV-PVC 静态绑定

> 目标:A 看到同一 Pod 两容器共享 emptyDir、删 Pod 后数据没了;B 看到 hostPath 删 Pod 再建还在;C 看到 PV/PVC 的 Available→Bound、Pod 删了数据还在、删 PVC 后 PV Released 且 node01 上的数据还在;最后清理干净。

### 6.1 前置状态自检(全满足再开始)

- [ ] 节点三台 Ready;所有 Pod 都用 `nodeSelector: kubernetes.io/hostname: k8s-node01` 钉到 node01(hostPath 是本地的,不钉就不可控)。
- [ ] `kubectl get ns storage-lab` → NotFound;若存在,先 `kubectl delete namespace storage-lab`,等它彻底消失。然后 `kubectl create namespace storage-lab`。
- [ ] `kubectl get pv` → 记下输出(期望 `No resources found`;若已有别的 PV 也不删,今天用唯一名字 `pv-storage-lab-hostpath` + 唯一 class `storage-lab-manual`,不会碰它们)。
- [ ] `kubectl get pvc -A` → 记下输出;若以前残留 `pvc-storage-lab-hostpath` 或 `/tmp/k8s-storage-lab` 的东西,先按 §6.6 清理干净再来(重做时要做)。
- [ ] `kubectl get storageclass` → 记下输出;**没有 StorageClass 也完全不影响今天的静态绑定**。
- [ ] `git status --short` 干净(12/31 的产出已提交)。
- [ ] 清理/保留:今天只在 node01 的 `/tmp/k8s-storage-lab/` 下写文件;**不动节点标签/污点,不改 kubelet,不装 CSI/provisioner**。

### 6.2 06-A:emptyDir —— 两个容器共享,但随 Pod 删除而消失

`/tmp/storage-emptydir-1.yaml`:

```yaml
apiVersion: v1
kind: Pod
metadata:
  name: empty-demo
  namespace: storage-lab
spec:
  nodeSelector:
    kubernetes.io/hostname: k8s-node01
  volumes:
    - name: shared
      emptyDir: {}
  containers:
    - name: writer
      image: nginx:alpine
      command: ["sh", "-c", "sleep 3600"]
      volumeMounts:
        - name: shared
          mountPath: /data
    - name: reader
      image: nginx:alpine
      command: ["sh", "-c", "sleep 3600"]
      volumeMounts:
        - name: shared
          mountPath: /data
```

```bash
kubectl apply -f /tmp/storage-emptydir-1.yaml
kubectl wait --for=condition=Ready pod/empty-demo -n storage-lab --timeout=90s
kubectl get pod empty-demo -n storage-lab -o wide        # Running,node01,2/2

# writer 容器写,reader 容器读(同一个 emptyDir)
kubectl exec -n storage-lab empty-demo -c writer -- sh -c 'echo shared-by-writer > /data/share.txt'
kubectl exec -n storage-lab empty-demo -c reader -- cat /data/share.txt
# 期望:shared-by-writer

kubectl delete pod empty-demo -n storage-lab --wait=true

# 复制刚才的 YAML 为 /tmp/storage-emptydir-2.yaml,只改 metadata.name: empty-demo-2
kubectl apply -f /tmp/storage-emptydir-2.yaml
kubectl wait --for=condition=Ready pod/empty-demo-2 -n storage-lab --timeout=90s
kubectl exec -n storage-lab empty-demo-2 -c reader -- ls -A /data
# 期望:空输出(新 Pod 的 emptyDir 是全新的,旧的 share.txt 不在了)
kubectl delete pod empty-demo-2 -n storage-lab --wait=true
```

**记录**:两个输出原文(reader 读到的 `shared-by-writer`;新 Pod `ls -A /data` 为空)。结论自己写一句:同 Pod 容器共享;Pod 删/重建 → 数据消失。

> 说明:`ls -A /data` 空输出并不显示"无文件"文字;若 `.`/`..` 也不显示是正常的(-A 不列 . ..)。

### 6.3 06-B:hostPath —— 删 Pod 再建,数据还在(但只在 node01)

`/tmp/storage-hostpath-1.yaml`:

```yaml
apiVersion: v1
kind: Pod
metadata:
  name: hostpath-demo
  namespace: storage-lab
spec:
  nodeSelector:
    kubernetes.io/hostname: k8s-node01
  volumes:
    - name: hostdata
      hostPath:
        path: /tmp/k8s-storage-lab/hostpath
        type: DirectoryOrCreate
  containers:
    - name: app
      image: nginx:alpine
      command: ["sh", "-c", "sleep 3600"]
      volumeMounts:
        - name: hostdata
          mountPath: /data
```

```bash
kubectl apply -f /tmp/storage-hostpath-1.yaml
kubectl wait --for=condition=Ready pod/hostpath-demo -n storage-lab --timeout=90s
kubectl exec -n storage-lab hostpath-demo -- sh -c 'echo node-local > /data/host.txt; cat /data/host.txt'
# 期望:node-local

kubectl delete pod hostpath-demo -n storage-lab --wait=true
# 复制 YAML 为 /tmp/storage-hostpath-2.yaml,只改 metadata.name: hostpath-demo-2
kubectl apply -f /tmp/storage-hostpath-2.yaml
kubectl wait --for=condition=Ready pod/hostpath-demo-2 -n storage-lab --timeout=90s
kubectl exec -n storage-lab hostpath-demo-2 -- cat /data/host.txt
# 期望:node-local(删了 Pod 还在)
kubectl delete pod hostpath-demo-2 -n storage-lab --wait=true
```

**记录**:两次 `cat /data/host.txt` 都是 `node-local`。在自己笔记里写清"这意味着数据在 node01 的 `/tmp/k8s-storage-lab/hostpath`,和 Pod 生命周期解耦;不是跨节点存储"。

### 6.4 06-C:PV + PVC 静态绑定(Retain)

先建 **PV**(`/tmp/storage-pv.yaml`):

```yaml
apiVersion: v1
kind: PersistentVolume
metadata:
  name: pv-storage-lab-hostpath
spec:
  capacity:
    storage: 1Gi
  accessModes:
    - ReadWriteOnce
  persistentVolumeReclaimPolicy: Retain
  storageClassName: storage-lab-manual
  hostPath:
    path: /tmp/k8s-storage-lab/pv
    type: DirectoryOrCreate
```

```bash
kubectl apply -f /tmp/storage-pv.yaml
kubectl get pv pv-storage-lab-hostpath
# 期望 STATUS=Available(还没有 PVC 绑定它)
```

再建 **PVC**(`/tmp/storage-pvc.yaml`):

```yaml
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: pvc-storage-lab-hostpath
  namespace: storage-lab
spec:
  accessModes:
    - ReadWriteOnce
  storageClassName: storage-lab-manual
  resources:
    requests:
      storage: 512Mi
```

```bash
kubectl apply -f /tmp/storage-pvc.yaml
sleep 2                                      # 等 PV 控制器同步;第一次看可能还是 Pending,2-3 秒后再看
kubectl get pvc -n storage-lab
# 期望 pvc-storage-lab-hostpath STATUS=Bound, VOLUME=pv-storage-lab-hostpath, CAPACITY=1Gi
kubectl get pv pv-storage-lab-hostpath
# 期望 STATUS=Bound, CLAIM=storage-lab/pvc-storage-lab-hostpath
```

> 注意:PV 1Gi、PVC 只要 512Mi,绑定后 PVC 显示容量是 **1Gi**(整个 PV 都给它)。`storageClassName: storage-lab-manual` 只是匹配字符串,**没有**同名 StorageClass 对象;这是正常的。

再建使用 PVC 的 Pod(`/tmp/storage-pv-pod.yaml`):

```yaml
apiVersion: v1
kind: Pod
metadata:
  name: pv-demo
  namespace: storage-lab
spec:
  nodeSelector:
    kubernetes.io/hostname: k8s-node01
  containers:
    - name: app
      image: nginx:alpine
      command: ["sh", "-c", "sleep 3600"]
      volumeMounts:
        - name: data
          mountPath: /data
  volumes:
    - name: data
      persistentVolumeClaim:
        claimName: pvc-storage-lab-hostpath
```

```bash
kubectl apply -f /tmp/storage-pv-pod.yaml
kubectl wait --for=condition=Ready pod/pv-demo -n storage-lab --timeout=90s
kubectl get pod pv-demo -n storage-lab -o wide      # Running on node01
kubectl exec -n storage-lab pv-demo -- sh -c 'echo pv-persisted > /data/pv.txt; cat /data/pv.txt'
# 期望:pv-persisted

kubectl delete pod pv-demo -n storage-lab --wait=true
kubectl get pvc -n storage-lab                       # 仍 Bound(Pod 删除不影响 PVC/PV)
kubectl get pv pv-storage-lab-hostpath               # 仍 Bound
```

再建 `pv-demo-2`(复制 `/tmp/storage-pv-pod.yaml` 只改 name),读同一个 PVC 的数据:

```bash
# 复制 /tmp/storage-pv-pod.yaml → /tmp/storage-pv-pod-2.yaml,只改 metadata.name: pv-demo-2
kubectl apply -f /tmp/storage-pv-pod-2.yaml
kubectl wait --for=condition=Ready pod/pv-demo-2 -n storage-lab --timeout=90s
kubectl exec -n storage-lab pv-demo-2 -- cat /data/pv.txt
# 期望:pv-persisted(删了 Pod,数据还在,因为 PV/PVC 还在)
kubectl delete pod pv-demo-2 -n storage-lab --wait=true
```

**删 PVC,观察 Retain:**

```bash
kubectl delete pvc pvc-storage-lab-hostpath -n storage-lab --wait=true
kubectl get pvc -n storage-lab                       # No resources found
kubectl get pv pv-storage-lab-hostpath
# 期望 STATUS=Released(不再是 Bound,也不会自动 Available/绑定新 PVC)
# CLAIM 列仍是旧的 storage-lab/pvc-storage-lab-hostpath
```

**证明数据还在 node01(Retain 的"手工回收"):** 用一个临时 Pod 直接挂 hostPath 父目录读文件 `/tmp/storage-peek.yaml`:

```yaml
apiVersion: v1
kind: Pod
metadata:
  name: hostpath-peek
  namespace: storage-lab
spec:
  nodeSelector:
    kubernetes.io/hostname: k8s-node01
  restartPolicy: Never
  volumes:
    - name: labdir
      hostPath:
        path: /tmp/k8s-storage-lab
        type: Directory
  containers:
    - name: peek
      image: nginx:alpine
      command: ["sh", "-c", "ls -l /host/pv; echo '---'; cat /host/pv/pv.txt; sleep 3"]
      volumeMounts:
        - name: labdir
          mountPath: /host
```

```bash
kubectl apply -f /tmp/storage-peek.yaml
sleep 3
kubectl logs hostpath-peek -n storage-lab
# 期望:能看到 pv.txt,内容 pv-persisted
kubectl get pod hostpath-peek -n storage-lab        # 稍后 Completed
```

**记录这一节的真实输出**:`get pv`(Available → Bound → Released)、`get pvc`(Bound → 删除)、`cat /data/pv.txt` 两次、`kubectl logs hostpath-peek`。结论自己写一句:PV 1Gi 绑定后 PVC 容量 1Gi;Retain 下删 PVC 数据还在,Released 的 PV 需管理员手工回收。

### 6.5 清理(必须按顺序,别跳)

```bash
# 1) 删掉临时测数据的 Pod
kubectl delete pod hostpath-peek -n storage-lab --ignore-not-found

# 2) 删 Released 的 PV(现在是 Released,不再被 pv-protection 拖住)
kubectl delete pv pv-storage-lab-hostpath

# 3) 清空 node01 上 /tmp/k8s-storage-lab 下的内容(Retain 不会自动删数据,这一步是我们主动清的)
# 保存为 /tmp/storage-clean.yaml:
```

`/tmp/storage-clean.yaml`:

```yaml
apiVersion: v1
kind: Pod
metadata:
  name: hostpath-clean
  namespace: storage-lab
spec:
  nodeSelector:
    kubernetes.io/hostname: k8s-node01
  restartPolicy: Never
  volumes:
    - name: labdir
      hostPath:
        path: /tmp/k8s-storage-lab
        type: Directory
  containers:
    - name: clean
      image: nginx:alpine
      command: ["sh", "-c", "rm -rf /host/*; echo cleaned; sleep 2"]
      volumeMounts:
        - name: labdir
          mountPath: /host
```

```bash
kubectl apply -f /tmp/storage-clean.yaml
sleep 4
kubectl get pod hostpath-clean -n storage-lab       # 期望 Completed
kubectl logs hostpath-clean -n storage-lab          # 期望 cleaned

# 4) 删 namespace(带走剩余 Pod)并做最终检查
kubectl delete namespace storage-lab
kubectl get ns storage-lab                          # 期望 NotFound
kubectl get pv                                      # 期望没有 pv-storage-lab-hostpath(最好 No resources found)
kubectl get pvc -A | grep storage-lab || echo "no storage-lab PVC"
kubectl get storageclass                            # 应和开始时一样(今天没建 SC)
```

> `/tmp/k8s-storage-lab` 这个空目录还会留在 node01 上,没影响;能 ssh 到 node01 时可 `sudo rm -rf /tmp/k8s-storage-lab` 顺手删掉(不确定 ssh 别名就先不删)。**不要删别人的 PV/PVC;不要动节点。**
>
> 若清理时发现 PVC 或 PV 卡在 Terminating:先确认引用它的 Pod 是否都已删除(pvc-protection/pv-protection);仍卡住把 `kubectl get pv,pvc -A` 与 `describe` 的 Finalizers 发我,不要强删 finalizer。

### 6.6 结果和预期不一样时

第一批排查命令:

```bash
kubectl get pods -n storage-lab -o wide
kubectl get pvc -n storage-lab
kubectl get pv
kubectl describe pv pv-storage-lab-hostpath
kubectl describe pvc pvc-storage-lab-hostpath -n storage-lab
kubectl get events -n storage-lab --sort-by=.lastTimestamp | tail -25
kubectl describe pod <出问题的Pod> -n storage-lab | tail -30
```

| 现象 | 先查什么 | 可能原因/处理 |
|---|---|---|
| PVC 一直 Pending | `describe pvc` 的 Events;`get pv` 看 PV 的 STATUS/CAPACITY/ACCESS MODES/STORAGECLASS | PV 没建/名字拼错;storageClassName 不一致;访问模式不匹配;容量小于请求;PV 不是 Available(之前残留) |
| PVC Events 报 `storageclass ... not found` | 是否先建了 PVC 或 PV 没建/类名不一致 | 今天静态绑定:先建 PV 再建 PVC;类名必须是 `storage-lab-manual`;不要把它当成要建 StorageClass 对象 |
| Pod Pending(用了 PVC) | `describe pod` Events;`get pvc` 是否 Bound | PVC 未 Bound/Pending;Pod 和 PVC 不在同一 namespace;claimName 拼错 |
| Pod 里 `/data` 看不到文件 | `get pod -o wide` 是否 node01;确认写的路径 | 写错挂载点;或 Pod 被调度到别的节点而 hostPath 在 node01(检查 nodeSelector) |
| emptyDir 新 Pod 还能看到旧文件 | 新 Pod 是不是复用了同一个 Pod(没删旧 Pod)?`kubectl get pods` | 必须删旧 Pod 再建新名 Pod;容器重启 ≠ 换 Pod,emptyDir 本来在容器重启时保留 |
| 删 PVC 卡 Terminating | `get pods -n storage-lab` 是否还有 Pod 用这个 PVC | pvc-protection:先删 Pod;别强删 finalizer |
| 删 PV 卡 Terminating | PVC 是否还在 Bound 它 | 先删 PVC;pv-protection |
| 删除 PVC 后 PV 不是 Released/Bound | 看 `get pv` 的 CLAIM 与状态;是否删错 PVC | Retain 会在 PVC 删除后变 Released;若仍 Bound,可能 PVC 还在(或用了别的 PVC) |
| hostpath-peek 没有输出/失败 | `describe pod hostpath-peek`;`get pod` 状态;`ls` 路径 | 路径被清理/不在同一节点;`type: Directory` 要求父目录已存在;若 pod 已 Completed,用 `kubectl logs` 而不是 `exec` |
| Pod Running,但写 `/data` 报 Permission denied | 在 k8s-node01 上 `getenforce`;`kubectl describe pod` 的 Events | 可能是节点 SELinux=Enforcing 挡住了 hostPath 写入;**不要自己关 SELinux/改节点**,把 `getenforce` 和 describe 输出发我 |

**不要做的事**:不要为了绑定成功去改别人的 PV/PVC,不要改 StorageClass/装 CSI,不要改节点标签/污点或 kubelet;不要对没绑定的 PV 强行绑定;不要跳过"先删 Pod"直接删 PVC/PV。**报错先看 Events,再发我。**

---

## 7. 今日笔记 6 问(对应 `notes/k8s/03-存储/存储基础与PV-PVC静态绑定.md`)

1. **生命周期对比**:emptyDir、hostPath、PV/PVC(本实验 hostPath 后端)的数据各存在哪?删 Pod 后各还在不在?把 Pod 换到另一台节点会怎样?为什么 hostPath 不能当多节点共享存储?
2. **emptyDir**:何时创建、何时删除?同一 Pod 的容器是否共享?容器重启会丢吗?`medium: Memory` 和 `sizeLimit` 各是什么?典型用途?
3. **PV/PVC 模型**:哪个集群级、哪个命名空间级?Pod 引用的是 PV 还是 PVC?静态绑定要匹配哪些条件(至少写 3 个)?`storageClassName` 在静态绑定时到底是什么意思——本实验里为什么没有同名 StorageClass 对象也能绑定?
4. **访问模式**:RWO / ROX / RWX / RWOP 各是什么限制?"RWO 只能一个 Pod 用"对不对?hostPath PV 在本实验里为什么要给 Pod 加 nodeSelector?
5. **回收策略**:Retain 与 Delete 的区别;删 PVC 后 PV 的状态与数据分别怎样;Released 的 PV 怎么重新使用(大致步骤)?为什么删 PVC 前要先删 Pod(哪个 finalizer 保护)?
6. **StorageClass**:它是做什么的?动态供给里 `provisioner` 是谁?`volumeBindingMode` 的 Immediate 与 WaitForFirstConsumer 差别?默认 StorageClass 的注解是什么?没有 provisioner 时 PVC 会怎样?本实验的 `storage-lab-manual` 为什么不是 StorageClass 对象?

---

## 8. 参考资料

- 官方:[卷](https://kubernetes.io/zh-cn/docs/concepts/storage/volumes/)(emptyDir / hostPath / 各种卷类型)
- 官方:[持久卷](https://kubernetes.io/zh-cn/docs/concepts/storage/persistent-volumes/)(PV/PVC、访问模式、回收策略、生命周期、保护 finalizer)
- 官方:[存储类](https://kubernetes.io/zh-cn/docs/concepts/storage/storage-classes/)(provisioner、回收策略、卷绑定模式、默认类)
- 官方:[动态卷供给](https://kubernetes.io/zh-cn/docs/concepts/storage/dynamic-provisioning/)
- 教程:[配置 Pod 以使用 PersistentVolume 作为存储](https://kubernetes.io/zh-cn/docs/tasks/configure-pod-container/configure-persistent-volume-storage/)(hostPath PV + manual 类静态绑定;本实验照着它改成 3 节点 + nodeSelector 钉 node01)
- 官方 PV 示例 YAML:https://k8s.io/examples/pods/storage/pv-volume.yaml
- 本实验使用的都是 `nginx:alpine`(前面已拉过);不需要额外镜像或 provisioner。
