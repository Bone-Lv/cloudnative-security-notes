# K8s 调度实验 02–03 速查:污点/容忍 + 节点亲和性

> 用在哪:2026-12-25(阶段 1 前置 Day1)。先读这份,再做 [今日.md](../今日.md) 里的实验 02/03。
> 前置:你已经做过 nodeSelector(实验 01),知道"调度 = 过滤 → 打分 → 绑定",scheduler 只选出节点并写 `spec.nodeName`,真正拉起容器的是 kubelet。

## 0. 今天要分清的两类机制

| 机制 | 写在哪 | 作用 | 硬/软 |
|---|---|---|---|
| nodeSelector | Pod `spec.nodeSelector` | 节点 label 等于某值才可调度 | 硬 |
| nodeAffinity | Pod `spec.affinity.nodeAffinity` | 用表达式挑节点:required 硬、preferred 软 | 硬 + 软 |
| taint / toleration | 节点 `spec.taints` / Pod `spec.tolerations` | 节点"排斥"Pod;Pod 用 toleration 表示"我能接受" | 分 3 种 effect |

一句话:**nodeSelector / nodeAffinity 是 Pod 挑节点;taint 是节点拒绝 Pod;toleration 是 Pod 申请被拒绝的豁免。** 两个方向,别混。

---

## 1. 污点(Taint)与容忍(Toleration)

### 1.1 taint 长什么样

```text
$ kubectl describe node <node> | grep -i taint
Taints: node-role.kubernetes.io/control-plane:NoSchedule
```

一条 taint = `key=value:Effect`,例如 `dedicated=taint-lab:NoSchedule`。

- `key`、`value`:你起的名字 / 值(也可以只有 key,没有 value,如 `dedicated:NoSchedule`)。
- `Effect`:三选一 —— `NoSchedule` / `PreferNoSchedule` / `NoExecute`。

把 taint 想成节点门口的一块告示牌:**"除非你持有对应的 toleration,否则……"**

| Effect | 对新来调度的 Pod | 对已经在这个节点上跑的 Pod |
|---|---|---|
| `NoSchedule` | 没有匹配 toleration → 不调度到这个节点 | 不驱逐,继续跑 |
| `PreferNoSchedule` | 尽量不调度;但没别的地方去时**可能仍调度过来**(软) | 不驱逐 |
| `NoExecute` | 没有匹配 toleration → 不调度到这个节点 | **驱逐**:没有匹配 toleration 的已运行 Pod 会被赶走;`tolerationSeconds` 可让它在宽限一段时间后再被驱逐 |

> kubeadm 集群的 control-plane 节点默认带 `node-role.kubernetes.io/control-plane:NoSchedule` —— 所以普通 Pod 不会跑到控制面,你前面 `kubectl describe node` 能直接看到。今天不要动它。

### 1.2 加 / 看 / 删 taint

```bash
# 加:key=value:Effect(等号两边不要空格)
kubectl taint nodes <WORKER1> dedicated=taint-lab:NoSchedule

# 看
kubectl describe node <WORKER1> | grep -i taint
kubectl get node <WORKER1> -o jsonpath='{.spec.taints}{"\n"}'

# 删:在同一个 key=value:Effect 末尾加一个减号 "-"(不是改值,是移除)
kubectl taint nodes <WORKER1> dedicated=taint-lab:NoSchedule-

# 如果 key 已存在、要改 effect/value,加 --overwrite
```

**命令记法:末尾的 `-` = 删除这条 taint。** 删错了 / 漏删会让后面 Pod 莫名 Pending,做完实验务必核对 `describe node` 里 `dedicated=taint-lab` 已消失。

### 1.3 Pod 的 toleration 怎么写

```yaml
spec:
  tolerations:
    - key: dedicated
      operator: Equal
      value: taint-lab
      effect: NoSchedule
```

一条 toleration 要和 taint **匹配**才算"我接受":

| 字段 | 规则 |
|---|---|
| `key` | 必须和 taint 的 key 一样 |
| `operator` | `Equal`(默认,要与 value 相等)或 `Exists`(key 在就行,value 留空) |
| `value` | `Equal` 时必须等于 taint 的 value;`Exists` 时不要填 |
| `effect` | 要等于 taint 的 effect;不写 effect = 匹配所有 effect |

几个容易踩的点:

- toleration **不是"吸引"**,只是"不拒绝"。Pod 想指定去哪个节点,仍然要靠 nodeSelector / nodeAffinity。**实验 02 里我们会用 nodeSelector 把它钉在被污点的 worker 上**,否则它可能被调度到另一台 worker,你就看不到"没容忍 → Pending"。
- toleration 的 effect 写错也算不匹配:taint 是 `NoSchedule`,toleration 只写了 `NoExecute` → 照样 `untolerated taint`。
- `operator: Exists` 且不写 key = 容忍一切(别在实验里用,等于没练)。
- 已经运行在节点上的 Pod,`NoSchedule` 不会把它赶走;`NoExecute` 才会驱逐。

### 1.4 怎么判断"卡在调度"还是"镜像 / 启动"

`kubectl get pod -n sched-lab -o wide`:

- 无容忍的 Pod:**`STATUS=Pending`,`NODE=<none>`**;`kubectl describe pod ...` 最下面 Events 有 `FailedScheduling` → `... untolerated taint {dedicated: taint-lab}`。**记下原文**。
- 容忍写对后:即使镜像没拉下来,只要 `NODE` 已经有值(STATUS 可能 `ContainerCreating` / `ImagePullBackOff`),就说明**调度成功**了 —— 调度和启动是两回事。
- 如果加了对的 toleration 还是 Pending,先看 `describe pod` 的 Events,再看 `describe node` 的 taints 是否真是你写的那条(key / value / effect 三者逐字对比)。

