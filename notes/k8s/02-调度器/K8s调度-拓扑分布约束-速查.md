# K8s 调度实验 05 速查:Pod 拓扑分布约束(TopologySpreadConstraints)

> 用在哪:2026-12-29(周二,阶段 1 前置 Day3)。先读这份,再做 [今日.md](../今日.md) 的实验 05。
> 前置:昨天学了 Pod 间亲和/反亲和(看"和哪些 Pod 同/不同节点");今天看的是**同类 Pod 在各个拓扑域里的数量差**——既要分散,又允许有限的不均匀。
> 版本:2026-12-29;对照 Kubernetes v1.29 官方「Pod 拓扑分布约束」。今天的实验用 `nodeTaintsPolicy` / `minDomains`(v1.29 中均为 beta、默认开启)。

## 0. 一句话区别

| 机制 | 依据 | 管什么 |
|---|---|---|
| nodeAffinity | 节点 label | 能不能去这个节点 |
| podAffinity / podAntiAffinity | 已有 Pod 的 label + topologyKey | 必须/尽量不要和某类 Pod 同域;偏"同一台 / 不同台"这样硬性 |
| **topologySpreadConstraints** | **匹配 Pod 的数量在各域的分布** | **maxSkew:域之间最多差几个;不要求绝对不共处** |

例子:3 个副本、2 个可用域、`maxSkew: 1` → 允许 2:1,不允许 3:0(3-0=3>1)。它比 anti-affinity 灵活:不是"一台只能一个",而是"别差太多"。
`topologySpreadConstraints` 和前面的约束可以同时使用;多个 topologySpreadConstraints 之间是 AND。

---

## 1. API 骨架

```yaml
spec:
  topologySpreadConstraints:
    - maxSkew: 1
      topologyKey: kubernetes.io/hostname
      whenUnsatisfiable: DoNotSchedule      # 或 ScheduleAnyway
      labelSelector:
        matchLabels:
          app: spread-lab
      nodeTaintsPolicy: Honor               # 可选;今天 A/B 必写,原因见 §2.2
      # minDomains: 3                       # 可选;只能和 DoNotSchedule 一起用
```

注意它在 `spec.topologySpreadConstraints`(**顶层字段**),不是 `spec.affinity` 下面。名字也容易写错:是 `topologySpreadConstraints`(少了 s 会报错)。

---

## 2. 关键字段

### 2.1 `maxSkew`:允许的最大不均匀程度

- 必须是**大于 0 的整数**。
- 对 `DoNotSchedule`:检查一个候选节点所在拓扑域时,看**把新 Pod 算进目标域后**的匹配 Pod 数,与**所有 eligible domains 中现有匹配数的最小值**之差是否 ≤ `maxSkew`。超过 → 这个域不能被选。
- 举例(3 个 eligible 域,分别有 2、2、1 个匹配 Pod,maxSkew=1):最小值=1;新 Pod 只能放进有 1 个的域(放完 2,2,2;2-1=1 ≤1);放进有 2 个的域会变成 3,3-1=2 >1,不行。
- 对 `ScheduleAnyway`:不拿它做硬过滤,只用于**给"能减少 skew 的节点"更高分**。`ScheduleAnyway` 不能写 `minDomains`(API 校验会拒绝)。

### 2.2 `topologyKey` 与"哪些域算数":我们集群特别容易错的地方

- `topologyKey` 是**节点 label 的 key**,值相同的节点属于同一个拓扑域。用 `kubernetes.io/hostname` → 每台节点一个域(今天都用它)。
- **eligible domains 受 `nodeAffinityPolicy` / `nodeTaintsPolicy` 影响:**
  - `nodeAffinityPolicy`(默认 null = **Honor**):只计入满足该 Pod `nodeSelector/nodeAffinity` 的节点。
  - `nodeTaintsPolicy`(默认 null = **Ignore**!):`Ignore` 表示**所有节点都算**,即使它带污点、这个 Pod 根本调度不上去;`Honor` 表示只计入"没有污点、或新 Pod 有 toleration"的节点。

**为什么今天 A/B 要显式写 `nodeTaintsPolicy: Honor`?**
你的 k8s-master01 带 `node-role.kubernetes.io/control-plane:NoSchedule`。如果不写(默认 Ignore),master 会作为**0 个匹配 Pod 的第三个域**参与"全局最小值";两个 worker 各 1 个之后,再放第 3 个就会相对 master 的 0 算成 skew=2>1 → Pending。这不是你想要的"两个 worker 的均匀分布"实验。
写 `nodeTaintsPolicy: Honor` 后,控制面不参与计数,eligible domains = 两个 worker。A 的 4 个 Pod 就能稳定看出 2:2。
> 注意:这是 v1.29 的字段行为(字段 1.26 起 beta、默认启用);你的集群 v1.29.0 应支持。开始前用 `kubectl explain pod.spec.topologySpreadConstraints` 看一下有没有 `nodeTaintsPolicy`、`minDomains`——有再继续。

### 2.3 `whenUnsatisfiable`

