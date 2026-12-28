# A. required podAffinity:把 follower 吸到 leader 所在节点

**先建锚点 `leader`**(带 label `app: leader`,用 nodeSelector 钉到 node01)。`/tmp/sched-leader.yaml`:

```yaml
apiVersion: v1
kind: Pod
metadata:
  name: leader
  namespace: sched-lab
  labels:
    app: leader
spec:
  nodeSelector:
    kubernetes.io/hostname: k8s-node01
  containers:
    - name: app
      image: nginx:alpine
```

```bash
kubectl apply -f /tmp/sched-leader.yaml
kubectl get pod leader -n sched-lab -o wide -w     # 等到 Running / NODE 有值,Ctrl+C
```

**再建 `follower-affinity`**(自己没有 `app: leader` 这个标签;它用 podAffinity 找 `app: leader` 的已有 Pod)。`/tmp/sched-follower-affinity.yaml`:

```yaml
apiVersion: v1
kind: Pod
metadata:
  name: follower-affinity
  namespace: sched-lab
spec:
  affinity:
    podAffinity:
      requiredDuringSchedulingIgnoredDuringExecution:
        - labelSelector:
            matchLabels:
              app: leader
          topologyKey: kubernetes.io/hostname
  containers:
    - name: app
      image: nginx:alpine
```

```bash
kubectl apply -f /tmp/sched-follower-affinity.yaml
kubectl get pod leader follower-affinity -n sched-lab -o wide
```

**预期**:两个 Pod 的 NODE **都是 `k8s-node01`**——即使 node02 空着,follower 也被"吸"到 leader 的节点。记下两个 NODE。

![image-20261228125506108](assets/image-20261228125506108.png)

> 哪怕node02是空的也会部署在node01因为只有node01有leader值标签的pod

### A2. required podAffinity 找不到匹配 → Pending

`/tmp/sched-affinity-miss.yaml`(selector 指向不存在的 `app: no-such-app`):

```yaml
apiVersion: v1
kind: Pod
metadata:
  name: affinity-miss
  namespace: sched-lab
spec:
  affinity:
    podAffinity:
      requiredDuringSchedulingIgnoredDuringExecution:
        - labelSelector:
            matchLabels:
              app: no-such-app
          topologyKey: kubernetes.io/hostname
  containers:
    - name: app
      image: nginx:alpine
```

```bash
kubectl apply -f /tmp/sched-affinity-miss.yaml
kubectl get pod affinity-miss -n sched-lab -o wide
kubectl describe pod affinity-miss -n sched-lab | tail -25
```

**预期**:`Pending`,`NODE=<none>`,Events 含 `didn't match pod affinity rules`(前面还会有 control-plane 的 taint 理由)。**记 Events 原文**。记完可删:`kubectl delete pod affinity-miss -n sched-lab`。

![image-20261228125817281](assets/image-20261228125817281.png)

![image-20261228130014437](assets/image-20261228130014437.png)

> 没有符合亲和性的pod,所以直接pending了

# B. required podAntiAffinity:三个 cache 副本 → 两个 spread,第三个 Pending

下面这份存成 `/tmp/sched-cache-1.yaml`;然后**复制两份**,分别只改 `metadata.name` 为 `cache-2`、`cache-3`(其余不动):

```yaml
apiVersion: v1
kind: Pod
metadata:
  name: cache-1            # 复制时只改这个名字:cache-2 / cache-3
  namespace: sched-lab
  labels:
    app: cache
spec:
  affinity:
    podAntiAffinity:
      requiredDuringSchedulingIgnoredDuringExecution:
        - labelSelector:
            matchLabels:
              app: cache
          topologyKey: kubernetes.io/hostname
  containers:
    - name: app
      image: nginx:alpine
```

**一个一个 apply,每建一个等几秒看落点:**

```bash
kubectl apply -f /tmp/sched-cache-1.yaml
kubectl get pod cache-1 -n sched-lab -o wide -w      # 等 NODE 有值,Ctrl+C;记下是哪台

kubectl apply -f /tmp/sched-cache-2.yaml
kubectl get pod cache-2 -n sched-lab -o wide -w      # 应落到另一个 worker

kubectl apply -f /tmp/sched-cache-3.yaml
kubectl get pods -n sched-lab -o wide                # 等几秒再看
kubectl describe pod cache-3 -n sched-lab | tail -25
```