---

## 2. 节点亲和性(Node Affinity)

### 2.1 和 nodeSelector 比,多了什么

`nodeSelector` 只会"label 的值 == 写死的值",全匹配才行。`nodeAffinity` 能写表达式(`In` / `NotIn` / `Exists` ...),还能写"最好这样,但不满足也能调度"的软偏好。

```yaml
spec:
  affinity:
    nodeAffinity:
      # 硬约束:必须至少命中一个 term,否则 Pending
      requiredDuringSchedulingIgnoredDuringExecution:
        nodeSelectorTerms:
          - matchExpressions:
              - key: tier
                operator: In
                values: ["affinity-lab"]
      # 软偏好:满足就加分,不满足也不挡你调度
      preferredDuringSchedulingIgnoredDuringExecution:
        - weight: 100
          preference:
            matchExpressions:
              - key: tier
                operator: In
                values: ["affinity-lab"]
```

**字段名很长,拆开看:**

- `requiredDuringScheduling...`:调度时必须满足。
- `preferredDuringScheduling...`:调度时尽量满足。
- `...IgnoredDuringExecution`:调度之后如果节点 label 变了、不再满足,已运行的 Pod **不会**因此被驱逐(不重新算)。这和 taint `NoExecute` 的"驱逐"是两件事。

### 2.2 语法与匹配规则

| 位置 | 规则 |
|---|---|
| `nodeSelectorTerms` 列表 | 多个 term 之间是 **OR**:任意一个满足即可 |
| 一个 term 里的 `matchExpressions` 列表 | 多个表达式之间是 **AND**:全部满足才行 |
| `preferred` 列表 | 每个 preference 有 `weight`(1–100)+ `preference.matchExpressions`;节点命中一个偏好就贡献它的权重,分数越高越优先。**preferred 不是保证** |
| hard 没命中 | Pod `Pending`,Events 里类似 `didn't match Pod's node affinity/selector`(和实验 01 的 nodeSelector 用的是同一类提示) |
| soft 没命中 | **不影响调度**,scheduler 会把它当普通 Pod 调度到通过的节点 |

常用 `operator`:

| operator | values | 含义 |
|---|---|---|
| `In` | 非空列表 | label 的值在列表里 |
| `NotIn` | 非空列表 | label 的值不在列表里 |
| `Exists` | 不写 values | 节点有这个 label 就行(不管值) |
| `DoesNotExist` | 不写 values | 节点没有这个 label |
| `Gt` / `Lt` | 单个整数字符串 | 节点 label 的值 > / < 该数(label 的值得是整数) |

### 2.3 给节点打 / 看 / 删 label

```bash
kubectl label nodes <WORKER1> tier=affinity-lab
kubectl get nodes -L tier          # 多一列 tier
kubectl get nodes --show-labels | grep <WORKER1>

# 删 label:key 后面加 "-"
kubectl label nodes <WORKER1> tier-
```

label 打在**节点对象**上(不是 Pod),改完立刻可被 scheduler 的 nodeAffinity 看到。实验结束后删 label;不动 `kubernetes.io/hostname` 等系统 label。

---

## 3. 两个实验怎么观察(详细步骤 / YAML 在今日.md)

| 实验 | 你改什么 | 应观察到 |
|---|---|---|
| 02-A | 给 WORKER1 加 `dedicated=taint-lab:NoSchedule`;Pod 用 nodeSelector 钉 WORKER1,**没有** toleration | Pending,NODE 空,Events `untolerated taint` |
| 02-B | 另一个 Pod 加 `tolerations`(key / value / effect 对上) | NODE=WORKER1(镜像拉不下来也算调度成功) |
| 02-C | 一个不带 nodeSelector、也不带 toleration 的普通 Pod | 不会去 WORKER1;默认落 WORKER2(控制面默认也有 NoSchedule taint) |
| 03-A | label WORKER1 `tier=affinity-lab`;required `tier In [affinity-lab]` | NODE=WORKER1 |
| 03-B | required `tier In [no-such-tier]` | Pending,Events `node affinity/selector` |
| 03-C | **preferred** `tier In [no-such-tier]` | **仍被调度**,不是 Pending(证明 soft 不挡) |
| 03-D | preferred `tier In [affinity-lab]` weight 100 | 大概率 WORKER1(加分不是保证,记实际结果) |

每个实验记:**YAML 原文 + `get pod -o wide` 的真实输出(节点名 / 状态)+ `describe` 里 Events 原文 + 一句结论**。别把"预期"抄成"实际"——不一致就照实记,先按 Events 对照上面规则查。

清理清单(做完立刻做,确认后才算结束):

```bash
kubectl delete namespace sched-lab
kubectl taint nodes <WORKER1> dedicated=taint-lab:NoSchedule-
kubectl label nodes <WORKER1> tier-
kubectl describe node <WORKER1> | grep -i taint   # dedicated 应消失
kubectl get nodes --show-labels | grep <WORKER1>  # tier 应消失
```

---

## 4. 官方文档(只读这两节)

- 污点和容忍度:https://kubernetes.io/zh-cn/docs/concepts/scheduling-eviction/taint-and-toleration/
- 将 Pod 指派给节点(只读 nodeSelector / nodeAffinity 部分,Pod 间亲和今天不读):https://kubernetes.io/zh-cn/docs/concepts/scheduling-eviction/assign-pod-node/

读不懂某字段时,集群自带说明:

```bash
kubectl explain pod.spec.tolerations
kubectl explain pod.spec.affinity.nodeAffinity
kubectl explain pod.spec.affinity.nodeAffinity.requiredDuringSchedulingIgnoredDuringExecution.nodeSelectorTerms
```
