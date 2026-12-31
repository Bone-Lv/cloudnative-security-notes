# [ai笔记](K8s存储01-基础与PV-PVC静态绑定-速查.md)

# 官方文档

![image-20261230150625584](assets/image-20261230150625584.png)

> `emptyDir`: {}就是默认配置

## 持久卷

![image-20261230131301496](assets/image-20261230131301496-17986075825621.png)

![image-20261230131924444](assets/image-20261230131924444.png)

### 回收策略

![image-20261230132821995](assets/image-20261230132821995.png)

![image-20261230132829504](assets/image-20261230132829504.png)

![image-20261230133135572](assets/image-20261230133135572.png)

### 简介

![image-20261230133435869](assets/image-20261230133435869.png)

![image-20261230133604372](assets/image-20261230133604372.png)

### 访问模式

![image-20261230134640634](assets/image-20261230134640634.png)

> 访问模式负责约束存储能被几个节点/Pod 同时挂载，是绑定和调度时的筛选条件；它不负责决定挂载到哪个具体位置，也不负责文件系统的读写权限控制。

## 存储类

![image-20261230135743293](assets/image-20261230135743293.png)

![image-20261230135934048](assets/image-20261230135934048.png)

![image-20261230140442570](assets/image-20261230140442570.png)

![image-20261230140516000](assets/image-20261230140516000.png)

## [nodeName和nodeSelector的区别](#nodeName和nodeSelector的区别)

# 读后问答

1. **生命周期对比**:emptyDir、hostPath、PV/PVC(本实验 hostPath 后端)的数据各存在哪?删 Pod 后各还在不在?把 Pod 换到另一台节点会怎样?为什么 hostPath 不能当多节点共享存储?
2. **emptyDir**:何时创建、何时删除?同一 Pod 的容器是否共享?容器重启会丢吗?`medium: Memory` 和 `sizeLimit` 各是什么?典型用途?
3. **PV/PVC 模型**:哪个集群级、哪个命名空间级?Pod 引用的是 PV 还是 PVC?静态绑定要匹配哪些条件(至少写 3 个)?`storageClassName` 在静态绑定时到底是什么意思——本实验里为什么没有同名 StorageClass 对象也能绑定?
4. **访问模式**:RWO / ROX / RWX / RWOP 各是什么限制?"RWO 只能一个 Pod 用"对不对?hostPath PV 在本实验里为什么要给 Pod 加 nodeSelector?
5. **回收策略**:Retain 与 Delete 的区别;删 PVC 后 PV 的状态与数据分别怎样;Released 的 PV 怎么重新使用(大致步骤)?为什么删 PVC 前要先删 Pod(哪个 finalizer 保护)?
6. **StorageClass**:它是做什么的?动态供给里 `provisioner` 是谁?`volumeBindingMode` 的 Immediate 与 WaitForFirstConsumer 差别?默认 StorageClass 的注解是什么?没有 provisioner 时 PVC 会怎样?本实验的 `storage-lab-manual` 为什么不是 StorageClass 对象?

## 我的回答

