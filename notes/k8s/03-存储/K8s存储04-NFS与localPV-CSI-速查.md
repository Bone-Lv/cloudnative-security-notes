# K8s 存储(四):NFS、local PV、CSI 与 ephemeral(补存储前半 Day2)

> **用在哪**:2027-01-04(Day9)补存储前半 Day2。配套:笔记 `笔记04-NFS与localPV-CSI.md`、实验 `实验04-localPV与nodeAffinity.md`。
> **昨天(1/3)已补**:Volume/volumeMounts/readOnly/subPath、ConfigMap/Secret/downwardAPI/projected。
> **今天**:NFS、local PV + nodeAffinity、CSI 概述、ephemeral/generic ephemeral;并把 PV/PVC 生命周期回扣一遍。**不重做已学的 01/02/03 实验。**
> 官方原文:[Volumes](https://kubernetes.io/zh-cn/docs/concepts/storage/volumes/) · [Local Volumes](https://kubernetes.io/docs/concepts/storage/volumes/#local) · [NFS](https://kubernetes.io/docs/concepts/storage/volumes/#nfs) · [Ephemeral Volumes](https://kubernetes.io/zh-cn/docs/concepts/storage/ephemeral-volumes/) · [CSI](https://kubernetes.io/docs/concepts/storage/volumes/#csi)。

## 0. 先分清:数据到底存在哪、Pod 换了节点还看得到吗

| 类型 | 数据在哪 | 跨节点可见 | 持久性 | 典型用途 |
|---|---|---|---|---|
| emptyDir | Pod 所在节点的临时目录 | 否 | 随 Pod 删除 | 缓存、容器共享 |
| hostPath | 节点上的指定路径(节点级) | 否(各节点各一份) | 节点上一直在 | 系统 agent、单节点测试 |
| **local PV** | 节点上的本地路径 + **PV nodeAffinity** | 否(钉在指定节点) | PV/PVC 生命周期(Retain 可保留) | 需要本地盘性能的数据库/中间件 |
| **NFS** | 外部 NFS 服务器 | 是(取决于 exports) | NFS 服务器决定 | 多节点共享配置/文件、RWX |
| PV/PVC(云盘/CSI) | 后端存储(由 CSI 驱动对接) | 取决于后端 | PV/PVC 生命周期 | 生产持久化存储 |
| ConfigMap/Secret/projected | API 对象/内存(tmpfs) | 同 namespace 可挂 | 对象在,PVC 无关 | 配置/密钥注入 |

**一句话对比**:`hostPath` 是"Pod 直接挂节点目录";`local PV` 是"把节点本地路径声明成集群级的 PV,并用 nodeAffinity 明确它属于哪台节点——比 hostPath 更适合被调度器/生命周期管理";`NFS` 是"网络存储,多节点共享";`CSI` 是"K8s 对接各种存储后端的标准接口"。

## 1. Volume 还差哪几块(补全视图)

- **node-local**:emptyDir、hostPath、local PV(local / 其他 local 类 CSI)。
- **network**:NFS、CephFS、Cinder/RBD、云盘 CSI 等;PVC 走 PV/PVC,Pod 也可以直接写 `volumes[].nfs`。
- **config**:ConfigMap、Secret、downwardAPI、projected(1/3 已学)。
- **ephemeral**:generic ephemeral volume(通过 `ephemeral.volumeClaimTemplate` 为每个 Pod 建临时 PVC)、CSI ephemeral(`volumes[].csi` 内联,驱动特定)。
- 访问模式:`.spec.accessModes` 是 PV/PVC 的请求/能力声明;NFS 可以 RWX(取决于服务端 export 权限);local PV 一般 RWO/单节点;hostPath **不是**跨节点共享,RWX 不代表它能跨节点。

## 2. NFS(网络文件系统)

- Pod 直接用 NFS 卷(最简):

```yaml
volumes:
  - name: nfs-data
    nfs:
      server: 192.168.10.10     # 你的 NFS 服务器 IP,按实际改
      path: /srv/nfs/k8s        # 服务器 export 的路径
      readOnly: false
# container:
volumeMounts:
  - name: nfs-data
    mountPath: /data
```

- 也可以先建 NFS 类型的 PV,再用 PVC 绑定(PV 里 `spec.nfs.server` / `spec.nfs.path`);这样应用只认 PVC,便于以后换存储后端。静态绑定规则与存储 01 相同。
- **前提**:集群**每个可能运行 Pod 的节点**都要有 NFS 客户端能力(`nfs-utils`/`nfs-common`;kubelet 需要挂载 NFS);NFS 服务器要 export 该目录、放行 2049 等端口;Pod 所在节点要能访问 server。**没装客户端/端口不通,会卡在 ContainerCreating 或挂载失败**(看 `describe pod` Events / node 日志)。
- NFS 的 `ReadWriteMany` 需要服务端 export 允许;同一个目录多节点的读写一致性/锁由 NFS 负责;是共享存储,不是备份/高可用。
- 安全要点:NFS 默认不是加密传输,认证/授权主要靠 export 的 IP/主机限制与文件权限;不要对公网 export;生产环境要限制 `sync/root_squash` 等参数(本实验只为理解,不做安全加固)。
- **可选实验**:需要先在 VM 里准备 NFS 服务(见 §8),环境不允许就只记原理,不阻塞今天验收。

## 3. local PV(本地持久卷)+ nodeAffinity

- **local 卷**是 PV 的一种类型:PV 里 `spec.local.path` 指向节点本地路径(目录/块设备),**必须**配 `spec.nodeAffinity` 指明它属于哪个节点(否则调度器不知道数据在哪)。
- 生命周期:PV 被静态创建(管理员手动建),不是动态供给;**使用 local PV 时推荐 StorageClass 的 `volumeBindingMode: WaitForFirstConsumer`**,这样 PVC 先不绑定,等 Pod 调度确定节点后再绑定,避免绑到错节点(本实验为了不新建 SC,用静态绑定 + PV nodeAffinity 的最小版本;也可选建 `no-provisioner` 的 SC 观察 WFFC,知道即可)。
- `nodeAffinity` 是调度器能用的硬约束:使用该 PVC 的 Pod 会被调度到匹配的节点(即使 Pod 自己没写 nodeSelector)。
- 与 hostPath 的区别:
  - hostPath 是 Pod/卷直接写路径,节点级对象;写成 PV 时**不会自动**获得 nodeAffinity,必须手工补。
  - local PV 是 PV 资源类型,官方要求配 nodeAffinity;可被 PV 控制器/PVC 生命周期管理(Retain/Released 等)。
  - local PV 仍然只在那台节点,没有跨节点共享/副本;节点坏了,数据/可用性都受影响。

**local PV YAML 要点**:

```yaml
apiVersion: v1
kind: PersistentVolume
metadata:
  name: pv-local-demo
spec:
  capacity:
    storage: 1Gi
  accessModes: ["ReadWriteOnce"]
  persistentVolumeReclaimPolicy: Retain
  storageClassName: local-demo     # 静态匹配用的字符串;本实验不建同名 SC 对象
  volumeMode: Filesystem
  local:
    path: /tmp/k8s-local-pv        # 必须是节点上已存在的目录(先建好)
  nodeAffinity:
    required:
      nodeSelectorTerms:
        - matchExpressions:
            - key: kubernetes.io/hostname
              operator: In
              values: ["k8s-node02"]
```

- 注意:`local.path` 的目录**不会自动创建**(kubelet 挂载时要求目录存在),所以实验先用一个钉在 node02 的 helper Pod 建 `/tmp/k8s-local-pv`;`local` 卷不支持动态供给(需要你自己建 PV)。
- 访问模式:local PV 常用 RWO(单节点);不支持 RWX 多节点共享。

## 4. CSI(Container Storage Interface)概念

- **CSI 是一套标准 RPC 接口**,让存储厂商/社区写的"CSI 驱动"能被 K8s 使用,而不必把存储代码合进 K8s 主干(K8s 里老的内置存储插件逐步被 CSI 取代)。
- 一个 CSI 驱动通常由两部分组成:
  - **controller 插件**(Deployment/StatefulSet 等):对接 API,处理创建/删除/挂载/扩容等控制面操作;常带 `external-provisioner` 等 sidecar。
  - **node 插件**(DaemonSet):跑在每台节点上,负责把卷挂到节点/容器(`NodeStage`/`NodePublish` 等)。
- 与 StorageClass:StorageClass 的 `provisioner` 字段写 CSI 驱动名(如 `pd.csi.storage.gke.io`、`ebs.csi.aws.com`、`nfs.csi.k8s.io`);PVC 请求 → provisioner 创建 PV/后端卷 → kubelet 经 CSI 挂载。
- **local-path-provisioner 不是 CSI 驱动**(它是 hostPath/local 路径的第三方 provisioner);你集群里装的 `local-path` StorageClass 走的是它自己的 provisioner。
- 安全视角:CSI 驱动 controller 往往有云 API/存储管理权限,node 插件以较高权限访问节点(kubelet 插件);供应链可信、RBAC、驱动漏洞都重要(阶段 2 再看)。

## 5. ephemeral(临时卷)

- **generic ephemeral volume**(v1.23 起 Stable):Pod 里写 `ephemeral.volumeClaimTemplate`,每个 Pod 会自动创建一个 PVC(绑定 PV/后端存储),Pod 删除时这个 PVC(及其数据)被清理。适合"Pod 生命周期内的持久化缓存/临时数据",不跨 Pod 持久。
  - 依赖一个可动态供给的 StorageClass(如你已有的 `local-path`);在 Pod 的 `volumes` 里:
    ```yaml
    volumes:
      - name: cache
        ephemeral:
          volumeClaimTemplate:
            spec:
              accessModes: ["ReadWriteOnce"]
              storageClassName: local-path
              resources:
                requests:
                  storage: 128Mi
    ```
- **CSI ephemeral**(inline):驱动特定(只有支持它的 CSI 驱动可用),在 Pod 的 `volumes[].csi` 里内联参数;不生成 PV/PVC;不是所有驱动都支持,概念即可、不做实验。
- 与 PVC 的区别:PVC 是用户申请、独立于 Pod 生命周期;generic ephemeral 的 PVC 是"跟着 Pod 走"的临时对象。
- 今天不做 generic ephemeral 实验;知道概念 + 能说出"它解决什么问题"即可。

## 6. 自测 5 问(先合上速查写,再对答案)

1. hostPath、local PV、NFS 在"数据在哪/能否跨节点/谁约束调度"上的区别?
2. 为什么 local PV 必须有 `nodeAffinity`?没有 nodeAffinity 的 local/hostPath PV 会怎样?
3. NFS 卷前提是什么?Pod 卡 `ContainerCreating` 时,怎么判断是 NFS 挂载问题还是镜像/调度问题?
4. CSI 驱动由哪两类组件组成?`local-path-provisioner` 是 CSI 驱动吗?它的 `provisioner` 是什么?
5. generic ephemeral volume 与普通 PVC 的区别?它在什么场景用、什么时候清理?

## 7. 实验 04(Day9 1/4,约 90–120min):local PV + nodeAffinity

**前置状态自检**:`kubectl get ns storage-lab` 期望 NotFound(1/3 已清理;若在,先删等消失);三台节点 Ready;`git status --short` 干净;不动 `local-path` 插件/其他 namespace。**把下面 YAML 里的 `k8s-node02` 换成 `kubectl get nodes` 里第二台 worker 的实际名字(如果你的节点名不同)。**

### 7.1 在 node02 上准备目录(helper Pod)

`local-prep.yaml`:

```yaml
apiVersion: v1
kind: Pod
metadata:
  name: local-prep
  namespace: storage-lab
spec:
  restartPolicy: Never
  nodeSelector:
    kubernetes.io/hostname: k8s-node02
  containers:
    - name: prep
      image: nginx:alpine
      command: ["sh", "-c", "mkdir -p /host/k8s-local-pv && echo prep > /host/k8s-local-pv/prep.txt && echo prep-ok"]
      volumeMounts:
        - name: hosttmp
          mountPath: /host
  volumes:
    - name: hosttmp
      hostPath:
        path: /tmp
        type: Directory
```

```bash
kubectl create namespace storage-lab
kubectl apply -f local-prep.yaml
kubectl -n storage-lab wait --for=condition=Ready pod/local-prep --timeout=60s || true
kubectl -n storage-lab logs local-prep        # 期望输出 prep-ok;Pod 最终 Succeeded/Completed
```

> helper Pod 以 root 在 node02 的 `/tmp` 下建目录:这是本实验的"管理员准备节点本地路径",和业务 Pod 用 hostPath 不是一回事;只用于准备/清理。

### 7.2 建 local PV + PVC + Pod(不写 nodeSelector,靠 PV nodeAffinity)

`local-pv.yaml`:

```yaml
apiVersion: v1
kind: PersistentVolume
metadata:
  name: pv-local-demo
spec:
  capacity:
    storage: 1Gi
  accessModes: ["ReadWriteOnce"]
  persistentVolumeReclaimPolicy: Retain
  storageClassName: local-demo
  volumeMode: Filesystem
  local:
    path: /tmp/k8s-local-pv
  nodeAffinity:
    required:
      nodeSelectorTerms:
        - matchExpressions:
            - key: kubernetes.io/hostname
              operator: In
              values: ["k8s-node02"]
---
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: pvc-local-demo
  namespace: storage-lab
spec:
  accessModes: ["ReadWriteOnce"]
  storageClassName: local-demo
  resources:
    requests:
      storage: 256Mi
---
apiVersion: v1
kind: Pod
metadata:
  name: local-demo
  namespace: storage-lab
spec:
  containers:
    - name: app
      image: nginx:alpine
      command: ["sleep", "3600"]
      volumeMounts:
        - name: data
          mountPath: /data
  volumes:
    - name: data
      persistentVolumeClaim:
        claimName: pvc-local-demo
```

```bash
kubectl apply -f local-pv.yaml
kubectl get pv pv-local-demo
kubectl -n storage-lab get pvc pvc-local-demo
kubectl -n storage-lab get pod local-demo -o wide -w     # 等 Running(Ctrl+C 退出)
```

**A. 应看到**:
- PV `pv-local-demo`:STATUS `Available` → 之后 `Bound`(CAPACITY 1Gi,RECLAIM POLICY Retain,STORAGECLASS local-demo,`kubectl get pv` 最右列看到 `k8s-node02`)。
- PVC `pvc-local-demo`:STATUS `Bound`,VOLUME `pv-local-demo`,`kubectl -n storage-lab get pvc` 的 CAPACITY 显示 **1Gi**(整个 PV,不是 256Mi)。
- Pod `local-demo` **没有 nodeSelector**,但 `NODE` 必须是 **k8s-node02** —— 这就是 local PV 的 nodeAffinity 在调度器过滤阶段起作用。

**B. 写数据 → 删 Pod 重建(仍不写 nodeSelector)**

```bash
kubectl -n storage-lab exec local-demo -- sh -c 'echo local-pv-ok > /data/local.txt'
kubectl -n storage-lab exec local-demo -- cat /data/local.txt; echo
kubectl -n storage-lab delete pod local-demo
# 复制 local-pv.yaml 里 Pod 部分为 local-demo-2(只改 metadata.name)
kubectl -n storage-lab get pod local-demo-2 -o wide -w   # 等 Running
kubectl -n storage-lab exec local-demo-2 -- cat /data/local.txt; echo
```

**应看到**:新 Pod `local-demo-2` 同样落在 **k8s-node02**(PV nodeAffinity 生效),读回 `local-pv-ok`(数据在节点本地,跟 PV/PVC 走,不跟 Pod 走)。

**C. 删 PVC:PV Retain → Released(数据还在节点上)**

```bash
kubectl -n storage-lab delete pod local-demo-2
kubectl -n storage-lab delete pvc pvc-local-demo
kubectl get pv pv-local-demo          # 期望 STATUS=Released(CLAIM 仍指旧 PVC,不会自动绑新 PVC)
```

**应看到**:Retain 策略下 PV 变 `Released`;数据仍在 node02 的 `/tmp/k8s-local-pv/local.txt`(不会自动删,需要管理员处理)。**删 Pod → 删 PVC → 删 PV** 的顺序同 01 讲过的 finalizer(pv-protection/pvc-protection)。

**D. 清理(必须做)**

```bash
kubectl -n storage-lab delete pod local-prep --ignore-not-found
kubectl get pv pv-local-demo                      # 确认存在(Released)
kubectl delete pv pv-local-demo
# 在 node02 上清掉实验目录(用 helper Pod 钉 node02):
cat > local-clean.yaml <<'EOF'
apiVersion: v1
kind: Pod
metadata:
  name: local-clean
  namespace: storage-lab
spec:
  restartPolicy: Never
  nodeSelector:
    kubernetes.io/hostname: k8s-node02
  containers:
    - name: clean
      image: nginx:alpine
      command: ["sh", "-c", "rm -rf /host/k8s-local-pv && echo cleaned"]
      volumeMounts:
        - name: hosttmp
          mountPath: /host
  volumes:
    - name: hosttmp
      hostPath:
        path: /tmp
        type: Directory
EOF
kubectl apply -f local-clean.yaml
kubectl -n storage-lab logs local-clean      # 期望 cleaned
kubectl delete namespace storage-lab
kubectl get ns storage-lab                    # 期望 NotFound
kubectl get pv | grep local-demo || echo "no local-demo PV"
```

**异常先停**:Pod 一直 Pending → `kubectl -n storage-lab describe pod local-demo` 看 Events(可能节点名不对/节点有污点/PV nodeAffinity 不匹配);PVC Pending → `kubectl describe pvc pvc-local-demo` 看是否 class/容量/访问模式不匹配、PV 是否已 Released 或被别的 PVC 占了;Pod ContainerCreating → 看 Events 是否 `/tmp/k8s-local-pv` 不存在/挂载失败;千万别删别的主机路径。拿不准把输出发我。

## 8. 可选:NFS 最小实验(环境允许再做,不做不影响今天验收)

**目标**:用 NFS 做 RWX 共享,让两个不同节点的 Pod 读写同一目录。**如果 node01 没装 nfs-utils、或不想动宿主服务,就跳过**,只把 §2 看懂并记录"NFS 原理 + 待做"。

在 node01(或任一台 VM,作为 NFS server;以下命令在节点上执行,需要 root/sudo):

```bash
# 1) 服务器与所有节点安装 nfs 客户端/服务端
sudo dnf install -y nfs-utils
sudo mkdir -p /srv/nfs/k8s && sudo chmod 777 /srv/nfs/k8s
# 2) 导出目录
echo '/srv/nfs/k8s *(rw,sync,no_subtree_check,no_root_squash)' | sudo tee -a /etc/exports
sudo exportfs -rav
sudo systemctl enable --now nfs-server
# 3) 检查导出(在另一台节点执行)
showmount -e <NODE01-IP>
```

> 如果 firewalld 在跑,需要放行 nfs/rpc-bind/mountd(或实验网络内先确认端口可达);不同发行版命令略不同,**搞不定就停,不要改集群网络**。

Pod 直接挂 NFS(在 `storage-lab` 里;先用 `kubectl create namespace storage-lab`):

```yaml
apiVersion: v1
kind: Pod
metadata:
  name: nfs-demo
  namespace: storage-lab
spec:
  containers:
    - name: app
      image: nginx:alpine
      command: ["sleep", "3600"]
      volumeMounts:
        - name: nfs-data
          mountPath: /data
  volumes:
    - name: nfs-data
      nfs:
        server: <NODE01-IP>
        path: /srv/nfs/k8s
        readOnly: false
```

```bash
kubectl -n storage-lab exec nfs-demo -- sh -c 'echo nfs-ok > /data/nfs.txt && cat /data/nfs.txt'
# 再建一个 Pod(不带 nodeSelector,调度到别的节点)读 /data/nfs.txt,应也能读到 nfs-ok
kubectl delete namespace storage-lab
```

> 清理 NFS server(可选):删 Pod/namespace 后,在 server 上 `sudo rm -rf /srv/nfs/k8s`,必要时还原 `/etc/exports`。**如果做了 NFS server,请把 server 状态告诉我。** 这一块是选做,没做就写"未做,原因:…"即可。

## 9. 参考答案(先自己写完再看)

1. hostPath:节点本地路径,Pod 直接挂,不跨节点,调度器不会因它自动限制节点(除非另写 nodeSelector);local PV:PV 类型 local + 必须的 nodeAffinity,数据在指定节点本地,调度器按 PV nodeAffinity 过滤,可走 PV/PVC 生命周期;NFS:数据在外部 NFS 服务器,多节点可共享(权限允许时 RWX),任何能访问 server 的节点都能挂。 
2. local PV 的数据只在那个节点的本地路径里;不写 nodeAffinity 调度器就不知道 Pod 必须去哪里,Pod 可能被调度到没有这份数据的节点(看成空目录/挂载失败)。官方要求 local 卷配 nodeAffinity;hostPath 若包装成 PV 也不会自动获得 nodeAffinity,需手工补。本实验 Pod 不写 nodeSelector 却到 node02,就是 PV nodeAffinity 在起作用。
3. 前提:每个可能运行 Pod 的节点要能挂 NFS(kubelet 所在节点装 nfs 客户端),NFS server 已 export 且网络/端口可达。Pod 卡 ContainerCreating:先 `kubectl -n storage-lab describe pod <name>` 看 Events;若见 `FailedMount`/`mount.nfs`/`connection timed out` 等 → NFS 网络/export/客户端;若见镜像拉取错误 → image;若 Pod Pending 且 Events 说 node affinity/资源 → 调度问题。 
4. CSI 驱动通常由 controller 组件(控制面:创建/删除/挂载/扩容,常用 Deployment + external sidecars)与 node 组件(每节点:stage/publish 挂载,常用 DaemonSet)组成。`local-path-provisioner` 不是 CSI 驱动;它的 `provisioner` 是 `rancher.io/local-path`(vendor-specific,基于本地路径)。 
5. generic ephemeral 是 Pod 里的 `ephemeral.volumeClaimTemplate`,控制器自动为每个 Pod 建一个 PVC 并绑定 PV;PVC 属于这个 Pod 的生命周期,Pod 删除时被清理;普通 PVC 是独立对象,不会随 Pod 删除。适用临时缓存/测试数据;需要能动态供给的 StorageClass(如 local-path)。

## 10. 官方文档

- Volumes(含 NFS、local、CSI 等):https://kubernetes.io/zh-cn/docs/concepts/storage/volumes/
- Ephemeral Volumes:https://kubernetes.io/zh-cn/docs/concepts/storage/ephemeral-volumes/
- Persistent Volumes / 回收策略:https://kubernetes.io/zh-cn/docs/concepts/storage/persistent-volumes/
- CSI 文档(source):https://kubernetes.io/docs/concepts/storage/volumes/#csi

> 以上核对自 Kubernetes 官方文档(2026-12 抓取);字段/行为与你集群版本不一致时以 `kubectl explain` 为准,先停、先发我。
