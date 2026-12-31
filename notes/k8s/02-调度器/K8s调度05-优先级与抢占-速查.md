# K8s 调度:优先级与抢占(PriorityClass / priority / Preemption)

> 2026-12-30(周三)Day4 实验 06 的配套教程。先读 §0–§4 和 §6 的自检/预期表,再做实验。
> 官方原文:[Pod 优先级和抢占](https://kubernetes.io/zh-cn/docs/concepts/scheduling-eviction/pod-priority-preemption/) ·
> 实验设计按 **K8s v1.29 源码**核对过(§6.1 列了具体文件)。

---

## 0. 三句话先记住

1. **PriorityClass(集群级对象)给一个名字配一个整数值;Pod 写 `priorityClassName`,由 Priority 准入控制器解析成 `spec.priority`。值越大,优先级越高。**
2. **优先级不在 Filter(过滤)里,也不在 Score(打分)里。** 它管两件事:
   - 调度队列里**谁先被拿出来调度**(高优先级 pending Pod 排在前面);
   - 当 Filter 找不到节点之后,**PostFilter 的默认插件 `DefaultPreemption` 尝试抢占**:找一个节点,删掉一些**优先级严格低于自己**的 Pod 后能让高优先级 Pod 塞进去。
3. **`preemptionPolicy: Never` = 自己不去抢别人;但它仍然是高优先级,仍然可能被更高优先级的 Pod 抢。**

### 0.1 优先级/抢占在整个调度流程里的位置

| 阶段 | 干什么 | 优先级/抢占在这里吗? |
|---|---|---|
| 入队 | pending Pod 进调度队列 | **在**:队列按 `priority` 排序,高的先被调度器取 |
| PreFilter / Filter | 检查硬约束:nodeSelector、亲和、污点、资源请求、hostPort 端口…… | 不在:优先级再高也不能让 Filter 放行 |
| Score | 给通过 Filter 的节点打分,选最优 | 不在:优先级不参与"给节点加多少分" |
| **PostFilter** | Filter 失败后的补救 | **在**:`DefaultPreemption` 在这里做抢占 |
| Bind | 绑定到节点 | 不在 |

> 所以周五收口时问"它在过滤还是打分阶段起作用",优先级/抢占的正确回答是:**都不是;它是"入队排序 + Filter 失败后的 PostFilter 抢占"**。这一点和污点/亲和/拓扑分布(都在 Filter 或 Score)不一样。

另外:优先级还会被 **kubelet 节点压力驱逐**用来排序(disk/memory pressure 时,先驱逐低优先级 Pod);这不是调度器抢占,不在今天的实验范围,记住"priority 不只有调度器一个消费者"即可。

---

## 1. PriorityClass(先搞清楚它是什么)

- **集群级对象,不属于任何 namespace**;查它不用 `-n`,删它也不用 `-n`:`kubectl get priorityclass`。
- `apiVersion: scheduling.k8s.io/v1`,`kind: PriorityClass`。
- 必填 **`value`**:任何 32 位整数,范围 **-2147483648 ~ 1000000000(10 亿),含两端**。值越大约重要(负数也比 0 更"低")。大于 10 亿的数值留给系统内置类。
- 可选:
  - `globalDefault`:为 `true` 时,没有写 `priorityClassName` 的 Pod 用它。系统里只能有一个 `globalDefault: true`。不设置时,未指定 `priorityClassName` 的 Pod 优先级为 **0**。
  - `description`:任意说明字符串。
  - `preemptionPolicy`:`PreemptLowerPriority`(默认)或 `Never`,见 §4。
- PriorityClass 名字必须是合法 DNS 子域名,且**不能以 `system-` 开头**(保留给系统)。
- 内置两个(系统关键组件在用;不要删、不要改):
  - `system-cluster-critical`:value **2000000000**
  - `system-node-critical`:value **2000001000**
  这两个就是 kubeadm 集群里 kube-system 关键组件(如 apiserver、etcd、kube-proxy 等)在用的,所以**不要把高优先级实验 Pod 设成这两类**;我们的 `lab-top` 30000 远小于它们,抢不动系统组件。
- **Pod 侧**:只在 `spec.priorityClassName` 写类名。`spec.priority` **不是让你手填的**——Priority 准入控制器按 `priorityClassName` 查到 PriorityClass,把整数值写进 `spec.priority`。类名不存在的话 Pod 会被**拒绝创建**。
- 删除 PriorityClass 之后:已经存在的 Pod 保持不变;但不能再用这个名字创建新 Pod。

### 1.1 今天用的 4 个类

| 类名 | value | preemptionPolicy | 用途 |
|---|---|---|---|
| `lab-low` | 1000 | 默认(PreemptLowerPriority) | A 的占位 Pod;也是 B 的 victim、C 的占位 |
| `lab-high` | 10000 | 默认 | B 的抢占者 |
| `lab-nopreempt` | 20000 | **Never** | C 的非抢占者(D 里用它当被抢的占位) |
| `lab-top` | 30000 | 默认 | D 的抢占者 |

> 所有 `lab-*` 的 value 都远小于内置系统类(20 亿),所以实验不会影响 kube-system。

---

## 2. Pod 优先级对调度顺序的影响

- 开启优先级后,调度器按优先级给 pending Pod 排先后:高优先级的 pending Pod 排在低优先级之前。
- 满足调度条件时,高优先级 Pod 可能比低优先级 Pod 更早调度。
- 如果高优先级 Pod 也调不上(比如硬约束不满足),调度器会继续尝试低优先级 Pod,不会把队列卡死。
- 这只决定"先试谁",**不保证**高优先级一定能调上。

---

## 3. 抢占(Preemption)完整链路

当高优先级 Pod P 进入调度周期、**没有任何节点通过 Filter** 时:

1. 调度框架在 **PostFilter** 扩展点调用默认插件 `DefaultPreemption`(v1.29 默认配置就有,默认开启)。
2. 调度器对候选节点做 **dry-run 模拟**:先把该节点上**所有优先级严格低于 P** 的 Pod 假设移除,再重跑 Filter。
   - 如果全删了低优先级 Pod 后 P 还是过不了 Filter(比如 P 需要的资源仍然不够、或 P 与某个被删的 Pod 有 required podAffinity),这个节点就不是抢占候选。
3. 若节点可行,再尽量**少删**:把刚才移除的 Pod 按优先级从高到低逐个"放回"(reprieve),放回后仍不影响 P 通过 Filter 的就不杀;只有放回会让 P 失败的才成为 **victim**。
4. 在多个候选节点中选一个(优先级:PDB 违反更少 → 受害者中最高优先级更低 → 受害者优先级总和更小 → 受害者数量更少 → 最早开始时间更晚 …;你只有一个可调度节点,所以这里没有选择困难)。
5. 给 P 设置 **`status.nominatedNodeName` = 选中的节点**,然后删除 victim Pod(按 victim 自己的 `terminationGracePeriodSeconds` 优雅终止;默认 30 秒,到期不退就强杀)。
6. victim 还在 Terminating 时,P 仍是 **Pending**;等 victim 真正删除,P 的下一次调度才 Bind 成功,变成 Running。
7. `nominatedNodeName` 只是"提名",**不等于**最终 `spec.nodeName`:等待期间如果别的节点空出来了、或者来了一个更高优先级的 Pod,结果都可能变。

### 3.1 几个关键数字与硬规则

- **优先级必须严格高于 victim**:P 的 priority > victim 的 priority 才会被抢占;相等或更低不能抢。
- **触发前提是"Filter 失败且删低优先级 Pod 后可行"**。如果节点本来就放得下 P(没有端口/资源冲突),高优先级 Pod 只是正常调度,不会去踢人。
- **victim 默认体面终止期 30 秒**(`terminationGracePeriodSeconds` 默认值);实验为了让 victim 多停留一会好观察,故意设 30 且容器忽略 SIGTERM。
- 被抢占的 victim 会收到事件 **`Preempted`**(`Preempted by pod <UID> on node <节点>`);集群若启用了 PodDisruptionConditions(1.29 默认开启),victim 还会被加上 `DisruptionTarget=True, reason=PreemptionByScheduler` 条件。

### 3.2 抢占的限制(容易考/容易误解)

| 限制 | 含义 |
|---|---|
| 体面终止 | victim 不是瞬间消失;默认最多等 30 秒。想快,可把 victim 的 `terminationGracePeriodSeconds` 设 0 或小值 |
| PDB(最好会) | 抢占会**尽量**尊重 PodDisruptionBudget,但只是 **best-effort**:找不到不违反 PDB 的受害者时,仍然会抢占并违反 PDB |
| 与低优先级 Pod 的 podAffinity | 如果 P 对节点上某个低优先级 Pod 有 required podAffinity,删掉那个 Pod 后 P 更不可能满足亲和 → 这个节点不会被选为抢占候选(官方建议:只对同等或更高优先级的 Pod 设亲和) |
| 跨节点抢占 | **不做**。抢占只删除候选节点本机的低优先级 Pod;不能为了在 node01 上调度而去删 node02 的 Pod |
| QoS | 调度器的抢占选择**不考虑 QoS**;priority 和 QoS 是两个正交维度 |

---

## 4. preemptionPolicy:Never

- 默认值是 `PreemptLowerPriority`:允许该类 Pod 抢占更低优先级的 Pod。
- 设 `preemptionPolicy: Never` 后,该类 Pod:
  - **仍按优先级排在队列前面**,仍可能比低优先级 Pod 更早调度;
  - **不能抢占别人**:PostFilter 里会直接判定 `not eligible due to preemptionPolicy=Never`;
  - **仍可被更高优先级的 Pod 抢占**(Never 不是"免死金牌");
  - 资源没自然空出来时**留在队列里等**;和别的 Pod 一样受调度器回退(backoff)影响,重试频率会变低。
- 官方用例:数据科学任务——希望排得靠前,但不想因为抢占而打断别人已经在跑的工作。

---

## 5. 和 QoS 的关系

- 优先级(priority)和 QoS 类(BestEffort / Burstable / Guaranteed)是**正交**的;没有默认规则要求某个 QoS 必须配某个优先级。
- 调度器的抢占逻辑选 victim 时不看 QoS,只看 priority(以及 PDB、优先级排序等)。
- kubelet 的节点压力驱逐会参考 priority,但还先看"用量是否超过 requests"等因素;不要把它和调度器抢占混为一谈。

---

## 6. 实验 06:优先级与抢占(设计自检过的版本)

> 目标:亲手看到 **优先级解析 → 高优先级 Pod 触发抢占 → victim 进入 Terminating → 抢占者 Pending(nominatedNodeName) → victim 删除后抢占者 Running**,以及 `Never` 的"不抢别人但仍会被抢"。

### 6.1 设计:为什么用 hostPort,结果为什么是确定的

**用 `hostPort` 制造"同节点装不下"**,不依赖 CPU/内存容量猜测:

- Pod 的 `hostPort` 是调度器 **`NodePorts` 过滤插件**的检查项:同一节点上已调度 Pod 已占用的 hostPort,新 Pod 再来同端口 → Filter 返回 `node(s) didn't have free ports for the requested pod ports`。
- 抢占 dry-run 时,调度器对节点 `NodeInfo` 做快照,并删除低优先级 Pod 的 `NodeInfo`;v1.29 的 `NodeInfo.RemovePod` 会调用 `updateUsedPorts` 释放该 Pod 的 hostPort,然后重跑 Filter → 端口腾出,抢占可行 → 这个 Pod 成为 victim。
- **为什么不用 CPU/内存**:各节点 Allocatable、已分配 requests 不一样,写死 requests 可能导致"要么放得下(不触发抢占)要么即使全删也放不下(抢占也失败)";hostPort 只和"谁声明了同一个端口"有关,可控。
- 源码核对(v1.29.0):
  - `pkg/scheduler/framework/plugins/nodeports/node_ports.go`:NodePorts Filter 检查 `nodeInfo.UsedPorts` 冲突,错误文案 `node(s) didn't have free ports for the requested pod ports`。
  - `pkg/scheduler/framework/types.go`:NodeInfo.RemovePod → `n.update(pod, -1)` → `updateUsedPorts(pod, false)` 释放端口;Snapshot 深拷贝 UsedPorts。
  - `pkg/scheduler/framework/plugins/defaultpreemption/default_preemption.go`:SelectVictimsOnNode 先移除所有**严格更低**优先级 Pod → 重跑 Filter → 再把刚才移除的 Pod 逐个 reprieve(能放回就放回),最终那些"放回后会让 P 调度失败"的才成为 victim;PodEligibleToPreemptOthers 遇到 `preemptionPolicy=Never` 直接返回 not eligible。

**几点重要提醒(易错):**
- 所有 Pod 都 `nodeSelector` 钉在 **`k8s-node01`**,用同一个 **`hostPort: 28080`**;所以只有 node01 是候选,node02 被 nodeSelector 排除,master 带 control-plane 污点(我们的 Pod 没有 toleration)→ 不参与。
- 我们的 Pod 故意设置 **`terminationGracePeriodSeconds: 30`** 且容器 `command: ["sh","-c","trap '' TERM; sleep 3600"]`(忽略 SIGTERM),这样 victim 被抢占后会保持 Terminating 约 30 秒,你有足够时间看到 `NOMINATED NODE`、`Terminating` 和 `Preempted` 事件;30 秒后 kubelet 才 SIGKILL,抢占者随后 Running。**不要为了快把它改成 0**,否则中间状态一闪而过看不到。
- 调度器只看 Pod spec 里**声明**的 hostPort,不检查宿主机上是否有普通进程在监听 28080;kubelet 负责真正起容器。我们的实验 Pod 只需要"声明占用端口",不访问它,所以没问题。

### 6.2 实验前的状态自检(全满足再开始)

- [ ] 三台节点 Ready;YAML 用的节点名是 `k8s-node01`(若 `kubectl get nodes` 显示别的名字,把 YAML 里 `nodeSelector` 的值换成实际名字)。
- [ ] `kubectl get ns sched-lab` → **NotFound**(12/29 的命名空间已清理);若不是,先 `kubectl delete namespace sched-lab`,等它彻底消失。
- [ ] 然后 `kubectl create namespace sched-lab`,确认里面没有 Pod。
- [ ] `kubectl get priorityclass` 里没有 `lab-low/lab-high/lab-nopreempt/lab-top` 这四个名字的残留(如果上次做到一半,先 `kubectl delete priorityclass lab-low lab-high lab-nopreempt lab-top --ignore-not-found`;系统自带的 `system-*` 和别的自定义 class 不用管,只要不重名)。
- [ ] `kubectl get pods -A -o yaml | grep "hostPort: 28080"` **没有输出**(说明全集群没有 Pod 声明占用 28080)。如果被占了:把下面**所有** YAML 里的 `28080` 统一换成一个没人声明的端口(例如 28081),不要只改一个文件。
- [ ] 集群 kube-scheduler 在跑:`kubectl get pods -n kube-system | grep scheduler` 能看到且 Running。

### 6.3 要创建的对象

PriorityClass 文件 `/tmp/sched-priorityclass.yaml`(4 个文档,集群级,没有 namespace 字段):

```yaml
apiVersion: scheduling.k8s.io/v1
kind: PriorityClass
metadata:
  name: lab-low
value: 1000
globalDefault: false
description: "sched-lab low priority"
---
apiVersion: scheduling.k8s.io/v1
kind: PriorityClass
metadata:
  name: lab-high
value: 10000
globalDefault: false
description: "sched-lab high priority (preempts lower)"
---
apiVersion: scheduling.k8s.io/v1
kind: PriorityClass
metadata:
  name: lab-nopreempt
value: 20000
globalDefault: false
preemptionPolicy: Never
description: "sched-lab high priority but non-preempting"
---
apiVersion: scheduling.k8s.io/v1
kind: PriorityClass
metadata:
  name: lab-top
value: 30000
globalDefault: false
description: "sched-lab top priority (preempts lower)"
```

Pod 模板——先写 `/tmp/sched-prio-low-1.yaml`:

```yaml
apiVersion: v1
kind: Pod
metadata:
  name: low-1
  namespace: sched-lab
  labels:
    app: prio-lab
spec:
  priorityClassName: lab-low
  nodeSelector:
    kubernetes.io/hostname: k8s-node01
  terminationGracePeriodSeconds: 30
  containers:
    - name: app
      image: nginx:alpine
      command: ["sh", "-c", "trap '' TERM; sleep 3600"]
      ports:
        - containerPort: 80
          hostPort: 28080
```

**其余 5 个 Pod 用同一份模板复制,只改两个字段**(`metadata.name` 和 `spec.priorityClassName`),其它全部保持一致:

| 另存为文件 | `metadata.name` | `spec.priorityClassName` | 角色 |
|---|---|---|---|
| `/tmp/sched-prio-high-1.yaml` | `high-1` | `lab-high` | 06-B 抢占者 |
| `/tmp/sched-prio-low-2.yaml` | `low-2` | `lab-low` | 06-C 占位 |
| `/tmp/sched-prio-nopreempt-1.yaml` | `nopreempt-1` | `lab-nopreempt` | 06-C 非抢占者 |
| `/tmp/sched-prio-holder-nopreempt.yaml` | `holder-nopreempt` | `lab-nopreempt` | 06-D 占位(被 top-1 抢) |
| `/tmp/sched-prio-top-1.yaml` | `top-1` | `lab-top` | 06-D 抢占者 |

> 所有 Pod 都忽略 TERM 30 秒;所以 victim 被抢占后 Terminating 会持续约 30 秒,抢占者(high-1/top-1)后面手动 `kubectl delete` 时也会等约 30 秒删完,属正常。所有 Pod 的 label `app: prio-lab` 只是方便 `-l` 过滤,本实验没有任何亲和/选择器依赖它。

### 6.4 预期结果总表(先看懂再动手)

| 步骤 | 动作 | 动作前 node01 的 28080 | 预期结果 | 原因 |
|---|---|---|---|---|
| 06-A | 创建 low-1 | 空 | **Running on k8s-node01**;`priorityClassName=lab-low`,`spec.priority=1000` | 正常调度,没有冲突 |
| 06-B | 创建 high-1 | low-1 Running 占着 28080 | ① high-1 先 **Pending**,`NOMINATED NODE=k8s-node01`,`low-1 Terminating` ② 约 30s 后 low-1 被删除 ③ high-1 **Running on k8s-node01**,priority=10000 | Filter:端口冲突 → PostFilter 选中 node01 → 删低优先级 low-1 后端口可释放 → victim 体面终止 30s → 删除 → high-1 绑定 |
| 06-C | 删 high-1,起 low-2(Running 占 28080),再起 nopreempt-1 | low-2 Running 占着 28080 | nopreempt-1 **一直 Pending**、无 NODE;low-2 仍 Running 不被删;nopreempt-1 `spec.priority=20000`、`preemptionPolicy=Never` | 20000 > 1000,但它自己不抢占(`Never`)→ 等资源自然空出;不会被调度,也不会踢 low-2 |
| 06-D | 删除 nopreempt-1 和 low-2;起 holder-nopreempt(Running 占 28080);再起 top-1 | holder-nopreempt Running 占着 28080 | ① top-1 先 **Pending**,nominated node01;holder **Terminating** ② 约 30s 后 holder 被删 ③ top-1 **Running on k8s-node01**,priority=30000 | top-1 的 30000 > holder 的 20000;`Never` 只阻止 holder 去抢别人,不阻止它被更高优先级 Pod 抢 |

### 6.5 分步命令

**开始前**(每次新开终端先确认 namespace 空了、类没建过):

```bash
kubectl apply -f /tmp/sched-priorityclass.yaml
kubectl get priorityclass                       # 应出现 4 个 lab-* + 系统 2 个
kubectl get ns sched-lab                        # 应已存在(前面自检时创建)
```

#### 06-A:低优先级占位(应 Running)

```bash
kubectl apply -f /tmp/sched-prio-low-1.yaml
kubectl wait --for=condition=Ready pod/low-1 -n sched-lab --timeout=90s
kubectl get pod low-1 -n sched-lab -o wide
kubectl get pod low-1 -n sched-lab -o jsonpath='{.spec.priorityClassName}{" -> "}{.spec.priority}{"\n"}'
```

**看什么、记什么**:`STATUS=Running`,`NODE=k8s-node01`;第二行输出 **`lab-low -> 1000`**。截图/抄下 `get pod -o wide`。若不 Running:看 `kubectl describe pod low-1 -n sched-lab | tail -25`(常见:节点名写错、镜像拉取失败、namespace 不存在;不要急着改节点)。

#### 06-B:高优先级抢占(先 Pending + nominated,再 Running)

```bash
kubectl apply -f /tmp/sched-prio-high-1.yaml
sleep 2
kubectl get pods -n sched-lab -o wide
kubectl get pod high-1 -n sched-lab -o jsonpath='{.status.nominatedNodeName}{"\n"}'
kubectl describe pod low-1 -n sched-lab | tail -25
kubectl describe pod high-1 -n sched-lab | tail -25
kubectl get events -n sched-lab --sort-by=.lastTimestamp | tail -20
```

**此时应看到**(在 30 秒窗口内):
- `high-1`:STATUS **Pending**,NOMINATED NODE **k8s-node01**;`jsonpath` 输出 `k8s-node01`。
- `low-1`:STATUS **Terminating**(不是直接消失,因为容器忽略 TERM,要等 30s 体面终止期结束被强杀)。
- `describe low-1` 末尾 Events 应出现 **`Preempted`**:`Preempted by pod <一串UID> on node k8s-node01`(原文照抄;UID 无所谓)。
- `describe high-1` 的 Events 会写没有可用节点(含 `didn't have free ports for the requested pod ports` 之类)以及和抢占/提名有关的说明;以你实际输出为准,不要求逐字一致。

然后等它完成,看最终状态:

```bash
kubectl wait --for=condition=Ready pod/high-1 -n sched-lab --timeout=120s
kubectl get pods -n sched-lab -o wide      # 应只剩 high-1 Running;low-1 已消失
kubectl get pod high-1 -n sched-lab -o jsonpath='{.spec.priority}{"\n"}'
```

**预期最终**:`low-1` 已消失;`high-1` **Running on k8s-node01**;priority 输出 **`10000`**。→ 结论:高优先级(10000)严格高于低优先级(1000),Filter 端口冲突后,抢占把 low-1 从 node01 删掉,腾出端口后 high-1 才被绑定。**nominatedNodeName 是提名,不是绑定**;本实验里最终正好落在同一节点。

> 如果 `kubectl describe low-1` 时 Pod 已经没了(超过 30s),用 `kubectl get events -n sched-lab --sort-by=.lastTimestamp | grep -i preempt` 或 `... | tail -30` 仍能看到刚才的 `Preempted` 事件(事件保留约 1 小时)。重新来一遍时先把 high-1、low-1 都删掉并等干净,再 apply low-1、high-1。

#### 06-C:`preemptionPolicy: Never` —— 优先级更高但不去抢

```bash
# 1) 删掉 B 的抢占者(它忽略 TERM,kubectl delete 会等约 30 秒直到删完)
kubectl delete pod high-1 -n sched-lab
kubectl get pods -n sched-lab        # 期望 No resources found

# 2) 起 low-2 占住 node01:28080(复制 low-1 的 YAML,只改 name: low-2)
kubectl apply -f /tmp/sched-prio-low-2.yaml
kubectl wait --for=condition=Ready pod/low-2 -n sched-lab --timeout=90s
kubectl get pod low-2 -n sched-lab -o wide                 # 应 Running k8s-node01

# 3) 起 nopreempt-1(复制 low-1 的 YAML,改 name: nopreempt-1、priorityClassName: lab-nopreempt)
kubectl apply -f /tmp/sched-prio-nopreempt-1.yaml
sleep 5
kubectl get pods -n sched-lab -o wide
kubectl get pod nopreempt-1 -n sched-lab -o jsonpath='{.spec.priority}{" "}{.spec.preemptionPolicy}{"\n"}'
kubectl describe pod nopreempt-1 -n sched-lab | tail -25
sleep 15
kubectl get pods -n sched-lab -o wide
```

**预期**:
- `nopreempt-1`:**Pending**,NOMINATED NODE 为空(它连提名都没有,因为不能抢占)。
- `jsonpath` 输出 **`20000 Never`**。
- `low-2`:**一直 Running**(没被删);15 秒后再看仍然如此。
- `describe nopreempt-1` Events:类似 `0/3 nodes are available: ... didn't have free ports for the requested pod ports ... didn't match Pod's node affinity/selector ... preemption: 0/3 nodes are available: ... not eligible due to preemptionPolicy=Never ...`(原文照抄;节点原因的计数可能因为 master 的 control-plane taint 多一条,以实际为准;关键是 Pending 且 low-2 没被删)。
- 结论:20000 > 1000,但 `Never` 让它**不抢占**别人;它只是在队列里等,资源不空出来就一直是 Pending。

#### 06-D:`Never` 的 Pod 仍会被更高优先级抢

```bash
# 1) 清掉 C 的两个 Pod(pending 的立刻删;low-2 忽略 TERM,delete 会等约 30 秒)
kubectl delete pod nopreempt-1 -n sched-lab --ignore-not-found
kubectl delete pod low-2 -n sched-lab
kubectl get pods -n sched-lab        # 期望 No resources found

# 2) 起 holder-nopreempt 占 node01:28080(复制 low-1 的 YAML,改 name: holder-nopreempt、priorityClassName: lab-nopreempt)
kubectl apply -f /tmp/sched-prio-holder-nopreempt.yaml
kubectl wait --for=condition=Ready pod/holder-nopreempt -n sched-lab --timeout=90s
kubectl get pod holder-nopreempt -n sched-lab -o wide
kubectl get pod holder-nopreempt -n sched-lab -o jsonpath='{.spec.priority}{"\n"}'    # 应 20000

# 3) 起 top-1(复制 low-1 的 YAML,改 name: top-1、priorityClassName: lab-top)
kubectl apply -f /tmp/sched-prio-top-1.yaml
sleep 2
kubectl get pods -n sched-lab -o wide
kubectl get pod top-1 -n sched-lab -o jsonpath='{.spec.priority}{" "}{.status.nominatedNodeName}{"\n"}'
kubectl describe pod top-1 -n sched-lab | tail -25
kubectl get events -n sched-lab --sort-by=.lastTimestamp | tail -20
```

**此时应看到**:`top-1` Pending + NOMINATED NODE k8s-node01;`holder-nopreempt` Terminating;`describe`/Events 里 holder 有 `Preempted by pod ... on node k8s-node01`。然后:

```bash
kubectl wait --for=condition=Ready pod/top-1 -n sched-lab --timeout=120s
kubectl get pods -n sched-lab -o wide      # 应只剩 top-1 Running;holder 已消失
```

**预期最终**:holder 已删;`top-1` **Running on k8s-node01**;top-1 的 priority 是 **30000**。→ 结论:`preemptionPolicy: Never` 只约束"自己不去抢别人";holder(20000,Never)仍然被 30000 的 top-1 抢掉了。**Never ≠ 不会被抢。**

### 6.6 记录(写到 `notes/k8s/02-调度器/实验06-优先级与抢占.md`)

至少包含:
1. 4 个 PriorityClass 的 YAML(或一张表:name/value/preemptionPolicy)。
2. Pod 模板 + 6 个 Pod 的 name/class 对照表(不用把 6 份相同的 YAML 全贴一遍,注明"其余同模板"即可)。
3. 每一步的**真实输出**:`kubectl get pods -n sched-lab -o wide`(过渡态和最终态),`nopreempt-1` 的 `priority/preemptionPolicy` 输出,以及 `Preempted` 事件原文。
4. 一张结论表:

| 步骤 | 你看到了什么 | 为什么(用自己的话) |
|---|---|---|
| 06-A | low-1 Running on node01,spec.priority=1000 | ... |
| 06-B | high-1 Pending(nominated node01)+ low-1 Terminating → 约 30s 后 high-1 Running、low-1 被删 | ... |
| 06-C | nopreempt-1 Pending,low-2 仍 Running;priority=20000、preemptionPolicy=Never | ... |
| 06-D | top-1 Pending(nominated node01)+ holder Terminating → 约 30s 后 top-1 Running、holder 被删 | ... |

### 6.7 清理(必须做)

```bash
kubectl delete namespace sched-lab        # 会等 Pod 的 30s 体面期结束再删完
kubectl get ns sched-lab                 # 期望 Error ... NotFound
kubectl delete priorityclass lab-low lab-high lab-nopreempt lab-top --ignore-not-found
kubectl get priorityclass                # 应只剩系统内置(system-cluster-critical / system-node-critical),不再有 lab-*
```

> 删 namespace 会带走 6 个 Pod;**不会**带走 PriorityClass(集群级);所以最后一定要单独删 4 个 `lab-*`,并 `kubectl get priorityclass` 确认。

### 6.8 结果和预期不一样时

第一批排查命令(先别改节点、别改别人的 Pod、别继续下一步):

```bash
kubectl get nodes -o wide
kubectl get pods -n sched-lab -o wide
kubectl get pods -n sched-lab \
  -o jsonpath='{range .items[*]}{.metadata.name}{" class="}{.spec.priorityClassName}{" prio="}{.spec.priority}{" preempt="}{.spec.preemptionPolicy}{" node="}{.spec.nodeName}{" nominated="}{.status.nominatedNodeName}{" phase="}{.status.phase}{"\n"}{end}'
kubectl describe pod <出问题的Pod> -n sched-lab | tail -30
kubectl get events -n sched-lab --sort-by=.lastTimestamp | tail -25
kubectl get priorityclass
```

| 现象 | 先查什么 | 可能原因 / 处理 |
|---|---|---|
| low-1 一直 Pending / 不 Running | `describe pod low-1` 的 Events;`kubectl get nodes`;`kubectl get pods -A -o yaml \| grep "hostPort: 28080"` | 节点名不是 `k8s-node01`(改 nodeSelector);28080 已被别的 Pod 声明(统一换端口);镜像拉取失败;node01 NotReady。集群级排查先发我再改 |
| high-1 一直 Pending(低优先级 Pod 删掉超过 60 秒后仍不 Running) | `describe pod high-1` Events;`kubectl get pod low-1` 还在不在;`kubectl get pods -n kube-system \| grep scheduler` | 可能 victim 还没删完(它在 30s 体面期内)、scheduler 不健康、或 ns 里还有别的 Pod 占 28080;收集输出发我 |
| high-1 没经过 Pending 直接 Running | `get pod high-1 -o wide` 看落到哪个节点;`get pod low-1` 看是否已被删 | 若 low-1 先没了 → 重新按顺序做;若 high-1 落在 node02 → nodeSelector 没写对/被改了,node01 端口并不冲突的话是正常调度而非抢占 |
| 06-C 的 nopreempt-1 变成 Running | `get pod low-2 -o wide`、`get pod nopreempt-1 -o jsonpath='{.spec.preemptionPolicy}'` | low-2 没占到 node01:28080(名字/类/端口写错)或 nopreempt-1 没写对 `priorityClassName: lab-nopreempt`;它不是"能抢占" |
| 06-D 的 top-1 抢不动 holder | 两 Pod 的 priority/preemptionPolicy、node/port、Events | holder 必须 Running 占着 node01:28080;top-1 必须 30000 且默认 preemptionPolicy;确认待删的 C 的 Pod 都已离开 |
| 容器一直 Terminating 超过 30 秒 | `describe pod`、节点状态 | 最终会被 SIGKILL;超过 1 分钟仍卡住把输出发我(也许是节点/Kubelet 问题,不要自己 `reset` 集群) |

**不要做的事**:不要为了"让它成功"去改节点 taint/label,cordon,drain;不要删 kube-system 的 Pod;不要在 namespace 里留别的旧实验 Pod(它们会干扰端口计数)。

---

## 7. 今天的观察点对一张表(做完自检)

| 观察点 | 应该看到 | 说明 |
|---|---|---|
| PriorityClass 是集群级 | `kubectl get priorityclass` 不用 `-n` 也有 4 个 lab-* | 无 namespace 字段 |
| Pod 的 `priority` 从哪来 | 只写了 `priorityClassName`,但 `spec.priority` 有值(1000/10000/20000/30000) | Priority 准入控制器解析 |
| 优先级大的一定先? | high-1 在 low-1 占满端口后 Pending,抢了 low-1 才上 | 优先级不绕过硬约束;抢占是 Filter 失败后的 PostFilter |
| 抢占的中间态 | high-1 Pending + `NOMINATED NODE=k8s-node01`;low-1 Terminating;Events `Preempted` | victim 有体面终止期,默认 30s |
| 抢占最终态 | victim 被删 → high-1 Running | 资源腾出来后 P 才能 Bind |
| Never 自己抢不抢 | 06-C:nopreempt-1 Pending,low-2 不动 | `preemptionPolicy: Never` |
| Never 会不会被别人抢 | 06-D:holder(Never)被 top-1 抢 | Never 只约束"自己去抢别人" |
| 清理 | `kubectl get ns sched-lab` NotFound;`kubectl get priorityclass` 无 `lab-*` | PriorityClass 要单独删 |

---

## 8. 参考资料

- Kubernetes 官方文档:[Pod 优先级和抢占](https://kubernetes.io/zh-cn/docs/concepts/scheduling-eviction/pod-priority-preemption/)
- Kubernetes 官方文档:[Pod 拓扑分布约束](https://kubernetes.io/zh-cn/docs/concepts/scheduling-eviction/topology-spread-constraints/)(昨天内容,可对照)
- v1.29.0 源码(本速查核对依据):
  - [nodeports Filter](https://github.com/kubernetes/kubernetes/blob/v1.29.0/pkg/scheduler/framework/plugins/nodeports/node_ports.go)
  - [DefaultPreemption.SelectVictimsOnNode / PodEligibleToPreemptOthers](https://github.com/kubernetes/kubernetes/blob/v1.29.0/pkg/scheduler/framework/plugins/defaultpreemption/default_preemption.go)
  - [NodeInfo.RemovePod / updateUsedPorts](https://github.com/kubernetes/kubernetes/blob/v1.29.0/pkg/scheduler/framework/types.go)
