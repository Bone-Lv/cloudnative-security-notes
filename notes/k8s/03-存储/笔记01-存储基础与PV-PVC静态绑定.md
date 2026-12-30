# [ai笔记](K8s存储-基础与PV-PVC静态绑定-速查.md)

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

1. emptyDir存在内存中,hostpath存在本节点中,PV/PVC数据存在后端中; 删pod后emptyDir就不在了,其他的还在; emptyDir和hostPath都有可能会数据不一致, PV无影响;因为hostPath就是存储在一个节点当中的
2. 当一个pod创建时就一起创建了, pod被删除时就会被删除; 重启不会丢; meidum是存储的容器; sizeLimit是emptyDir的容量大小; 临时缓存、检查点/恢复用的临时目录、同一 Pod 内多容器(如 sidecar)共享文件
3. PV集群级,PVC命名空间级; 应用的PVC; 访问模式,storageClassName相同,**容量** ≥ PVC 的 `resources.requests.storage`;字符串匹配
4. 在一个节点上可读写,多个节点上可读,多节点上可读写,单pod上可读写; 不对,一个节点用 ; 因为hostPath不一定绑定到对应的pod上面,所以要自己手动绑定
5. Retain是保留,PV并未被删除,数据也还在,还能被重建使用; Delete是直接将PV/PVC一起删除,数据直接删除了; 删除PV对象,根据情况手动清除数据, 手动删除关联的存储资产, 基于其存储资产的定义进行重建
6. 负责动态绑定; 创建pv的插件; Immediate直接创建时绑定,但是WaitForFirstConsummer是等被使用时才绑定,可以让pv绑定在对应的节点; storageclass.kubernetes.io/is-default-class; 会一直pending; 因为他是静态创建绑定的,在静态绑定中只做字符串匹配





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

需要我展开讲讲 `WaitForFirstConsumer` 在多云环境下的实际应用场景吗？比如跨可用区部署时怎么避免「盘和 Pod 不在同一个区」的问题。