1. emptyDir默认存在节点内存中,hostpath存在本节点中,PV/PVC数据存在后端中; 删pod后emptyDir就不在了,其他的还在; emptyDir和hostPath都有可能会数据不一致, PV无影响;因为hostPath就是存储在一个节点当中的
2. 当一个pod创建时就一起创建了, pod被删除时就会被删除; 重启不会丢; meidum是存储介质的选择; sizeLimit是emptyDir的总量上限; 临时缓存、检查点/恢复用的临时目录、同一 Pod 内多容器(如 sidecar)共享文件
3. PV集群级,PVC命名空间级; 应用的PVC; 访问模式,storageClassName相同,**容量** ≥ PVC 的 `resources.requests.storage`;字符串匹配
4. RWO 是**节点级**:同一节点上多个 Pod 可能同时读写;ROX 多节点只读;RWX 多节点读写;RWOP 单 Pod 读写。hostPath PV 不会自动带节点亲和,调度器不知道数据在 node01,必须用 nodeSelector 把 Pod 钉在 node01
5. 回收策略是删 PVC 后对 PV 的处理:Retain 保留 PV 对象和数据,PV 变 Released 需手工清理/重建;Delete 删除后端存储资产(PV 对象随之清理),数据删除依赖后端支持。删 PVC 前先删 Pod 是因为 **`kubernetes.io/pvc-protection` finalizer** 会保护仍被 Pod 使用的 PVC
6. SC 负责**动态供给**的参数/策略;provisioner 是实际创建存储资产并配合创建 PV 的插件/controller。Immediate=创建 PVC 就绑定/供给;WFFC=等 Pod 调度再绑定/供给,便于拓扑匹配。默认注解 `storageclass.kubernetes.io/is-default-class: "true"`。没有可用 provisioner 且没有可匹配静态 PV 时,PVC 会 Pending





# nodeName和nodeSelector的区别

**一句话结论：因为 `WaitForFirstConsumer` 的延迟绑定机制依赖调度器来决定「在哪里创建 PV」，而 `nodeName` 会绕过调度器，导致绑定逻辑无法触发，PVC 永远卡在 pending。**

------

## 一、 先理解 `WaitForFirstConsumer` 是什么

StorageClass 的 `volumeBindingMode` 有两种模式：

| 模式                   | 行为                                                         |
| ---------------------- | ------------------------------------------------------------ |
| `Immediate`（默认）    | PVC 一创建，**立刻**绑定/创建 PV，不管 Pod 在哪              |
| `WaitForFirstConsumer` | **等第一个使用这个 PVC 的 Pod 被调度后**，才在 Pod 所在的节点上创建/绑定 PV |

`WaitForFirstConsumer` 的典型场景是**云盘**：云盘是区域级资源，只能挂载到同一个可用区的节点上。如果 PVC 先绑定了 PV，但 Pod 被调度到了另一个可用区的节点，盘就挂不上去了。所以必须**先调度 Pod，再根据 Pod 的位置创建 PV**。

------

## 二、 `nodeName` 为什么会导致问题

关键在于：**`nodeName` 会完全绕过调度器**。

正常流程（用 `nodeSelector` 或 `affinity`）：

```
Pod 创建 → 调度器介入 → 选择节点 → 触发 PV 绑定（WaitForFirstConsumer）→ Pod 启动
```

用 `nodeName` 的流程：

```
Pod 创建 → 直接指定节点，跳过调度器 → PV 绑定逻辑没被触发 → PVC 永远 pending
```

`WaitForFirstConsumer` 的绑定动作是**由调度器触发的**。调度器在决定「把 Pod 放到哪个节点」时，会顺便告诉存储系统：「在这个节点上创建 PV」。

但 `nodeName` 是「我已经决定好了，不需要你调度」，调度器根本不参与，自然也就没人去触发 PV 的创建/绑定。结果就是：

- PVC 一直等着被绑定
- Pod 一直等着 PVC 绑定完成才能启动
- **死锁**

------

## 三、 为什么 `nodeSelector` 可以

`nodeSelector` 和 `affinity` 是**给调度器的约束条件**，不是绕过调度器：

```yaml
# ❌ 错误：绕过调度器
spec:
  nodeName: node-1

# ✅ 正确：告诉调度器「只能选 node-1」
spec:
  nodeSelector:
    kubernetes.io/hostname: node-1
```

用 `nodeSelector` 时，调度器仍然会介入，它会在满足条件的节点里选一个，然后正常触发 PV 绑定。

------

## 四、 一句话总结

> `WaitForFirstConsumer` 的 PV 绑定是由调度器触发的，`nodeName` 绕过调度器直接指定节点，导致绑定逻辑永远不会执行，PVC 卡死。用 `nodeSelector` 或 `affinity` 代替，既指定了节点，又保留了调度器的参与。

------