**预期**:`cache-1`、`cache-2` 分别在**两个不同的 worker**;`cache-3` **Pending**(两台可调度的 worker 上都已经有 `app=cache`),Events 含 `didn't match pod anti-affinity rules`。记下每台的 NODE 和 cache-3 的 Events 原文。

记完删掉 Pending 的 cache-3(后面 C 用另一个名字):`kubectl delete pod cache-3 -n sched-lab`。

![image-20261228130635930](assets/image-20261228130635930-17984343962951.png)

![image-20261228130839813](assets/image-20261228130839813.png)

> 反亲和性会让每个节点只能有一个label为cache的pod,但是目前只有两个节点没有污点,所以第三个没有可部署的节点,然后就报Pending了

# C. preferred podAntiAffinity(⚠️ 2026-12-28 更正:原设计有错)

**原设计错在哪:** 你上一版 `cache-soft` 的 label 仍然是 `app: cache`。但 `cache-1`、`cache-2` 这两个已经在跑的 Pod 身上带着 **required** podAntiAffinity(selector `app: cache`)。K8s 的反亲和是**双向检查**的:调度新 Pod 时,不只看新 Pod 自己的反亲和,也会检查已有 Pod 的 required 反亲和有没有命中新 Pod。

所以 `cache-soft` 虽然自己写的是 `preferred`,但它带着 `app: cache`,仍然被 `cache-1`/`cache-2` 的 **required** 规则排除 → **Pending 是正确结果,不是 preferred 挡的**。这个实验按原样做必然失败,是我给的设计错了。

**怎么确认:** `kubectl describe pod cache-soft -n sched-lab | tail -25` 的 Events 仍会显示 `didn't match pod anti-affinity rules`;但 `kubectl get pod cache-soft -n sched-lab -o jsonpath='{.spec.affinity.podAntiAffinity}{"\n"}'` 里只有 `preferred...`,没有 required——因为拦它的是**已有 Pod 的 required**。

**正确做法:只改一个 label——把 `cache-soft` 的 `app: cache` 改成 `app: cache-soft`,让它不再命中 `cache-1`/`cache-2` 的 required selector;它自己的 preferred selector 仍匹配 `app: cache`。**

先删掉旧的两个 Pod(如果还在):

```bash
kubectl delete pod cache-soft -n sched-lab --ignore-not-found
kubectl delete pod cache-3 -n sched-lab --ignore-not-found
```

`/tmp/sched-cache-soft-fixed.yaml`:

```yaml
apiVersion: v1
kind: Pod
metadata:
  name: cache-soft
  namespace: sched-lab
  labels:
    app: cache-soft          # ← 唯一的关键改动:不再是 app: cache
spec:
  affinity:
    podAntiAffinity:
      preferredDuringSchedulingIgnoredDuringExecution:
        - weight: 100
          podAffinityTerm:
            labelSelector:
              matchLabels:
                app: cache        # 仍去找 cache-1 / cache-2
            topologyKey: kubernetes.io/hostname
  containers:
    - name: app
      image: nginx:alpine
```

```bash
kubectl apply -f /tmp/sched-cache-soft-fixed.yaml
kubectl get pod cache-soft -n sched-lab -o wide -w     # NODE 有值就 Ctrl+C
kubectl get pods -n sched-lab --show-labels
```

**预期**:`cache-soft` **不是 Pending**,会被调度到 node01 或 node02 都行。它的 preferred 反亲和匹配两台节点上的 `app=cache` Pod,按偏好应该两个都"不想去"→ 分数被扣,但 **preferred 只在打分阶段生效、不会在过滤阶段排除节点**;所以仍然能调度。这才是"软反亲和不挡调度"的正确证据。

> 如果改完之后 `cache-soft` 还是 Pending:看 `kubectl describe pod cache-soft -n sched-lab | tail -25` 的 Events;再用 `kubectl get pod cache-soft -n sched-lab --show-labels` 确认它现在真的是 `app=cache-soft`、旧 Pod 确实删掉重建了。把这时的完整 Events 发我(可能已经是 insufficient/taint 等其他原因,不再是这套反亲和)。

![image-20261228135119346](assets/image-20261228135119346.png)

> 两个节点都满足反亲和性,所以会随机选择一个;
>
> 反亲和是双向检查的:已有的 required 反亲和也会拦新 Pod;preferred 本身只在打分时尽量避开,不挡调度