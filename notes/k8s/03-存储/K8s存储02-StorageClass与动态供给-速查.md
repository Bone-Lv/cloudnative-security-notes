# K8s 存储:StorageClass 与动态供给(实验 02 速查)

> 用途:阶段 1 前置 Day7(承接 1/1 的静态 PV/PVC)。今天只回答一个问题:**PVC 不提前建 PV,能不能自动拿到存储?**
> 依据:Kubernetes 官方「存储类」「动态卷供给」文档 + `rancher/local-path-provisioner` **v0.0.30** 的 README、部署清单和源码(`provisioner.go`)。
> 今天要装的插件:`local-path-provisioner v0.0.30`;实验命名:`笔记02-StorageClass与动态供给.md`、`实验02-StorageClass与动态供给.md`。

---

## 1. 先看结论:静态 vs 动态

| 维度 | 1/1 静态供给 | 今天动态供给 |
|---|---|---|
| PV 谁创建 | 你手工写 YAML | provisioner 自动创建 |
| 创建顺序 | 先 PV,后 PVC | 先 PVC,用到时才自动有 PV |
| StorageClass 的角色 | 只是匹配用的字符串 | 一个真实对象,指向 provisioner |
| 谁真正创建存储目录 | 你自己写 hostPath | provisioner 创建 PV + helper Pod 建目录 |
| 实验里删 PVC 后 | Retain:PV 留 `Released`,数据还在 | Delete:PV 被删,目录也被清掉 |

一句话:**静态是“先有盘再认领”;动态是“先声明要多大,由 StorageClass 找 provisioner 现做”。**

---

## 2. StorageClass 是什么

- **集群级对象**(不是 namespace 级),`kubectl get storageclass` / `kubectl get sc` 查看。
- 它**不是存储本身**,只是一份“怎么给 PVC 供货”的说明书。
- 关键字段:

| 字段 | 含义 | 今天 `local-path` 的值 |
|---|---|---|
| `provisioner` | 由哪个供给者来创建存储;必须是对应的 controller 在运行 | `rancher.io/local-path` |
| `reclaimPolicy` | 删 PVC 后怎么处理 PV/数据 | `Delete` |
| `volumeBindingMode` | 什么时候绑定/供给 | `WaitForFirstConsumer` |
| `parameters` | 给 provisioner 的参数 | 本清单没有 |
| `allowVolumeExpansion` | 是否允许扩容 PVC | 本清单没写,按默认 |
| `allowedTopologies` | 限定可供给的拓扑 | 本清单没写 |

### 2.1 默认 StorageClass

- 默认 StorageClass 的注解是: `storageclass.kubernetes.io/is-default-class: "true"`。
- 本清单的 `local-path` **没有**这个注解;它是普通的、需要 PVC 明确写 `storageClassName: local-path` 的类。
- 如果 PVC 不写 `storageClassName`:
  - 集群有默认 StorageClass → 按默认类走;
  - 没有默认类 → 只能去匹配 **没有 storageClassName** 的现成 PV,否则 Pending。
- 如果 PVC 写了名字、但集群没有同名 SC 对象:像昨天那样仍有静态 PV 可匹配时可以绑定;**但没有 SC 对象就找不到动态 provisioner**,自动供给不会发生。

### 2.2 为什么昨天没有 StorageClass 对象也能绑定

昨天 PV 和 PVC 都写了 `storageClassName: storage-lab-manual`,绑定器只比较这两个字符串 + 访问模式 + 容量等;没有动态需求,所以不需要 SC 对象。今天 PVC 写 `local-path`,而集群里**真的有** `local-path` 这个 SC 对象,它里面的 `provisioner` 才会把动态流程拉起来。

---

## 3. 动态供给的完整链路

以今天的 `PVC(pvc-dynamic-lab, storageClassName: local-path)` 为例:

