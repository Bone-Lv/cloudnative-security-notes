# [ai文档](K8s存储02-StorageClass与动态供给-速查.md)

# 官方文档

​	

![image-20261231162419255](assets/image-20261231162419255.png)

> 默认路径是`/opt/local-path-provisioner`

![image-20261231162502303](assets/image-20261231162502303.png)

```bash
kubectl delete -f https://raw.githubusercontent.com/rancher/local-path-provisioner/v0.0.30/deploy/local-path-storage.yaml
```

# 读后回答

1. **StorageClass 的位置与字段**:它是集群级还是命名空间级?列出至少 4 个关键字段;它和 PV、PVC 各是什么关系?为什么昨天没有 SC 对象也能静态绑定?
2. **动态供给链路**:从 apply PVC 到 Pod 用上卷,依次经过谁?provisioner 做的是哪一段?PVC 里的 `storageClassName: local-path` 怎样找到 `rancher.io/local-path`?
3. **两种绑定模式**:`WaitForFirstConsumer` 和 `Immediate` 的差别;WFFC 下没有 Pod 时 PVC 是什么状态、为什么;为什么 WFFC 不能用 `pod.spec.nodeName` 指定节点,而要用 `nodeSelector` / `nodeAffinity`?
4. **local-path-provisioner**:它把数据放在目标节点的哪里?生成的 PV 后端类型是什么?nodeAffinity 怎么来的、有什么用?helper Pod 在创建/删除时各做什么?为什么它仍是节点本地存储、不是共享存储?
5. **回收策略**:在动态供给里,SC 的 `reclaimPolicy: Delete` 和 `Retain` 在“删 PVC 之后”分别发生什么?今天删 PVC 后 PV 对象和数据目录各怎样?什么场景应改用 Retain?
6. **默认类与边界**:默认 StorageClass 的注解是什么?PVC 不写 `storageClassName`、指定不存在的 SC、SC 找不到可用 provisioner 时分别会怎样?local-path provisioner 为什么是特权组件,它**不能**提供哪些能力(至少 2 个)?

## 我的答案

1. 集群级; StorageClass里面有provisioner,reclaimPolicy,volumeBindingMode,parameters; PVC 是命名空间级的“申领”,PV 是集群级的“存储卷”;PVC 通过 `storageClassName` 指向 SC,PVC 最终绑定 PV。昨天是静态绑定,PV 已经手工存在,绑定器只拿 PV/PVC 的 `storageClassName` **字符串**等条件匹配,不要求有同名 SC 对象。
2. PVC 创建后没有现成 PV → 看它的 SC → SC 指定 provisioner → WFFC 时等 Pod 被调度选定节点 → provisioner 在节点上建目录并创建 PV → 绑定器完成 PVC↔PV 绑定 → kubelet 挂载给 Pod。`storageClassName: local-path` 匹配 SC 对象 `local-path`,该对象的 `spec.provisioner` 是 `rancher.io/local-path`;集群里运行的 local-path-provisioner controller 就是认这个 provisioner 名来干活的。
3. Pending状态,因为WFFC就是会等到pod引用时才会进行绑定和创建;`Immediate`:PVC 一创建就供给/绑定,不等 Pod。; WFFC 的绑定由调度器在选节点时触发;`spec.nodeName` 直接给 Pod 写死节点会绕过调度器,WFFC 的绑定流程不执行,PVC 可能永远 Pending。`nodeSelector`/`nodeAffinity` 只是调度约束,调度器仍然参与。
4. /opt/lcoal-path-provisioner; hostPath; 自动配置的,pod被调度时会自动创建nodeAffinity, 让pv和pod被放在同一节点上; 创建时会创建目录,删除时就被删除了; 因为他是存储在本地路径的,不是存储在云盘等存储介质
5. Delete会把pv对象和数据一起删除,Retain还是会保留pv对象的,且需要管理员手动清理; PV对象会被删除,数据会被保留; 重要数据(数据库)或需要人工恢复窗口时用 Retain;临时实验/可重建数据用 Delete。
6. 默认类注解:`storageclass.kubernetes.io/is-default-class: "true"`。PVC 不写 class:有默认类走默认类;没有默认类就只能匹配 class 为空的 PV,否则 Pending。指定不存在的 SC:找不到动态 provisioner;除非仍有匹配该 class 字符串的静态 PV,否则 Pending。SC 找不到可用 provisioner/controller:动态供给不发生,PVC 通常 Pending。provisioner 是特权组件:能创建/删除 PV、起 helper Pod、借 hostPath 写节点目录,权限大。它**不能**提供跨节点复制/高可用、备份恢复、加密、跨节点 RWX 共享等(至少写出其中两个)。

​	