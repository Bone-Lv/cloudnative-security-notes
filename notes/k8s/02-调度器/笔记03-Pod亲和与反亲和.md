# [ai文档](./K8s调度03-Pod亲和反亲和-速查.md)

# 官方文档

![image-20261228105706729](assets/image-20261228105706729.png)

> 注意资源消耗,还要要在统一拓扑域

![image-20261228110043809](assets/image-20261228110043809.png)

![image-20261228110200190](assets/image-20261228110200190.png)

## [什么是matchLabelKeys](#什么是matchLabelKeys)

# 读后问答

1. **匹配的是谁的 label?** Pod 间亲和 / 反亲和的 `labelSelector` 匹配节点 label 还是 Pod label?和 nodeAffinity 有什么不同?默认在哪些 namespace 里找匹配 Pod?
2. **`topologyKey` 是什么?** 它填的是节点的什么?用 `kubernetes.io/hostname` 时"同一个拓扑域"指什么?换成 `topology.kubernetes.io/zone` 会变成什么含义?
3. **`podAffinity` 和 `podAntiAffinity` 各自要求什么?** `required...` 不满足会怎样?`preferred...` 不满足会怎样?
4. **写法差异:** `preferred...` 的列表元素用什么字段(`preference` 还是 `podAffinityTerm`)?weight 范围是多少?
5. **顺序与 `IgnoredDuringExecution`:** 为什么 required `podAffinity` 要先有匹配的 Pod 在跑?如果一个 Pod 的 `labelSelector` 只匹配它自己,第一个会怎样?已经调度的 Pod 会因为匹配的 Pod 后来被删而被驱逐吗?

## 我的答案

1. pod 的 label; nodeAffinity匹配的是节点的label; 默认在同一namespace找
2. 它填的是**节点上的一个 label 的 key**(不是值); 指的是每个节点是一个域,亲和和反亲和都是看同一节点的pod; zone就是指一个可用区算一个域,亲和和反亲和都是看同一可用区的pod
3. podAffinity,require要求同一个域里面至少满足以下条件可部署,preferrd要求有匹配的就加分; podAntiAffinity,require要求同一个域里面有满足以下条件的pod不可部署,preferred要求有满足的就减分; required 的多个 term 之间是 AND（取交集），preferred 的多个 term 是加权求和
4. podAffinityTerm; 也是 1-100
5. 调度器只看它快照里已经绑定到节点的 Pod; pending; **已经调度的 Pod 不会因为匹配 Pod 后来被删而被驱逐**。亲和性只在**调度那一刻**评估，字段名里的 `IgnoredDuringExecution` 就是这个意思——运行期不再检查、不触发驱逐。只有 Pod 自己重建重新走调度时才会再评估一次









# 什么是matchLabelKeys

这两个字段是 Kubernetes 1.33 版本中正式升级为 GA（稳定版）的 Pod 亲和性/反亲和性特性，主要用于在编写 Deployment 等控制器的调度规则时，**动态引用当前正在调度的 Pod 自身的标签值**，从而解决滚动更新期间新老 Pod 混淆以及多租户隔离等痛点。

以下是详细的对比与解析：

### 1. matchLabelKeys（匹配标签键）

- **核心机制**：它接收一个标签键（Key）的列表。调度器会去**当前待调度的 Pod** 的元数据中查找这些 Key 对应的 Value，然后自动将这些键值对以 `In`（等于）的逻辑，合并到 `labelSelector` 中。
- **等价转换**：假设待调度的 Pod 带有标签 `pod-template-hash: abc123`，当你在亲和性规则中配置 `matchLabelKeys: ["pod-template-hash"]` 时，调度器会自动将其转换为 `pod-template-hash In (abc123)` 的匹配条件。
- **典型场景：解决滚动更新时的新老版本混淆** 在 Deployment 滚动更新时，集群中会同时存在新旧两个版本的 Pod。如果你配置了 Pod 亲和性（例如“必须和 app=database 的 Pod 在同一可用区”），默认情况下它可能会匹配到旧版本的 Pod。通过引入 `matchLabelKeys: ["pod-template-hash"]`，可以强制要求**只有相同版本（即同一个 ReplicaSet 生成）的 Pod 才会参与亲和性计算**，确保新版本只和新版本亲和。

### 2. mismatchLabelKeys（不匹配标签键）

- **核心机制**：同样接收一个标签键的列表，并从**当前待调度的 Pod** 中提取对应的 Value。但不同的是，它会将这些键值对以 `NotIn`（不等于/排除）的逻辑合并到 `labelSelector` 中。
- **等价转换**：假设待调度的 Pod 带有标签 `tenant: A`，配置 `mismatchLabelKeys: ["tenant"]` 后，调度器会自动将其转换为 `tenant NotIn (A)` 的排除条件。
- **典型场景：多租户的绝对物理/逻辑隔离** 在多租户集群中，管理员可能要求“租户 A 的 Pod 只能和租户 A 的 Pod 部署在同一个节点池，且绝对不能和租户 B 的 Pod 混部”。由于编写全局模板时并不知道具体的租户名（是 A 还是 B），使用 `mismatchLabelKeys: ["tenant"]` 配合反亲和性，就能实现**“排除掉所有与我 tenant 标签值相同的 Pod”**，从而实现严格的租户间隔离。

### 3. 核心区别对比

| 维度         | matchLabelKeys                 | mismatchLabelKeys              |
| ------------ | ------------------------------ | ------------------------------ |
| **逻辑运算** | **In**（包含/等于）            | **NotIn**（不包含/不等于）     |
| **作用方向** | 寻找**具有相同**标签值的 Pod   | 排除**具有相同**标签值的 Pod   |
| **主要用途** | 确保同版本、同组资源的精准亲和 | 实现多租户、跨组资源的绝对隔离 |

### 4. 综合实战示例

以下是一个结合了两者的高级调度配置示例，展示了它们在 `podAffinity` 和 `podAntiAffinity` 中的协同工作：

```yaml
affinity:
  # 场景 1：确保当前 Pod 只和【相同版本】且【app=database】的 Pod 亲和
  podAffinity:
    requiredDuringSchedulingIgnoredDuringExecution:
      - labelSelector:
          matchExpressions:
            - key: app
              operator: In
              values:
                - database
        # 动态提取当前 Pod 的 pod-template-hash 值，并追加 In 条件
        matchLabelKeys:
          - pod-template-hash
        topologyKey: topology.kubernetes.io/zone

  # 场景 2：确保当前 Pod 绝对不和【其他租户】的 Pod 调度到同一个节点池
  podAntiAffinity:
    requiredDuringSchedulingIgnoredDuringExecution:
      - labelSelector:
          matchExpressions:
            - key: tenant
              operator: Exists # 只要带有 tenant 标签的 Pod 都作为候选
        # 动态提取当前 Pod 的 tenant 值，并追加 NotIn 条件（排除自己所属的租户）
        mismatchLabelKeys:
          - tenant
        topologyKey: node-pool
```

**总结**：这两个字段赋予了 K8s 调度器“自我感知”的能力，让静态的 YAML 配置文件能够根据运行时 Pod 的实际标签，动态生成 `In` 或 `NotIn` 的调度约束，极大地提升了复杂微服务架构和多云/多租户环境下的调度灵活性。

------

需要我为你整理一份包含节点亲和性、反亲和性及Toleration的完整K8s调度规则YAML示例吗？