```text
1. 你 kubectl apply PVC
2. 集群没有可匹配的现成 PV;PVC 不是去“等别人建好”,而是看 storageClassName 指向的 SC
3. SC 说:provisioner = rancher.io/local-path,volumeBindingMode = WaitForFirstConsumer
4. WFFC:先不建 PV、不绑定;PVC 保持 Pending
5. 你创建 Pod 引用这个 PVC;调度器为 Pod 选节点(nodeSelector 选到 k8s-node02)
6. 调度器的卷绑定环节确认要供给,通知/触发 local-path-provisioner,并把选择的节点告诉它
7. provisioner 在 k8s-node02 上运行 helper Pod 执行 setup:创建目录
8. provisioner 创建 PV 对象:pvc-<uuid>,容量=256Mi,hostPath 指向该目录,nodeAffinity 指向 k8s-node02
9. 绑定器把 PVC 和这个 PV 绑定(PVC 变 Bound)
10. kubelet 在 k8s-node02 上把目录挂到 Pod 的 /data,Pod 变 Running
```

几个“谁”不要混:

- **scheduler**:为 Pod 选节点;WFFC 场景要由它参与`触发绑定`;但它**不亲自创建存储目录**。
- **local-path-provisioner**(Deployment):外部 provisioner,负责创建/删除 PV,并起 helper Pod 建/删目录。
- **helper Pod**(busybox):真正在目标节点执行 `setup` / `teardown` 的临时 Pod。
- **PV controller / binder**:负责 PV 与 PVC 的绑定状态。

官方文档:StorageClass「卷绑定模式」和「动态卷供给」。

---

## 4. WaitForFirstConsumer vs Immediate

| 对比 | WaitForFirstConsumer(今天) | Immediate(默认值) |
|---|---|---|
| 什么时候供给/绑定 | 等使用它的 Pod 被调度后 | PVC 一创建就供给/绑定 |
| 没有 Pod 时 PVC 状态 | Pending(正常,不是坏) | Bound |
| 谁决定节点拓扑 | 调度器先选 Pod 节点 | 存储侧先绑,Pod 之后受拓扑约束 |
| 适合什么 | 本地盘、云盘、跨可用区 | 不依赖 Pod 位置的共享/网络存储 |

**昨天遗留的 AI 段落里的关键点是对的**:WFFC 不要用 `spec.nodeName` 直接钉节点。`nodeName` 绕过调度器,WFFC 的绑定流程不会被触发,PVC 会一直 Pending。要指定节点请用 `nodeSelector` / `nodeAffinity`,让调度器仍然参与。今天实验 B 就用 `nodeSelector: kubernetes.io/hostname: k8s-node02`。

---

## 5. local-path-provisioner v0.0.30 的底细

### 5.1 部署清单会创建什么

官方清单:`https://raw.githubusercontent.com/rancher/local-path-provisioner/v0.0.30/deploy/local-path-storage.yaml`

| 对象 | 作用 |
|---|---|
| Namespace `local-path-storage` | 插件的命名空间 |
| ServiceAccount + Role/RoleBinding + ClusterRole/ClusterRoleBinding | 让 provisioner 能读写 PV/PVC、建 helper Pod 等 |
| Deployment `local-path-provisioner` | 1 副本,镜像 `rancher/local-path-provisioner:v0.0.30` |
| ConfigMap `local-path-config` | 路径配置 + `setup` / `teardown` 脚本 + helper Pod 模板 |
| StorageClass `local-path` | provisioner `rancher.io/local-path`;`Delete`;`WaitForFirstConsumer`;无默认注解 |

### 5.2 默认行为(按清单/文档/源码核对)

- 默认存储根目录:`/opt/local-path-provisioner`。
- 默认卷类型:`hostPath`(源码 `defaultVolumeType = "hostPath"`;可通过注解改成 `local`,今天不用改)。
- 卷目录名:`<PV名>_<PVC所在namespace>_<PVC名>`,例如 `pvc-<uuid>_storage-lab_pvc-dynamic-lab`。**以实际 `jsonpath` 输出为准,不要硬猜 UUID。**
- `setup` 脚本:`mkdir -m 0777 -p "$VOL_DIR"`;`teardown` 脚本:`rm -rf "$VOL_DIR"`。
- helper Pod 镜像:`busybox`。如果集群拉不下 `busybox`,PVC 会卡在供给阶段;不是你的 YAML 写错了。
- 自动 PV 的字段:
  - 名字 `pvc-<uuid>`;
  - 容量 = PVC 的 request(今天 256Mi);
  - accessModes 来自 PVC(今天 RWO);
  - reclaim policy 来自 SC(今天 Delete);
  - storageClassName = `local-path`;
  - 后端是节点上的目录;
  - **带 nodeAffinity**:`kubernetes.io/hostname In [被调度到的节点]`(源码 v0.0.30 默认行为;今天应为 `k8s-node02`)。

