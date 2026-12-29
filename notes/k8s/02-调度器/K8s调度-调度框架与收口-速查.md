# K8s 调度:调度框架扩展点与进阶收口(12/31 Day5)

> 2026-12-31(周四)配套速查。先读 §1–§2,再做 §2 的笔记 5 问;§3 是横向对照表的参考版;§4 是 12 题自测的参考答案(**做完自测再对答案**)。
> 官方原文:[调度框架](https://kubernetes.io/zh-cn/docs/concepts/scheduling-eviction/scheduling-framework/) · [Kubernetes 调度器](https://kubernetes.io/zh-cn/docs/concepts/scheduling-eviction/kube-scheduler/) ·
> 扩展点顺序与阶段划分按 **K8s v1.29.0 源码**核对(`pkg/scheduler/schedule_one.go`,见 §6)。

---

## 0. 今天的目标与产出

| 类型 | 内容 | 产出 |
|---|---|---|
| 新内容 | 调度框架扩展点 + 调度周期/绑定周期(§1–§2) | `notes/k8s/02-调度器/调度框架与扩展点.md`(5 问) |
| 收口 | 把四周学的调度机制收进一页对照表(§3 参考版) | `notes/k8s/02-调度器/调度器进阶对照表.md` |
| 自测 | 12 题闭卷 + 对答案(§4) | `notes/k8s/02-调度器/调度器进阶自测.md` |
| 算法 | LC 242 有效的字母异位词 | `code/suanfa/isAnagram.go` |

**今天不新建任何集群对象**;开工只做只读检查,确认 `sched-lab` 已删、`lab-*` PriorityClass 已清干净。

---

## 1. 先把整条调度流程串起来

### 1.1 kube-scheduler 做什么

- kube-scheduler 通过 **watch** 发现"新创建、还没有 `spec.nodeName`"的 Pod,为它挑一个节点,然后通知 apiserver(绑定 / Binding)。
- 经典两步:**Filtering(过滤)** 找出可行节点 → **Scoring(打分)** 给可行节点排序选最高分;分数相同就随机选。
- Pod 可以用 `schedulerName` 选择调度器 profile;默认是 `default-scheduler`。kube-scheduler 支持在配置里定义多个 profile(今天知道有这回事即可)。
- **调度框架(Scheduling Framework)** 是 kube-scheduler 的可插拔架构:一组**直接编译进调度器**的插件 API,大部分调度功能由插件实现;插件注册到下面这些扩展点上。它不是 admission webhook,也不是运行在集群外的独立服务。

### 1.2 调度周期 vs 绑定周期

一次调度尝试("调度上下文")分两段:

| 阶段 | 做什么 | 串行/并发 |
|---|---|---|
| **调度周期 scheduling cycle** | 为 Pod 选一个节点:预处理、过滤、打分、选点、预留、许可 | **串行**(一个 Pod 的调度周期结束后才取下一个 Pod) |
| **绑定周期 binding cycle** | 把"放到哪个节点"的决定应用到集群:等 Permit 批准 → PreBind → Bind → PostBind | **可与下一个 Pod 的调度周期并发** |

- 调度周期或绑定周期都可能被中止(Pod 不可调度或内部错误);Pod 会回到队列重试。
- 绑定比较慢(要调 apiserver/卷挂载等),所以选定节点并 **Reserve** 后就能让下一个 Pod 开始调度,绑定放到 goroutine 里并发做;代价是绑定期资源只是"被假设/预留",所以要有 Assume + Reserve + Unreserve 这一套来防竞态和回滚。
- 如果 Reserve 之后任何一步失败(Reserve 失败、Permit 拒绝/超时、PreBind 失败、Bind 失败等),都会触发 **Unreserve**(针对所有 Reserve 插件,按 Reserve 调用顺序的**相反顺序**),并清掉缓存里"假设已占用"的 Pod。

### 1.3 v1.29 的扩展点顺序(按源码)

```
未调度的 Pod
   │  进入队列:QueueSort(默认 PrioritySort:先 priority,同优先级再按时间)
   ▼
[调度周期,串行]
 PreFilter
   → Filter(逐节点硬约束;节点之间可并发) ── 没有任何可行节点 ──→ PostFilter(默认 DefaultPreemption;尝试抢占)
   │ 至少一个可行节点                                                     │
   ▼                                                                      ▼
 PreScore → Score → NormalizeScore                                提名 nominatedNodeName / 失败;
   │                                                               Pod 回队列,下一轮再试
   ▼
 Reserve(预留;失败即 Unreserve)
   → Permit(approve / deny / wait)
   │ 成功
   ▼
[绑定周期,可与下一个 Pod 的调度周期并发]
 WaitOnPermit(若 Permit 是 wait) → PreBind → Bind → PostBind
```

> 记忆版:**先 QueueSort 选谁,再 PreFilter/Filter 筛节点;(筛没了才)PostFilter 抢;PreScore/Score 排序;Reserve/Permit 占位放行;PreBind/Bind/PostBind 落地。**
> 注意:**PostFilter 只在"没有可行节点"时调用**;成功也只是"提名+抢掉 victim",Pod 这轮仍是 Pending,要等 victim 删除后下一轮再调度(即 12/30 实验 06 看到的过程)。

---

## 2. 扩展点逐个看

| 扩展点 | 什么时候 | 关键行为 / 失败后果 | 和前面学的调度机制的关系 |
|---|---|---|---|
| **QueueSort** | 入队排序 | 对队列里的 Pod 排序(`Less(Pod1, Pod2)`);同一时刻只能启用一个队列排序插件 | 默认 `PrioritySort`:**priority 高的先被取出**,同优先级再按时间。这就是"优先级影响调度顺序"的地方 |
| **PreEnqueue** | 加入 active queue 之前(较新版本) | 所有 PreEnqueue 插件都返回 Success 才允许进 activeQ;否则放进内部不可调度池,且**不会**被标记成 `Unschedulable` 条件 | 了解即可 |
| **PreFilter** | 每个调度周期,Filter 之前 | 预处理 Pod 信息,或检查集群/Pod 必须满足的前置条件;PreFilter 返回错误会中止调度周期 | 例如 `NodePorts` 在 PreFilter 里收集 Pod 申请的 hostPort;TaintToleration 的软约束数据也在 PreScore 准备 |
| **Filter** | 每个节点,按配置的顺序调用 | **硬约束**:任何一个 Filter 插件说该节点不可行,该节点即被淘汰,**该节点剩余的 Filter 插件不再调用**;节点之间可并发评估 | nodeSelector / required nodeAffinity、taint 的 NoSchedule/NoExecute、required podAffinity/antiAffinity、TSC 的 DoNotSchedule、hostPort(NodePorts)、资源 requests(NodeResourcesFit)都在这里 |
| **PostFilter** | **只有** Filter 之后没有可行节点时 | 插件按顺序调用;一旦某个插件把节点标记为 Schedulable,其余 PostFilter 插件就不再调用;典型实现是抢占 | `DefaultPreemption` 在这里;**priority 的另一个作用点就是这里** |
| **PreScore** | 有可行节点后,Score 之前 | 生成可供 Score 插件共享的状态;失败会中止调度周期 | 如 TaintToleration 在这里收集与 `PreferNoSchedule` 有关的 toleration |
| **Score** | 每个可行节点、每个 Score 插件 | 给节点打分(每个插件返回范围 **0–100** 的整数);节点得分越高越受偏好 | preferred nodeAffinity、preferred pod(anti)affinity、TSC 的 ScheduleAnyway、taint 的 PreferNoSchedule、NodeResourcesFit 的默认 LeastAllocated、ImageLocality 等 |
| **NormalizeScore** | 每个 Score 插件、每个调度周期一次 | 在最终排名前,对该插件自己的 Score 结果做归一化/缩放(如映射到 0–100),避免不同量纲互相压过 | 它只改分数尺度,不改变"过滤",也不改变各插件权重 |
| **Reserve** | 节点已选定、真正 Bind 之前 | 为这个 Pod 预留状态/资源,防止等待绑定时资源被别人抢走;Reserve 失败会触发 Unreserve | 你看到调度器日志里的 "assumed pod" / 缓存假设占用,就是为了让它能继续调度下一个 Pod |
| **Permit** | 调度周期的最后一步(调用阶段) | 三种结果:**approve** 全部批准才进入绑定;**deny** 任一拒绝则回队列并 Unreserve;**wait**(带超时)绑定周期阻塞等待批准,超时变 deny 并回队列/Unreserve | 会引入"等别人批准才能绑定"的自定义调度逻辑;默认插件一般直接 approve |
| **PreBind** | 绑定周期 | 绑定前的准备工作(如制备/挂载卷);失败则回队列并触发 Unreserve | — |
| **Bind** | 绑定周期 | 把 Pod 绑定到节点;按配置顺序调用,第一个处理该 Pod 的 Bind 插件生效,剩余 Bind 插件跳过 | 默认 `DefaultBinder`;绑定成功会写 `spec.nodeName` 并发 Scheduled 事件 |
| **PostBind** | 绑定周期末尾 | 信息性收尾,可用于清理关联资源 | — |
| **Unreserve** | 不是独立调度步骤 | Reserve 之后任何一步失败时调用;所有 Reserve 插件的 Unreserve 按 Reserve 调用的**相反顺序**执行;实现必须幂等、不能失败 | 保证失败后预留状态被清掉 |

**插件配置(了解)**:可以用 `KubeSchedulerConfiguration` 的 `profiles` 启用/禁用插件或调整 Score 插件权重;自定义调度插件要编译进 kube-scheduler(社区有 `scheduler-plugins` 项目);也可以用调度器 extender(HTTP 扩展)接外部逻辑。今天的范围是"知道扩展点在哪里、每个机制落在哪个点",不写插件。

---

## 3. 调度器进阶横向对照表(参考版)

> 这是给你对答案用的参考版。**你的产出要用自己的话重写一页**,至少覆盖下面这些机制;写完后合上资料,能只凭记忆把"阶段、硬/软、失败表现"三列说出来。

### 3.1 这张表的读法

- **阶段**:入队排序 / PreFilter / Filter / Score / PostFilter / 其它。
- **硬/软**:硬约束不满足 → 该节点不可行(Pod 可能 Pending);软约束只影响打分,不会单独导致 Pending。
- Event 文字随版本和集群状态变化,下面给的是常见关键词(以 `kubectl describe` 实际输出为准)。

### 3.2 对照表(窄版:5 列)

> 表格只放短字段;字段/对象和踩坑点放在表后。**不要把它扩成 7 列宽表**——在 Typora 里列多 + 长单元格会把最右几列挤到只剩一个字宽甚至截断。

| 机制 | 阶段 | 硬/软 | 不满足时 Pod 的结果 | 常见 Events 关键词(以实际为准) |
|---|---|---|---|---|
| `nodeSelector` | Filter | 硬 | 无匹配节点 → Pending | `didn't match Pod's node affinity/selector` |
| nodeAffinity **required** | Filter | 硬 | 无匹配节点 → Pending | 同上 |
| nodeAffinity **preferred** | Score | 软 | 仍会被调度(可能不是首选) | 不因此 Pending |
| taint **NoSchedule** | Filter | 硬 | 不容忍就不能放该节点;可能 Pending | `untolerated taint {key: value}` |
| taint **NoExecute** | Filter + 运行时驱逐 | 硬 | 调度时不容忍不能放;已在节点上的不容忍 Pod 被驱逐 | 节点 taint 相关事件;Pod Evicted |
| taint **PreferNoSchedule** | Score | 软 | 尽量避开,但可以被调度 | 不因此 Pending |
| podAffinity **required** | Filter | 硬 | 没有满足亲和的节点 → Pending | `didn't match pod affinity rules` |
| podAntiAffinity **required** | Filter | 硬 | 全部节点都被排掉 → Pending | `didn't match pod anti-affinity rules` |
| podAffinity / antiAffinity **preferred** | Score | 软 | 仍会被调度 | 不因此 Pending |
| TSC **DoNotSchedule** | Filter | 硬 | 所有候选域 skew 超限 → Pending | `didn't match pod topology spread constraints` |
| TSC **ScheduleAnyway** | Score | 软 | 仍会被调度,只是尽量分散 | 不因此 Pending |
| **priority + 抢占** | 入队排序 + PostFilter | 不适用 | 高的先试;Filter 失败且可删严格更低优先级 Pod 时才抢占 | Pending 的 `preemption:` 说明;victim `Preempted` |
| **preemptionPolicy: Never** | PostFilter 资格 | 不适用 | 自己不能抢;仍可被更高优先级抢;仍按 priority 排队 | `not eligible due to preemptionPolicy=Never` 之类 |
| **hostPort** | Filter(NodePorts) | 硬 | 同节点端口已被已调度 Pod 声明 → 该节点不可行 | `didn't have free ports for the requested pod ports` |
| **requests** | Filter(NodeResourcesFit) + Score(默认 LeastAllocated) | 硬 + 软 | 放不下 → Pending | `Insufficient cpu` / `Insufficient memory` 等 |

**看哪些字段 / 对象(原来的"看哪些"列移到这里):**

- `nodeSelector` / nodeAffinity:Pod 的 `spec.nodeSelector`、`spec.affinity.nodeAffinity` ↔ **Node 的 `metadata.labels`**;required 的 `matchExpressions` 之间 AND、`nodeSelectorTerms` 之间 OR。
- taint / toleration:Node 的 `spec.taints` ↔ Pod 的 `spec.tolerations`;NoExecute 可带 `tolerationSeconds`。
- podAffinity / antiAffinity:Pod 的 `spec.affinity.podAffinity` / `podAntiAffinity`(required 或 preferred + weight 1–100);匹配的是 Pod label + namespace + topologyKey(`kubernetes.io/hostname` = 同一节点);默认只看同一 namespace。
- TSC:Pod 的 `spec.topologySpreadConstraints`(maxSkew、topologyKey、whenUnsatisfiable、labelSelector、nodeTaintsPolicy、nodeAffinityPolicy、minDomains);labelSelector 统计同 namespace 且 label 匹配的 Pod。
- priority / 抢占:`PriorityClass.value` 由准入控制器解析进 Pod 的 `spec.priority`;`preemptionPolicy` 也由准入控制器写入;抢占时看 `status.nominatedNodeName`,最终落点看 `spec.nodeName`。
- hostPort:Pod 的 `spec.containers[].ports[].hostPort`。
- requests:Pod 的 `spec.containers[].resources.requests` ↔ 节点 Allocatable 与已分配 requests。

**易错点(高频,背这几条):**

- `nodeSelector` 匹配的是 **Node 的 labels**,不是 Pod label。
- toleration 只是"许可",不是"吸引/选择";它不会让 Pod 优先去被容忍的节点。
- podAntiAffinity **required 是双向检查**:已有 Pod 的 required 规则也会拦新 Pod(12/28 踩过的坑)。
- preferred **不拦**,但别的 Pod 的 required 规则仍可能让它 Pending;AND/OR 别混:`matchExpressions` AND、`nodeSelectorTerms` OR。
- nodeAffinity 的 `IgnoredDuringExecution`:只在调度时看节点 label,之后节点 label 变化不驱逐。
- taint `PreferNoSchedule` 是 **Score 软偏好**,不是 Filter 硬过滤;`NoSchedule` / `NoExecute` 才是 Filter。
- TSC:v1.29 不写 `nodeTaintsPolicy` 默认 **Ignore**(带污点节点也作为 0 个的域计入,12/29 的 C 就是这个);`minDomains` 只能配 `DoNotSchedule`;labelSelector 不看对方 Pod 是否写了 TSC。
- priority 不在 Filter、也不在 Score:它是**入队排序 + PostFilter 抢占**;victim 必须**严格低于**抢占者;尽量少删;PDB 只是 best-effort;不做跨节点抢占;`nominatedNodeName` ≠ 最终 `nodeName`。
- `preemptionPolicy: Never` 只约束"自己不去抢别人",**仍可被更高优先级 Pod 抢占**。
- hostPort:调度器只看 Pod **声明**的 hostPort,不检查宿主机上普通进程;requests:调度看 requests,不看实时 usage;requests 满足后 NodeResourcesFit 也会打分(默认 LeastAllocated)。

### 3.3 Pending 排查三步(写进你的对照表底部)

1. **看现象与事件**:`kubectl get pod <pod> -n <ns> -o wide` 看 STATUS(是否 Pending、有没有 NOMINATED NODE);`kubectl describe pod <pod> -n <ns>` 看 Events 和 Conditions,抄下最新一条 FailedScheduling 的原文。
2. **看 Pod 的"要求"**:`kubectl get pod <pod> -n <ns> -o yaml`(或 jsonpath)检查 `nodeSelector`、`affinity`、`tolerations`、`topologySpreadConstraints`、`priorityClassName`、`containers[].ports[].hostPort`、`containers[].resources.requests`;顺带看 `spec.priority`、`spec.preemptionPolicy`、`status.nominatedNodeName`。
3. **看集群的"供给"**:`kubectl get nodes -o wide --show-labels` 和 `kubectl describe node <node>` 看 Ready 状态、是否 unschedulable(cordon),节点 labels、taints、Allocatable 以及 Allocated resources;`kubectl get pods -A -o wide` 看该节点上已有什么 Pod。
4. **把第 1 步的事件对上 §3.2 的关键词**,就能知道是哪一层/哪个机制拦的;改约束、改资源或等资源释放,而不是动节点。

> 常见 Events → 机制:`untolerated taint` → taint/toleration;`didn't match Pod's node affinity/selector` → nodeSelector/nodeAffinity;`didn't match pod affinity/anti-affinity rules` → required pod affinity/anti-affinity;`didn't match pod topology spread constraints` → TSC DoNotSchedule;`didn't have free ports ...` → hostPort(NodePorts);`Insufficient` → 资源 requests;`preemption:` 后面的话 → PostFilter 抢占结果。

---

## 4. 闭卷自测:12 题 + 参考答案

### 4.1 题目(闭卷,先写答案再对 §4.2)

1. **NodeAffinity 硬 vs 软。** Pod A 的 `requiredDuringSchedulingIgnoredDuringExecution` 的 nodeSelectorTerms 匹配不到任何节点;Pod B 只有 `preferredDuringSchedulingIgnoredDuringExecution` weight 100 指向 `k8s-node01`,但 node01 剩余资源不够、node02 够。A、B 各自什么结果?为什么?
2. **Toleration 的语义。** 节点 `k8s-node01` 有 taint `dedicated=taint-lab:NoSchedule`;Pod 加了匹配的 toleration 但没写 nodeSelector/nodeAffinity。它一定会去 node01 吗?toleration 是"许可"还是"选择/吸引"?要指定去 node01 至少写什么?
3. **反亲和是双向的。** `k8s-node01` 上有 `cache-1`(label `app=cache`,required podAntiAffinity 匹配 `app=cache`),`k8s-node02` 空着。新 Pod `cache-2` 自己**没写**任何 affinity,label 也是 `app=cache`。它能调度吗?落到哪?为什么?如果两个 worker 各有一个 `app=cache` 的 Pod,`cache-3` 会怎样?
4. **拓扑分布的 nodeTaintsPolicy。** TSC:`maxSkew: 1`,`topologyKey: kubernetes.io/hostname`,`whenUnsatisfiable: DoNotSchedule`,labelSelector `app=spread`,`nodeTaintsPolicy: Honor`。两个 worker 上 `app=spread` 各 1 个;master 带 control-plane NoSchedule 污点、没有 `app=spread`。再来一个 `app=spread` 的 Pod,它能调度吗?落到哪?如果把 `nodeTaintsPolicy: Honor` 删掉(v1.29 默认),结果会变吗?为什么?(假设资源、nodeSelector 都满足,只看 TSC 和污点)
5. **优先级高什么时候才"抢"?** 高优先级 Pod P(priority 10000)和低优先级 Pod L(priority 1000)都 Pending;集群空余资源足够。P 会先调度吗?P 会抢占 L 吗?此时此刻优先级起的是什么作用?什么条件下才会进入抢占?
6. **谁能当 victim。** P(priority 10000)Filter 失败;节点上有 A(1000)、B(10000)、C(2000)。只移除 A 就能放下 P。问:P 能把 B 当 victim 吗?C 会被删吗?为什么?
7. **Never 三连。** 对 `preemptionPolicy: Never` 且 priority 20000 的 Pod:(a) 它能抢占 priority 1000 的 Pod 吗?(b) 它能排在 priority 1000 的 Pending Pod 前面被调度吗?(c) 它会被 priority 30000 的 Pod 抢占吗?各一句 + 理由。
8. **把顺序排好 & 标注周期。** 排序:`PreFilter, Filter, PostFilter, PreScore, Score, NormalizeScore, Reserve, Permit, PreBind, Bind, PostBind`。标注哪些在调度周期、哪些在绑定周期;`PostFilter` 在什么条件下才会调用?(`QueueSort` 在哪里?)
9. **Filter 与 Score 的机制。** Filter:对每个节点按配置顺序调用插件;某个插件判该节点不可行后,该节点剩下的 Filter 插件还调用吗?节点之间是否并行?Score:每个插件的分值范围是多少?多个 Score 插件的分数怎么合成最终节点分?最高分并列时如何选?
10. **NormalizeScore。** 它每个插件、每个调度周期被调用几次?在什么之后调用?用途是什么?
11. **Permit 与 Unreserve。** Permit 能返回哪三种结果?`wait` 超时后会怎样?若 Reserve 成功,但后面的 Permit 拒绝/超时、PreBind 失败或 Bind 失败,会调用什么清理?按什么顺序调用?
12. **Pending 排查。** 写出你排查一个 Pending Pod 的前三步命令/动作;并指出以下 Events 关键词大致对应哪类原因:`untolerated taint`、`didn't match Pod's node affinity/selector`、`didn't match pod affinity/anti-affinity rules`、`didn't match pod topology spread constraints`、`didn't have free ports for the requested pod ports`。

### 4.2 参考答案与解析(做完再看)

1. **A → Pending**(required nodeAffinity 是 Filter 硬约束,没有节点匹配;Events 常见 `didn't match Pod's node affinity/selector`)。**B → 调度到 node02**(preferred 只参与 Score;node01 因资源不够在 Filter 就被排除、根本不进打分;node02 可行且是唯一可行节点,所以 B 去 node02。preferred 不会把 B 留成 Pending)。
2. **不一定。** toleration 只是"许可/容忍"(让 Pod 能放在被容忍的节点上),**不是选择/吸引**,不会把 Pod 拉向 node01;没有其他约束时 Pod 仍可能被调度到 node02 等任意合适节点。要指定去 node01:写 `nodeSelector: {kubernetes.io/hostname: k8s-node01}`(或 required nodeAffinity;也可以 nodeName 但会绕过调度器,不建议)。
3. **能调度,去 node02。** 调度 cache-2 时,除了看 cache-2 自己的规则,还要看节点上**已有 Pod 的 required podAntiAffinity**:cache-1 的 selector 命中 `app=cache` 的 cache-2,所以 node01 被排除;node02 空着 → 可调度。**若两个 worker 各已有一个 `app=cache` 且带 required podAntiAffinity 的 Pod,cache-3 会被两台都拦下 → Pending**,Events 常见 `didn't match pod anti-affinity rules`。
4. **带 Honor:能调度,落到某个 worker(node01 或 node02 都会产生 2:1 的分布,哪个被选中看调度结果)。** Honor 下 master 因污点不算 eligible domain;两个 worker 域 1:1,min=1,新 Pod 放到任一 worker 后 2−1=1 ≤ maxSkew 1,通过 Filter。**删掉 Honor(默认 null=Ignore):结果变为 Pending。** Ignore 下 master(污点、0 个)也作为 eligible domain,min=0;新 Pod 放任一 worker 都是 (1+1)−0=2 > 1,Filter 失败;master 又因 NoSchedule 污点不可调度 → 没有节点可行 → Pending。
5. **P 会先被调度**(优先级在队列排序里,高优先级先被取出),但**不会抢占 L**——资源足够时 P 直接通过 Filter,不会走到 PostFilter。此刻优先级的作用只是**排队顺序**。只有 P 找不到可行节点(Filter 失败)、且节点上存在**优先级严格低于 P** 的 Pod、删掉它们后 P 能调度时,才会在 **PostFilter** 进入抢占。两者都调度成功后,L 也会被调度。
6. **B 不能被抢**:B 的 priority 10000 与 P 相等,而 victim 必须**严格低于**抢占者。**C 不会被删**:C(2000)虽是合法候选,但抢占会尽量少删——先假设移除所有低优先级 Pod(A、C)看 P 能否放下,再逐个 reprieve(放回);既然"只移除 A 就够",C 能放回并被保留,C 不是 victim。最终只删 A。
7. (a) **不能**:Never 让它在 PostFilter 里 not eligible;(b) **能**:它仍按 priority 排在队列前面(但和所有 Pod 一样受 backoff 影响,资源紧张时低优先级 Pod 可能先被调度);(c) **会**:更高优先级(30000 > 20000)的 Pod 仍可抢占它。**Never 只约束"自己不去抢别人"**。
8. 顺序:**PreFilter → Filter →(仅当没有可行节点时)PostFilter → PreScore → Score → NormalizeScore → Reserve → Permit → PreBind → Bind → PostBind**。**调度周期(串行)**:PreFilter、Filter、PostFilter、PreScore、Score、NormalizeScore、Reserve、Permit 的调用阶段;**绑定周期(可与下一个 Pod 的调度周期并发)**:WaitOnPermit(若 Permit=wait)、PreBind、Bind、PostBind。**PostFilter 只在 Filter 没有任何可行节点时调用**。QueueSort 在入队排序,不属于上面这一次调度周期的序列。
9. Filter:对每个节点按配置顺序调用过滤器;**只要有一个 Filter 插件判该节点不可行,该节点剩余的 Filter 插件就不会被调用**;不同节点可以并发评估。Score:每个 Score 插件对每个可行节点返回 **0–100** 的整数分;最终节点分 = **Σ(各插件归一化后的分数 × 该插件权重)**;最高分并列时**随机选一个**。
10. NormalizeScore 对**每个插件、每个调度周期调用一次**;它在 Score 之后、调度器计算最终节点排名之前调用,输入是同一插件的 Score 结果;用途是做归一化/缩放(比如把计数映射到 0–100),避免某个插件的分数量纲过大压过别的插件。它不改变 Filter,也不改变插件权重。
11. Permit 三种结果:**approve**(所有 Permit 插件都批准才进入绑定)、**deny**(任一拒绝,Pod 回队列并触发 Unreserve)、**wait**(带超时;绑定周期启动时阻塞等待批准,超时变 deny,Pod 回队列并触发 Unreserve)。Reserve 成功后任何后续阶段失败(Permit 拒绝/超时、PreBind 失败、Bind 失败)→ 调度器调用**所有 Reserve 插件**的 **Unreserve**,按 Reserve 调用顺序的**相反顺序**执行,清理预留状态/资源,并把"假设已占用"的 Pod 从缓存里忘掉,再回队列重试。
12. 前三步:(1) `kubectl get pod <pod> -n <ns> -o wide` 与 `kubectl describe pod <pod> -n <ns>` 看 STATUS/NOMINATED NODE/Events/Conditions;(2) 看 Pod 的要求(`-o yaml` 或 jsonpath:nodeSelector、affinity、tolerations、topologySpreadConstraints、priorityClassName、requests、hostPort);(3) 看节点供给(`kubectl get nodes --show-labels`、`kubectl describe node <node>` 看 Ready/unschedulable/taints/labels/Allocatable/Allocated,以及节点上的 Pod)。对应关系:`untolerated taint` → taint/toleration(NoSchedule/NoExecute 不容忍);`didn't match Pod's node affinity/selector` → nodeSelector/nodeAffinity;`didn't match pod affinity/anti-affinity rules` → required podAffinity/antiAffinity;`didn't match pod topology spread constraints` → TSC DoNotSchedule;`didn't have free ports for the requested pod ports` → NodePorts(hostPort)。

---

## 5. 今日自查清单

- [x] `notes/k8s/02-调度器/调度框架与扩展点.md`:5 问答完(用自己的话,不贴源码)。
- [x] `notes/k8s/02-调度器/调度器进阶对照表.md`:一页对照表 + 调度流程图 + Pending 排查三步;至少覆盖 §3.2 的全部机制。
- [x] `notes/k8s/02-调度器/调度器进阶自测.md`:12 题答案 + 自评得分(目标 ≥10/12)+ 错题回查记录。
- [ ] `code/suanfa/isAnagram.go`:4 组用例过,`gofmt -w .`、`go vet ./...` 无输出。
- [ ] `git add notes code` → commit → push;`git status --short` 干净。
- [x] `kubectl get ns sched-lab` NotFound;`kubectl get priorityclass` 没有 `lab-*`(今天没建集群对象,只是确认)。

---

## 6. 参考资料与核对依据

- 官方:[调度框架](https://kubernetes.io/zh-cn/docs/concepts/scheduling-eviction/scheduling-framework/)(调度/绑定周期、各扩展点)
- 官方:[Kubernetes 调度器](https://kubernetes.io/zh-cn/docs/concepts/scheduling-eviction/kube-scheduler/)(watch 未绑定 Pod、Filter/Score、同分随机)
- 官方:[调度器配置参考](https://kubernetes.io/zh-cn/docs/reference/scheduling/config/)(profiles、启停插件、权重;了解)
- KEP-624 Scheduling Framework:https://github.com/kubernetes/enhancements/blob/master/keps/sig-scheduling/624-scheduling-framework/README.md
- v1.29.0 源码(本速查核对依据):
  - [schedule_one.go](https://github.com/kubernetes/kubernetes/blob/v1.29.0/pkg/scheduler/schedule_one.go):调度周期内调用顺序(SchedulePod → Reserve → Permit)、绑定周期(WaitOnPermit → PreBind → bind → PostBind)、失败时 Unreserve、`selectHost` 同分随机。
  - [taint_toleration.go](https://github.com/kubernetes/kubernetes/blob/v1.29.0/pkg/scheduler/framework/plugins/tainttoleration/taint_toleration.go):NoSchedule/NoExecute 在 Filter,PreferNoSchedule 在 PreScore/Score/NormalizeScore。
  - 之前的速查(相对链接):
    - [K8s调度-污点容忍与节点亲和-速查.md](K8s调度-污点容忍与节点亲和-速查.md)
    - [K8s调度-Pod亲和反亲和-速查.md](K8s调度-Pod亲和反亲和-速查.md)
    - [K8s调度-拓扑分布约束-速查.md](K8s调度-拓扑分布约束-速查.md)
    - [K8s调度-优先级与抢占-速查.md](K8s调度-优先级与抢占-速查.md)