| 值 | 含义 |
|---|---|
| **DoNotSchedule**(默认) | 硬约束:没有任何节点通过拓扑分布检查 → Pod **Pending**;Events 里通常含 `didn't match pod topology spread constraints`(以实际为准) |
| **ScheduleAnyway** | 软约束:**不挡调度**,只优先选能减少 skew 的节点 |

### 2.4 `labelSelector`:数的是"谁"

- 只统计**和目标 Pod 同一个 namespace** 里、**metadata.labels 匹配** `labelSelector` 的已有 Pod(当前 Pod 也算进目标域的计数)。
- **只看 label,不看那个 Pod 自己有没有写 topologySpreadConstraints**:没有写 TSC、但 label 匹配的 Pod 也会被算进去。所以做实验时不同实验用不同 label(`app: spread-lab` / `app: mindom-lab` / `app: soft-lab`),避免互相污染。
- 别的 namespace、label 不匹配的 Pod 不计入。

### 2.5 `minDomains`:希望至少有几个域

- 可选,必须 >0;**只能与 `whenUnsatisfiable: DoNotSchedule` 一起用**。
- 当**实际 eligible domains 数 < minDomains** 时,计算 skew 时把**全局最小值当成 0**(即按"还缺的域是 0 个 Pod"来算);默认不写相当于 minDomains=1。
- 今天实验 B:`minDomains: 3`,但只有 2 个 worker(设置 nodeTaintsPolicy: Honor 后只有两个 eligible domains) → 全局最小值视为 0。第 1 个任一 worker 可去(放完 1,0;1-0=1 ≤1);第 2 个必须去另一台(放完 1,1);第 3 个无论放哪台都变成 2 - 0 =2 >1 → **Pending**。
- 它的用途:比如你期望跨 3 个可用区打散,但只开了 2 个区 → 宁可 Pending 也不要只挤在两个区。**不要给 ScheduleAnyway 写 minDomains。**

---

## 3. 和 podAntiAffinity 的区别(面试常问)

1. `podAntiAffinity` 是"同一域内**不能有**匹配 Pod";`topologySpreadConstraints` 允许同域有多个,只限制**域间数量差 ≤ maxSkew**。
2. antiAffinity 可以看 `topologyKey` + 已有 Pod 标签;spread 也看 labelSelector,但多了"每个域里有几个"的计数和 `maxSkew`、`minDomains`。
3. 多个副本要跨节点/可用区尽量均匀,现代 K8s 更常用 `topologySpreadConstraints`;硬性"绝对不能同机"才用 required anti-affinity。
4. `preferred` anti-affinity 是打分;**`ScheduleAnyway`** 同样只是打分,不拦截。

---

## 4. 实验 05 三个观察点(详细 YAML / 步骤在今日.md)

| 步骤 | 你造什么 | 应观察到 |
|---|---|---|
| 05-A | 4 个 Pod `spread-1..4`,label `app: spread-lab`;`maxSkew:1`、`hostname`、`DoNotSchedule`、**`nodeTaintsPolicy: Honor`** | 第 1 个任一 worker;第 2 个另一台;第 3 个任一;第 4 个补到少的那台 → **最终 node01:2、node02:2**,没有一个 Pending |
| 05-B | 3 个 Pod `mindom-1..3`,label `app: mindom-lab`;除了 maxSkew1/DoNotSchedule/Honor,**再加 `minDomains: 3`** | `mindom-1`、`mindom-2` 分居两台 worker;**`mindom-3` Pending**,Events 含 `didn't match pod topology spread constraints`(实际措辞照抄) |
| 05-C | 3 个 Pod `soft-1..3`,label `app: soft-lab`;`maxSkew:1`、`whenUnsatisfiable: ScheduleAnyway`;**`nodeTaintsPolicy: Ignore`(或不写)** | 三个 **都调度成功**(都有 NODE,不会 Pending)。因为 Ignore 把 master 算作 0 的域,三台 worker 中至少一个会有 2 个→最大差 2>maxSkew1;但 ScheduleAnyway 只是打分,**照样调度** |

> **⚠️ 为什么 C 要故意 `nodeTaintsPolicy: Ignore`/不写?** 如果 C 也 Honor,只剩两个 worker,再放两个/三个都能找到满足 skew 的节点,就看不出"违反 maxSkew 仍被调度"。C 用默认 Ignore 让 master 这个 0 域参与计算,才制造出 maxSkew 超了但 soft 不拦的对照。
> 不要把 B 的 `minDomains` 复制到 C:`minDomains` 只能配 DoNotSchedule。

**清理**:今天没有改任何节点;只删 namespace:

```bash
kubectl delete namespace sched-lab
kubectl get ns sched-lab       # 期望 NotFound
```

---

## 5. 官方文档

- Pod 拓扑分布约束:https://kubernetes.io/zh-cn/docs/concepts/scheduling-eviction/topology-spread-constraints/
- 字段说明:`kubectl explain pod.spec.topologySpreadConstraints`

读不懂的字段,先看这里说的"eligible domains / nodeTaintsPolicy / minDomains / maxSkew";今天 A/B/C 用的是同一套骨架,只改 `whenUnsatisfiable`、`minDomains`、`nodeTaintsPolicy` 三个变量。