### 5.3 它不是什么

- 不是跨节点共享存储:目录只在 Pod 所在的那台节点上。节点挂了/换了节点,数据不会自动跟过去。
- 不是备份、复制、加密、快照方案;它只是 lab 里最轻量的“动态本地盘”。
- provisioner 是集群级特权组件:能创建 PV、起 helper Pod、通过 hostPath 读写节点目录,所以别把它当成普通业务负载,更别让租户随便建 SC/PV。

---

## 6. 实验 02:StorageClass + 动态供给 + Delete(110min)

> 目标:不手工建 PV,让 PVC 自动 Bound;删 Pod 重建数据在;删 PVC 后 PV 与目录都被清掉;最后留下可继续用的 `local-path` 插件。
> 前置:1/1 的 `storage-lab` 已删除、没有 `pv-storage-lab-hostpath`、集群没有 StorageClass(你昨天收尾截图已是这个状态)。

### 6.1 开工/前置检查(已算在今天的开工 25min 里)

```bash
git pull
kubectl get nodes -o wide                         # 三台 Ready
kubectl get ns storage-lab                        # 期望 NotFound
kubectl get ns local-path-storage                 # 期望 NotFound
kubectl get sc                                    # 期望 No resources found
kubectl get pv                                    # 记录现状;不应有 storage-lab 的 PV
```

