# K8s 调度实验 04 速查:Pod 间亲和与反亲和

> 用在哪:2026-12-28(周一,阶段 1 前置 Day2)。先读这份,再做 [今日.md](file:///D:/DSH/workspace/plan/今日.md) 的实验 04。
> 前置:昨天你已经用过 nodeAffinity(按**节点 label** 挑节点)和 taint/toleration(节点拒绝 Pod)。今天的依据换成了**已有 Pod 的 label**。

## 0. 三组"亲和"别混

| 机制 | 依据谁的 label | 回答的问题 |
|---|---|---|
| nodeAffinity / nodeSelector | 节点 label | 这个**节点**我能不能去? |
| taint / toleration | 节点 taint + Pod toleration | 这个节点**排不排斥**我? |
| **podAffinity / podAntiAffinity** | **已有 Pod 的 label** + `topologyKey` | 我想去的那个**地方**,有没有(或不能有)某类 Pod? |

一句话:**nodeAffinity 看节点长什么样;podAffinity 看邻居是谁。**

---

## 1. API 长什么样

### 1.1 Pod 亲和(required + preferred)

```yaml
spec:
  affinity:
    podAffinity:
      requiredDuringSchedulingIgnoredDuringExecution:
        - labelSelector:
            matchLabels:
              app: leader
          topologyKey: kubernetes.io/hostname
      preferredDuringSchedulingIgnoredDuringExecution:
        - weight: 100
          podAffinityTerm:            # ← 注意:pod 亲和这里是 podAffinityTerm,不是 nodeAffinity 的 preference
            labelSelector:
              matchLabels:
                app: leader
            topologyKey: kubernetes.io/hostname
```

### 1.2 Pod 反亲和(required + preferred)

```yaml
spec:
  affinity:
    podAntiAffinity:
      requiredDuringSchedulingIgnoredDuringExecution:
        - labelSelector:
            matchLabels:
              app: cache
          topologyKey: kubernetes.io/hostname
      preferredDuringSchedulingIgnoredDuringExecution:
        - weight: 100
          podAffinityTerm:
            labelSelector:
              matchLabels:
                app: cache
            topologyKey: kubernetes.io/hostname
```

**字段名坑(写 YAML 必错点):**

- 是 `spec.affinity.podAffinity` / `spec.affinity.podAntiAffinity`(驼峰,和 nodeAffinity 并列)。
- `required...` 的列表元素**直接**就是 `labelSelector` / `topologyKey` / `namespaces` 这些字段,**没有** `podAffinityTerm:` 这一层。
- `preferred...` 的列表元素是 `weight` + **`podAffinityTerm`**(里面才放 `labelSelector` / `topologyKey`)。写成 `preference:` 是 nodeAffinity 的写法,这里会 YAML 报错/字段不识别。
- `topologyKey` 必填;`labelSelector` 不写则等于匹配所有 Pod(别这么干)。

---

## 2. 四个组合分别在说什么

| 组合 | 调度要求 | 不满足时 |
|---|---|---|
| `podAffinity` **required** | 目标拓扑域里**至少有一个**匹配 `labelSelector` 的已有 Pod | 没有节点通过 → Pod **Pending** |
| `podAffinity` **preferred** | 有匹配 Pod 的拓扑域**加分**(weight 1–100) | **不挡调度**,只是可能没被优先选 |
| `podAntiAffinity` **required** | 目标拓扑域里**不能有**匹配 `labelSelector` 的已有 Pod | 所有候选域都有 → Pod **Pending** |
| `podAntiAffinity` **preferred** | 有匹配 Pod 的拓扑域**减分 / 尽量避开** | **不挡调度**,没处可躲时照样调度 |

**"已运行 Pod 会不会被赶走"**:四个字段都带 `IgnoredDuringExecution` —— 调度完成后,即使匹配的 Pod 被删除 / 新增 / 标签变了,已调度的 Pod **不会因此被驱逐或重新调度**。这和 taint `NoExecute` 的驱逐不一样。

---

## 3. 四个关键细节

### 3.1 `labelSelector` 匹配的是 Pod 的 label

- 匹配的是**已有 Pod** 的 `metadata.labels`(不是节点 label,也不是 Pod 名字)。
- `matchLabels: {app: leader}` → 找 `metadata.labels.app == leader` 的 Pod;也可以用 `matchExpressions`。
- **默认只在当前 Pod 自己的 namespace 里找**。我们全放在 `sched-lab`,所以能看到彼此;跨 namespace 要用 `namespaces: [...]` 或 `namespaceSelector`(今天不碰)。

### 3.2 `topologyKey` 决定"哪里算同一个地方"

- 它填的是**节点上的一个 label 的 key**(不是值)。
- 用 `topologyKey: kubernetes.io/hostname` → 每个节点是一个拓扑域 → "亲和"= **和匹配 Pod 同一台节点**;"反亲和"= **不在同一台节点**。
- 若用 `topologyKey: topology.kubernetes.io/zone` → 同一个可用区(可跨多台节点)算一个域 → "亲和"= 同 zone 即可,不要求同一台。今天的三节点小集群用 hostname 就行。

### 3.3 顺序很重要:先有"锚点",再谈亲和

- required `podAffinity` 找的是**已经存在的**匹配 Pod。先 apply `leader`,等它 `Running`(至少 `NODE` 有值)再 apply 依赖它的 Pod。
- **自匹配坑**:如果一个 Pod 的 `labelSelector` 恰好只匹配自己的 label(如 `app: cache`),那它自己还没被调度,不算"已有 Pod",第一个就会 Pending(除非已有别的同 label Pod)。所以今天用 **leader**(被匹配)和 **follower**(去匹配别人)两个不同的名字/label;反亲和则故意让三个 `cache` 用同一个 `app: cache`,互相排斥。
- 如果 required 的匹配 Pod 后来被删了,已经调度的 follower 不会因此被驱逐;但新的 follower 就找不到锚点了。

### 3.4 反亲和是双向检查的(2026-12-28 修正,重要)

- 调度一个新 Pod 时,scheduler 不只看**新 Pod 自己**的 `podAntiAffinity`(required 会过滤),也会看**已经在节点上运行的 Pod** 的 **required** `podAntiAffinity` 有没有命中这个新 Pod。
- 所以**已有的 required 反亲和也会拦新 Pod**。例:两个运行中的 `cache-1`/`cache-2` 带 `app: cache` 和 required podAntiAffinity(selector `app: cache`),你再建一个带 `app: cache` 的新 Pod——即使新 Pod 自己只写 `preferred`,它也会因为命中**已有 Pod 的 required** 而被排除 → Pending。Events 仍可能是 `didn't match pod anti-affinity rules`,但拦它的不是它自己的 preferred。
- 想单独验证 "preferred 不挡调度":新 Pod 的 label **不要命中**已有 Pod 的 required selector(例如 `app: cache-soft`),同时让它自己的 preferred selector 去匹配已有 `app: cache` 的 Pod。这样两台节点都有它"不想去"的对象 → preferred 把它扣分,但没有 required 拦它 → 仍被调度。
- 另:反亲和的 `preferred` 在打分时给"有匹配 Pod 的拓扑域"减分(权重 1–100),没有 required 那种过滤作用。

### 3.5 怎么判断"调度失败"

`kubectl get pod -n sched-lab -o wide`:

- `Pending` + `NODE=<none>` → 看 `kubectl describe pod ... | tail -25` 的 Events。
- 典型事件原文(以你集群实际输出为准):
  - 亲和没匹配 → `0/N nodes are available: ... X node(s) didn't match pod affinity rules`
  - 反亲和没位置 → `0/N nodes are available: ... X node(s) didn't match pod anti-affinity rules`
  - 注意还会同时出现 control-plane 的 `untolerated taint {...}` 那条。
- `NODE` 已有值、STATUS 是 `ContainerCreating`/`ImagePullBackOff` → **调度已成功**,只是容器还没起来。

---

## 4. 实验 04 的四个观察点(详细 YAML / 命令在今日.md)

| 步骤 | 你造的东西 | 应观察到 |
|---|---|---|
| 04-A | `leader`(label `app=leader`,nodeSelector 钉在 `k8s-node01`);`follower-affinity` 带 required podAffinity 匹配 `app=leader` | `follower-affinity` 的 NODE 也是 **`k8s-node01`**(即使 node02 空着)——被"吸"到 leader 所在节点 |
| 04-A2 | `affinity-miss` 带 required podAffinity,但匹配 `app=no-such-app` | **Pending**;Events 含 `didn't match pod affinity rules` |
| 04-B | `cache-1`、`cache-2`、`cache-3`,都带 label `app=cache` 且 required podAntiAffinity 匹配 `app=cache` | 前两个分别落在 **两个不同的 worker**(谁先落哪台都行);第三个 **Pending**,Events 含 `didn't match pod anti-affinity rules` |
| 04-C | ⚠️ 原设计有错:`cache-soft` 带 `app=cache` 会先被已有 `cache-1`/`cache-2` 的 **required** 反亲和拦住 → Pending。**正确做法:把新 Pod 的 label 改成 `app: cache-soft`(不再命中 required selector),自己的 preferred selector 仍匹配 `app: cache`** | 仍被调度到某个 worker(不是 Pending)——两台都有 cache 了也挡不住它,证明软反亲和只是"尽量避开"。第一次的 Pending 是已有 required 反亲和造成,不是 preferred |

> 04-B 的 cache-1/2/3 用同一份 YAML,只改 `metadata.name`。04-C 不能沿用 `app: cache` 这个 label:要在 04-B 的 YAML 基础上改 name、**label 改成 `app: cache-soft`**、把 `podAntiAffinity.requiredDuringSchedulingIgnoredDuringExecution:` 换成 `podAntiAffinity.preferredDuringSchedulingIgnoredDuringExecution:` 再加 `- weight: 100` + `podAffinityTerm:`(见今日.md 的完整 YAML)。

**清理**:今天没有改节点 label / taint,只需删 namespace:

```bash
kubectl delete namespace sched-lab
kubectl get ns sched-lab          # 期望 NotFound
```

---

## 5. 官方文档(只读这一节)

- 将 Pod 指派给节点 → **Pod 间亲和性与反亲和性**:https://kubernetes.io/zh-cn/docs/concepts/scheduling-eviction/assign-pod-node/

读不懂字段时用集群自带说明:

```bash
kubectl explain pod.spec.affinity.podAffinity
kubectl explain pod.spec.affinity.podAffinity.requiredDuringSchedulingIgnoredDuringExecution
kubectl explain pod.spec.affinity.podAntiAffinity.preferredDuringSchedulingIgnoredDuringExecution
```