如果 `storage-lab`、`pv-dynamic-lab` 之类的旧对象还在,先停下按 [§8 清理](#8-清理与保留) 处理;不要动不是本实验的 PV/PVC。

### 6.2 安装 local-path-provisioner v0.0.30

```bash
# 下载官方 v0.0.30 清单;没有 curl 就用 wget -O 同样地址
curl -fsSL -o /tmp/local-path-storage.yaml \
  https://raw.githubusercontent.com/rancher/local-path-provisioner/v0.0.30/deploy/local-path-storage.yaml

kubectl apply -f /tmp/local-path-storage.yaml
kubectl -n local-path-storage rollout status deploy/local-path-provisioner --timeout=180s
kubectl -n local-path-storage get pods -o wide
kubectl get sc
```

**期望:**

- `kubectl -n local-path-storage get pods` 有 1 个 `local-path-provisioner-...` Pod,`1/1 Running`。
- `kubectl get sc` 有 `local-path`,PROVISIONER=`rancher.io/local-path`,RECLAIMPOLICY=`Delete`,VOLUMEBINDINGMODE=`WaitForFirstConsumer`,AGE 刚创建。
- 新清单的 `local-path` 在 v0.0.30 里**没有**默认注解;不要自己加。

再核对 SC 真实字段:

```bash
kubectl get sc local-path -o yaml
# 重点看:provisioner / reclaimPolicy / volumeBindingMode / metadata.annotations 有没有 default
```

**如果 Pod 没 Ready**:先看 `kubectl -n local-path-storage describe pod -l app=local-path-provisioner` 和 `kubectl -n local-path-storage logs deploy/local-path-provisioner --tail=100`。常见是拉 `rancher/local-path-provisioner:v0.0.30` 失败(`ImagePullBackOff`/网络);停在安装这一步,把 describe 的 Events 和 logs 发我,不要继续猜。

### 6.3 A:先建 PVC(没有 Pod)——它应该 Pending

```bash
kubectl create namespace storage-lab
```

`/tmp/storage-dynamic-pvc.yaml`:

```yaml
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: pvc-dynamic-lab
  namespace: storage-lab
spec:
  accessModes:
    - ReadWriteOnce
  storageClassName: local-path
  resources:
    requests:
      storage: 256Mi
```

```bash
kubectl apply -f /tmp/storage-dynamic-pvc.yaml
sleep 3
kubectl get pvc -n storage-lab
kubectl get pv
kubectl describe pvc pvc-dynamic-lab -n storage-lab | tail -20
```

**期望:**

- PVC `STATUS=Pending`,`VOLUME` 为空。
- `kubectl get pv` **没有**新出现的 `pvc-...` PV(如果开工前有别人的 PV,保持原样)。
- `describe` 的 Events 可能显示 `WaitForFirstConsumer` 相关提示(以实际输出为准);没有事件也不代表失败。
- **等 10 秒它仍然 Pending 是正常的**:这就是 WFFC,别手动建 PV去“救”它。

### 6.4 B:创建 Pod 引用 PVC——PVC 才 Bound,PV 自动出现

`/tmp/storage-dynamic-pod.yaml`:

```yaml
apiVersion: v1
kind: Pod
metadata:
  name: dyn-demo
  namespace: storage-lab
spec:
  nodeSelector:
    kubernetes.io/hostname: k8s-node02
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
        claimName: pvc-dynamic-lab
```

```bash
kubectl apply -f /tmp/storage-dynamic-pod.yaml
kubectl wait --for=condition=Ready pod/dyn-demo -n storage-lab --timeout=150s
kubectl get pod dyn-demo -n storage-lab -o wide
kubectl get pvc -n storage-lab
kubectl get pv
```

**期望:**

- `dyn-demo` Running on `k8s-node02`。
- PVC `pvc-dynamic-lab` → `Bound`,VOLUME 是一个 `pvc-<uuid>` 名字。
- `kubectl get pv` 出现同名 PV:CAPACITY `256Mi`,ACCESS MODES `RWO`,RECLAIM POLICY `Delete`,STATUS `Bound`,CLAIM `storage-lab/pvc-dynamic-lab`,STORAGECLASS `local-path`。

取 PV 名并看它的关键字段(**把输出记录进实验笔记**):

```bash
PV=$(kubectl get pvc pvc-dynamic-lab -n storage-lab -o jsonpath='{.spec.volumeName}')
echo "$PV"
kubectl get pv "$PV" -o wide
kubectl get pv "$PV" -o jsonpath='path={.spec.hostPath.path}{"\n"}type={.spec.hostPath.type}{"\n"}reclaim={.spec.persistentVolumeReclaimPolicy}{"\n"}class={.spec.storageClassName}{"\n"}affinity={.spec.nodeAffinity.required.nodeSelectorTerms[0].matchExpressions[0]}{"\n"}'
```

**期望(以实际为准):**

- `path=/opt/local-path-provisioner/pvc-<uuid>_storage-lab_pvc-dynamic-lab`
- `type=DirectoryOrCreate`
- `reclaim=Delete`
- `class=local-path`
- `affinity` 的 key 是 `kubernetes.io/hostname`、operator `In`、values `[k8s-node02]`。

> 这一步的“自动”体现在:**你没有写过任何 PV YAML**,PV 是 provisioner 建出来的。注意 PV 名带 UUID,不是手工命名的 `pv-dynamic-lab`。

写入数据:

```bash
kubectl exec -n storage-lab dyn-demo -- sh -c 'echo dynamic-persisted > /data/dyn.txt; cat /data/dyn.txt'
# 期望:dynamic-persisted
```

### 6.5 C:删 Pod 重建——数据还在,且新 Pod 被 PV 的 nodeAffinity 拉回 node02

```bash
kubectl delete pod dyn-demo -n storage-lab --wait=true
kubectl get pvc -n storage-lab                    # 仍 Bound
kubectl get pv "$PV" -o wide                     # 仍 Bound
```

`/tmp/storage-dynamic-pod-2.yaml`(**故意不写 nodeSelector**,用一个新名字):

```yaml
apiVersion: v1
kind: Pod
metadata:
  name: dyn-demo-2
  namespace: storage-lab
spec:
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
        claimName: pvc-dynamic-lab
```

```bash
kubectl apply -f /tmp/storage-dynamic-pod-2.yaml
kubectl wait --for=condition=Ready pod/dyn-demo-2 -n storage-lab --timeout=150s
kubectl get pod dyn-demo-2 -n storage-lab -o wide
kubectl exec -n storage-lab dyn-demo-2 -- cat /data/dyn.txt
```

**期望:**

- 即使 `dyn-demo-2` 没写 nodeSelector,它仍应被调度到 `k8s-node02`——因为绑定的 PV 有 nodeAffinity,调度器必须满足它。
- `cat` 输出 `dynamic-persisted`。

**如果它去了别的节点**:先别继续,检查 `kubectl get pv "$PV" -o yaml` 的 `spec.nodeAffinity` 是否还存在、值是什么;把 `dyn-demo-2` 的 Events 和 PV YAML 发我。不要把 nodeAffinity 当成“所有动态 PV 都必然有”,这里是 v0.0.30 默认 hostPath 本地卷的行为。

> 这一步证明:Pod 删除不等于 PVC/PV 删除;动态 PV 的生命周期跟 **PVC** 走,不跟 Pod 走。

### 6.6 D:删 PVC——Delete 策略应把 PV 对象和节点目录一起清掉

```bash
kubectl delete pod dyn-demo-2 -n storage-lab --wait=true
kubectl delete pvc pvc-dynamic-lab -n storage-lab --wait=true

# 最多等 30 秒看自动 PV 是否消失
for i in $(seq 1 30); do
  kubectl get pv "$PV" >/dev/null 2>&1 || break
  sleep 1
done
kubectl get pvc -n storage-lab                   # No resources found
kubectl get pv "$PV"                             # 期望 NotFound
kubectl get pv                                   # 不应再有 pvc-<uuid>
```

**期望:** PVC 删除后,provisioner 执行 `teardown`(helper Pod 里 `rm -rf "$VOL_DIR"`),自动创建的 PV 对象被删除。若 PV 还短暂存在,等 10–30 秒;超过 60 秒还在,看 §9 排查,**不要 `--force` 删 PV**。

**再直接证明目录被删**(`/tmp/storage-dynamic-peek.yaml`):

```yaml
apiVersion: v1
kind: Pod
metadata:
  name: dyn-peek
  namespace: storage-lab
spec:
  nodeSelector:
    kubernetes.io/hostname: k8s-node02
  restartPolicy: Never
  volumes:
    - name: pool
      hostPath:
        path: /opt/local-path-provisioner
        type: Directory
  containers:
    - name: peek
      image: nginx:alpine
      command: ["sh", "-c", "ls -A /host; echo '---'; sleep 2"]
      volumeMounts:
        - name: pool
          mountPath: /host
```

```bash
kubectl apply -f /tmp/storage-dynamic-peek.yaml
sleep 3
kubectl logs dyn-peek -n storage-lab
# 期望:'---' 上面没有 pvc-... 目录(空输出);下面只有 ---
```

**说明:** 根目录 `/opt/local-path-provisioner` 可能仍由插件保留,这是正常的;被删的应该是本次的 `pvc-<uuid>_storage-lab_pvc-dynamic-lab` 子目录。`ls -A` 若还有东西,先看是不是别的 PVC 的目录/local-path 系统用目录,不要随手 `rm -rf`。

### 6.7 实验记录和清理

- 新建 `notes/k8s/03-存储/实验02-StorageClass与动态供给.md`,至少记:
  - A 的 PVC Pending(删 Pod 前)输出;
  - B 的 Pod Running、PVC Bound、PV 字段(path/reclaim/affinity);
  - C 删 Pod 后 PVC/PV 仍 Bound;`dyn-demo-2` **没写 nodeSelector** 仍在 node02 读到 `dynamic-persisted`;
  - D 删 PVC 后 PV 消失;`dyn-peek` 显示目录清空;
  - 每组用**自己的一句话**写结论,别只贴命令。
- 清理实验业务对象,但**保留插件**:

```bash
kubectl delete pod dyn-peek -n storage-lab --ignore-not-found
kubectl delete namespace storage-lab
kubectl get ns storage-lab                       # 期望 NotFound
kubectl get pvc -A | grep storage-lab || echo "no storage-lab PVC"
kubectl get pv                                   # 不应有本次的 pvc-<uuid>
kubectl get sc local-path                        # 仍在
kubectl -n local-path-storage get pods -o wide   # 仍 1/1 Running
```

**今天结束时集群的预期状态:** `storage-lab` 不存在;没有本次动态 PV;`local-path` StorageClass、`local-path-storage` namespace 和 provisioner Pod **保留**(明天的 StatefulSet 还会用到它)。**不要执行卸载命令。**

---

## 7. 笔记 02 要答的 6 问(先自己写,再看 §8 对照)

写 `notes/k8s/03-存储/笔记02-StorageClass与动态供给.md`。题目可以抄,答案必须用自己的话。

1. **StorageClass 的位置与字段**:它是集群级还是命名空间级?列出至少 4 个关键字段;它和 PV、PVC 各是什么关系?为什么昨天没有 SC 对象也能静态绑定?
2. **动态供给链路**:从 apply PVC 到 Pod 用上卷,依次经过谁?provisioner 做的是哪一段?PVC 里的 `storageClassName: local-path` 怎样找到 `rancher.io/local-path`?
3. **两种绑定模式**:`WaitForFirstConsumer` 和 `Immediate` 的差别;WFFC 下没有 Pod 时 PVC 是什么状态、为什么;为什么 WFFC 不能用 `pod.spec.nodeName` 指定节点,而要用 `nodeSelector` / `nodeAffinity`?
4. **local-path-provisioner**:它把数据放在目标节点的哪里?生成的 PV 后端类型是什么?nodeAffinity 怎么来的、有什么用?helper Pod 在创建/删除时各做什么?为什么它仍是节点本地存储、不是共享存储?
5. **回收策略**:在动态供给里,SC 的 `reclaimPolicy: Delete` 和 `Retain` 在“删 PVC 之后”分别发生什么?今天删 PVC 后 PV 对象和数据目录各怎样?什么场景应改用 Retain?
6. **默认类与边界**:默认 StorageClass 的注解是什么?PVC 不写 `storageClassName`、指定不存在的 SC、SC 找不到可用 provisioner 时分别会怎样?local-path provisioner 为什么是特权组件,它**不能**提供哪些能力(至少 2 个)?

---

## 8. 参考答案(只用于自查)

1. StorageClass 是**集群级**对象。关键字段:`provisioner`、`reclaimPolicy`、`volumeBindingMode`、`parameters`、`allowVolumeExpansion`、`allowedTopologies`。PVC 是命名空间级的“申领”,PV 是集群级的“存储卷”;PVC 通过 `storageClassName` 指向 SC,PVC 最终绑定 PV。昨天是静态绑定,PV 已经手工存在,绑定器只拿 PV/PVC 的 `storageClassName` **字符串**等条件匹配,不要求有同名 SC 对象。
2. PVC 创建后没有现成 PV → 看它的 SC → SC 指定 provisioner → WFFC 时等 Pod 被调度选定节点 → provisioner 在节点上建目录并创建 PV → 绑定器完成 PVC↔PV 绑定 → kubelet 挂载给 Pod。`storageClassName: local-path` 匹配 SC 对象 `local-path`,该对象的 `spec.provisioner` 是 `rancher.io/local-path`;集群里运行的 local-path-provisioner controller 就是认这个 provisioner 名来干活的。
3. `WaitForFirstConsumer`:延迟到 Pod 被调度后再供给/绑定,所以没有 Pod 时 PVC 可以一直 Pending;好处是卷的拓扑跟着 Pod 的节点/可用区走。`Immediate`:PVC 一创建就供给/绑定,不等 Pod。WFFC 的绑定由调度器在选节点时触发;`spec.nodeName` 直接给 Pod 写死节点会绕过调度器,WFFC 的绑定流程不执行,PVC 可能永远 Pending。`nodeSelector`/`nodeAffinity` 只是调度约束,调度器仍然参与。
4. 默认根目录 `/opt/local-path-provisioner`,本实验目标节点 node02,目录名 `<PV>_<namespace>_<PVC>`;默认后端 `hostPath`;v0.0.30 源码会给 PV 写 `nodeAffinity`(默认 label key `kubernetes.io/hostname`),让后续 Pod 只能去原来那台节点。创建时 helper Pod(busybox)执行 `mkdir -m 0777 -p "$VOL_DIR"`,删除时执行 `rm -rf "$VOL_DIR"`。目录只在 node02 的本地文件系统上,别的节点没有这份数据,也不是共享文件系统。
5. `Delete`:PVC 删除后,PV 对象被清理,provisioner 的 teardown 会删除节点上的卷目录,数据销毁(本实验实测应看到 PV NotFound 且目录空)。`Retain`:PV 对象保留,状态 `Released`,数据仍在节点上,需要管理员手动清理/重建/重新绑定。重要数据(数据库)或需要人工恢复窗口时用 Retain;临时实验/可重建数据用 Delete。
6. 默认类注解:`storageclass.kubernetes.io/is-default-class: "true"`。PVC 不写 class:有默认类走默认类;没有默认类就只能匹配 class 为空的 PV,否则 Pending。指定不存在的 SC:找不到动态 provisioner;除非仍有匹配该 class 字符串的静态 PV,否则 Pending。SC 找不到可用 provisioner/controller:动态供给不发生,PVC 通常 Pending。provisioner 是特权组件:能创建/删除 PV、起 helper Pod、借 hostPath 写节点目录,权限大。它**不能**提供跨节点复制/高可用、备份恢复、加密、跨节点 RWX 共享等(至少写出其中两个)。

> ⚠️ 昨天的 `笔记01` 里,AI 生成的 `nodeName和nodeSelector的区别` 段落不用重复留在存储基础笔记里。把结论(“WFFC 不能用 nodeName,否则绕过调度器导致 PVC Pending;要用 nodeSelector/affinity”)用自己的话写进今天笔记 02 的 Q3;`笔记01` 末尾的“需要我展开讲讲…吗”必须删掉。

---

## 9. 排查与观察点

| 现象 | 先看什么 | 可能原因/处理 |
|---|---|---|
| provisioner Pod 没 Running | `describe pod`、`logs deploy/...` | 拉镜像失败/网络;停,发输出 |
| PVC 没 Pod 时 Pending | `get pvc`、SC 的 bindingMode | WFFC 正常现象 |
| 有 Pod 后 PVC 还 Pending 超过 2min | `describe pvc`、`describe pod`、`get events -n storage-lab`、provisioner logs | Pod 没被调度/没用这个 PVC/helper Pod 拉 busybox 失败 |
| PV 自动出现但名字是随机的 | `get pvc -o jsonpath='{.spec.volumeName}'` | 正常,名字 `pvc-<uuid>` |
| 新 Pod 没写 nodeSelector 也只在 node02 | `get pv -o yaml` 的 nodeAffinity | 正常,PV 拓扑约束 |
| 删 PVC 后 PV 短暂还在 | `get pv "$PV"`、`get pods -n local-path-storage` | teardown helper 正在清理;等 30–60s |
| PV 长时间不消失 | provisioner logs、`describe pvc` | 有 Pod 还在挂?helper Pod 失败?先记录,不强制删 |
| `dyn-peek` 的 `/opt/local-path-provisioner` 还有其他目录 | `ls -la /host`、`get pvc -A` | 可能系统/别的 PVC;不要 rm 别人的目录 |

统一保留证据的命令:

```bash
kubectl get pods,pvc -n storage-lab -o wide
kubectl get pv
kubectl describe pvc -n storage-lab
kubectl get events -n storage-lab --sort-by=.lastTimestamp | tail -25
kubectl -n local-path-storage get pods -o wide
kubectl -n local-path-storage logs deploy/local-path-provisioner --tail=120
```

---

## 10. 今日收口清单

- [ ] `笔记02-StorageClass与动态供给.md` 6 问用自己的话写完(不是截图堆)
- [ ] `实验02-StorageClass与动态供给.md` 有 A/B/C/D 真实输出 + 每组一句结论
- [ ] WFFC 无 Pod Pending、有 Pod Bound、PV 自动出现且带 nodeAffinity/Delete
- [ ] 声明后 Pod 重建数据还在;删 PVC 后 PV 消失、目录清空
- [ ] `storage-lab` 已删;`local-path` 插件保留并 Running
- [ ] 昨天笔记 01 订正完;`gofmt -w code/suanfa/romanToInt.go` 后无 diff
- [ ] LC9 用例过;`git add notes code`、commit、push、`git status` 干净

## 11. 官方/项目链接

- Kubernetes 中文:存储类 https://kubernetes.io/zh-cn/docs/concepts/storage/storage-classes/
- Kubernetes 英文:Storage Classes https://kubernetes.io/docs/concepts/storage/storage-classes/
- Kubernetes:动态卷供给 https://kubernetes.io/docs/concepts/storage/dynamic-provisioning/
- local-path-provisioner v0.0.30 README https://github.com/rancher/local-path-provisioner/tree/v0.0.30
- v0.0.30 部署清单 https://raw.githubusercontent.com/rancher/local-path-provisioner/v0.0.30/deploy/local-path-storage.yaml
- 本地卷在 WFFC + nodeName 下的已知问题 https://github.com/kubernetes/kubernetes/issues/95767
