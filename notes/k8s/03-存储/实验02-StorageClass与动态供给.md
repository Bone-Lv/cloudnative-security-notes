# 开工/前置检查(已算在今天的开工 25min 里)

```bash
git pull
kubectl get nodes -o wide                         # 三台 Ready
kubectl get ns storage-lab                        # 期望 NotFound
kubectl get ns local-path-storage                 # 期望 NotFound
kubectl get sc                                    # 期望 No resources found
kubectl get pv                                    # 记录现状;不应有 storage-lab 的 PV
```

如果 `storage-lab`、`pv-dynamic-lab` 之类的旧对象还在,先停下按 [§8 清理](#8-清理与保留) 处理;不要动不是本实验的 PV/PVC。



# 安装 local-path-provisioner v0.0.30

```bash
# 下载官方 v0.0.30 清单;没有 curl 就用 wget -O 同样地址
curl -fsSL -o /tmp/local-path-storage.yaml \
  https://raw.githubusercontent.com/rancher/local-path-provisioner/v0.0.30/deploy/local-path-storage.yaml

kubectl apply -f /tmp/local-path-storage.yaml
kubectl -n local-path-storage rollout status deploy/local-path-provisioner --timeout=180s
kubectl -n local-path-storage get pods -o wide
kubectl get sc
```

**期望:**

- `kubectl -n local-path-storage get pods` 有 1 个 `local-path-provisioner-...` Pod,`1/1 Running`。
- `kubectl get sc` 有 `local-path`,PROVISIONER=`rancher.io/local-path`,RECLAIMPOLICY=`Delete`,VOLUMEBINDINGMODE=`WaitForFirstConsumer`,AGE 刚创建。
- 新清单的 `local-path` 在 v0.0.30 里**没有**默认注解;不要自己加。

再核对 SC 真实字段:

```bash
kubectl get sc local-path -o yaml
# 重点看:provisioner / reclaimPolicy / volumeBindingMode / metadata.annotations 有没有 default
```

**如果 Pod 没 Ready**:先看 `kubectl -n local-path-storage describe pod -l app=local-path-provisioner` 和 `kubectl -n local-path-storage logs deploy/local-path-provisioner --tail=100`。常见是拉 `rancher/local-path-provisioner:v0.0.30` 失败(`ImagePullBackOff`/网络);停在安装这一步,把 describe 的 Events 和 logs 发我,不要继续猜。

# A:先建 PVC(没有 Pod)——它应该 Pending

```bash
kubectl create namespace storage-lab
```

`/tmp/storage-dynamic-pvc.yaml`:

```yaml
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: pvc-dynamic-lab
  namespace: storage-lab
spec:
  accessModes:
    - ReadWriteOnce
  storageClassName: local-path
  resources:
    requests:
      storage: 256Mi
```

```bash
kubectl apply -f /tmp/storage-dynamic-pvc.yaml
sleep 3
kubectl get pvc -n storage-lab
kubectl get pv
kubectl describe pvc pvc-dynamic-lab -n storage-lab | tail -20
```

**期望:**

- PVC `STATUS=Pending`,`VOLUME` 为空。
- `kubectl get pv` **没有**新出现的 `pvc-...` PV(如果开工前有别人的 PV,保持原样)。
- `describe` 的 Events 可能显示 `WaitForFirstConsumer` 相关提示(以实际输出为准);没有事件也不代表失败。
- **等 10 秒它仍然 Pending 是正常的**:这就是 WFFC,别手动建 PV去“救”它。

![image-20261231173205697](assets/image-20261231173205697.png)

> reclaimPolicy是`WFFC`,所以pv还没被创建并绑定,处于Pending状态

![image-20261231173427677](assets/image-20261231173427677.png)

> events报WFFC

# B:创建 Pod 引用 PVC——PVC 才 Bound,PV 自动出现

`/tmp/storage-dynamic-pod.yaml`:

```yaml
apiVersion: v1
kind: Pod
metadata:
  name: dyn-demo
  namespace: storage-lab
spec:
  nodeSelector:
    kubernetes.io/hostname: k8s-node02
  containers:
    - name: app
      image: nginx:alpine
      command: ["sh", "-c", "sleep 3600"]
      volumeMounts:
        - name: data
          mountPath: /data
  volumes:
    - name: data
      persistentVolumeClaim:
        claimName: pvc-dynamic-lab
```

```bash
kubectl apply -f /tmp/storage-dynamic-pod.yaml
kubectl wait --for=condition=Ready pod/dyn-demo -n storage-lab --timeout=150s
kubectl get pod dyn-demo -n storage-lab -o wide
kubectl get pvc -n storage-lab
kubectl get pv
```

**期望:**

- `dyn-demo` Running on `k8s-node02`。
- PVC `pvc-dynamic-lab` → `Bound`,VOLUME 是一个 `pvc-<uuid>` 名字。
- `kubectl get pv` 出现同名 PV:CAPACITY `256Mi`,ACCESS MODES `RWO`,RECLAIM POLICY `Delete`,STATUS `Bound`,CLAIM `storage-lab/pvc-dynamic-lab`,STORAGECLASS `local-path`。

取 PV 名并看它的关键字段(**把输出记录进实验笔记**):

```bash
PV=$(kubectl get pvc pvc-dynamic-lab -n storage-lab -o jsonpath='{.spec.volumeName}')
echo "$PV"
kubectl get pv "$PV" -o wide
kubectl get pv "$PV" -o jsonpath='path={.spec.hostPath.path}{"\n"}type={.spec.hostPath.type}{"\n"}reclaim={.spec.persistentVolumeReclaimPolicy}{"\n"}class={.spec.storageClassName}{"\n"}affinity={.spec.nodeAffinity.required.nodeSelectorTerms[0].matchExpressions[0]}{"\n"}'
```

**期望(以实际为准):**

- `path=/opt/local-path-provisioner/pvc-<uuid>_storage-lab_pvc-dynamic-lab`
- `type=DirectoryOrCreate`
- `reclaim=Delete`
- `class=local-path`
- `affinity` 的 key 是 `kubernetes.io/hostname`、operator `In`、values `[k8s-node02]`。

> 这一步的“自动”体现在:**你没有写过任何 PV YAML**,PV 是 provisioner 建出来的。注意 PV 名带 UUID,不是手工命名的 `pv-dynamic-lab`。

写入数据:

```bash
kubectl exec -n storage-lab dyn-demo -- sh -c 'echo dynamic-persisted > /data/dyn.txt; cat /data/dyn.txt'
# 期望:dynamic-persisted
```

![image-20261231173941910](assets\image-20261231173941910.png)

![image-20261231174325681](assets\image-20261231174325681.png)

> 这些是pv的一些默认配置,最主要关注的是path和affinity

# C:删 Pod 重建——数据还在,且新 Pod 被 PV 的 nodeAffinity 拉回 node02

```bash
kubectl delete pod dyn-demo -n storage-lab --wait=true
kubectl get pvc -n storage-lab                    # 仍 Bound
kubectl get pv "$PV" -o wide                     # 仍 Bound
```

`/tmp/storage-dynamic-pod-2.yaml`(**故意不写 nodeSelector**,用一个新名字)

```yaml
apiVersion: v1
kind: Pod
metadata:
  name: dyn-demo-2
  namespace: storage-lab
spec:
  containers:
    - name: app
      image: nginx:alpine
      command: ["sh", "-c", "sleep 3600"]
      volumeMounts:
        - name: data
          mountPath: /data
  volumes:
    - name: data
      persistentVolumeClaim:
        claimName: pvc-dynamic-lab
```

```bash
kubectl apply -f /tmp/storage-dynamic-pod-2.yaml
kubectl wait --for=condition=Ready pod/dyn-demo-2 -n storage-lab --timeout=150s
kubectl get pod dyn-demo-2 -n storage-lab -o wide
kubectl exec -n storage-lab dyn-demo-2 -- cat /data/dyn.txt
```

**期望:**

- 即使 `dyn-demo-2` 没写 nodeSelector,它仍应被调度到 `k8s-node02`——因为绑定的 PV 有 nodeAffinity,调度器必须满足它。
- `cat` 输出 `dynamic-persisted`。

**如果它去了别的节点**:先别继续,检查 `kubectl get pv "$PV" -o yaml` 的 `spec.nodeAffinity` 是否还存在、值是什么;把 `dyn-demo-2` 的 Events 和 PV YAML 发我。不要把 nodeAffinity 当成“所有动态 PV 都必然有”,这里是 v0.0.30 默认 hostPath 本地卷的行为。

> 这一步证明:Pod 删除不等于 PVC/PV 删除;动态 PV 的生命周期跟 **PVC** 走,不跟 Pod 走。

### ![image-20261231174657530](assets\image-20261231174657530.png)

> 新pod指定了pvc会因为pv的亲和性被绑定到同一个节点, 且能查看到之前写入的数据

# D:删 PVC——Delete 策略应把 PV 对象和节点目录一起清掉

```bash
# 删除pod和pvc看看,pc会不会被删除 
kubectl delete pod dyn-demo-2 -n storage-lab --wait=true
kubectl delete pvc pvc-dynamic-lab -n storage-lab --wait=true

# 最多等 30 秒看自动 PV 是否消失
for i in $(seq 1 30); do
  kubectl get pv "$PV" >/dev/null 2>&1 || break
  sleep 1
done
kubectl get pvc -n storage-lab                   # No resources found
kubectl get pv "$PV"                             # 期望 NotFound
kubectl get pv                                   # 不应再有 pvc-<uuid>
```

**期望:** PVC 删除后,provisioner 执行 `teardown`(helper Pod 里 `rm -rf "$VOL_DIR"`),自动创建的 PV 对象被删除。若 PV 还短暂存在,等 10–30 秒;超过 60 秒还在,看 §9 排查,**不要 `--force` 删 PV**。

**再直接证明目录被删**(`/tmp/storage-dynamic-peek.yaml`):

```yaml
apiVersion: v1
kind: Pod
metadata:
  name: dyn-peek
  namespace: storage-lab
spec:
  nodeSelector:
    kubernetes.io/hostname: k8s-node02
  restartPolicy: Never
  volumes:
    - name: pool
      hostPath:
        path: /opt/local-path-provisioner
        type: Directory
  containers:
    - name: peek
      image: nginx:alpine
      command: ["sh", "-c", "ls -A /host; echo '---'; sleep 2"]
      volumeMounts:
        - name: pool
          mountPath: /host
```

```bash
kubectl apply -f /tmp/storage-dynamic-peek.yaml
sleep 3
kubectl logs dyn-peek -n storage-lab
# 期望:'---' 上面没有 pvc-... 目录(空输出);下面只有 ---
```

**说明:** 根目录 `/opt/local-path-provisioner` 可能仍由插件保留,这是正常的;被删的应该是本次的 `pvc-<uuid>_storage-lab_pvc-dynamic-lab` 子目录。`ls -A` 若还有东西,先看是不是别的 PVC 的目录/local-path 系统用目录,不要随手 `rm -rf`。

![image-20261231175340480](assets\image-20261231175340480.png)

> 删除pvc后,pv和存储数据被一起删除

![image-20261231175632398](assets\image-20261231175632398.png)

> 说明该目录没有任何东西

# 实验记录和清理

- 新建 `notes/k8s/03-存储/实验02-StorageClass与动态供给.md`,至少记:
  - A 的 PVC Pending(删 Pod 前)输出;
  - B 的 Pod Running、PVC Bound、PV 字段(path/reclaim/affinity);
  - C 删 Pod 后 PVC/PV 仍 Bound;`dyn-demo-2` **没写 nodeSelector** 仍在 node02 读到 `dynamic-persisted`;
  - D 删 PVC 后 PV 消失;`dyn-peek` 显示目录清空;
  - 每组用**自己的一句话**写结论,别只贴命令。
- 清理实验业务对象,但**保留插件**:

```bash
kubectl delete pod dyn-peek -n storage-lab --ignore-not-found
kubectl delete namespace storage-lab
kubectl get ns storage-lab                       # 期望 NotFound
kubectl get pvc -A | grep storage-lab || echo "no storage-lab PVC"
kubectl get pv                                   # 不应有本次的 pvc-<uuid>
kubectl get sc local-path                        # 仍在
kubectl -n local-path-storage get pods -o wide   # 仍 1/1 Running
```

**今天结束时集群的预期状态:** `storage-lab` 不存在;没有本次动态 PV;`local-path` StorageClass、`local-path-storage` namespace 和 provisioner Pod **保留**(明天的 StatefulSet 还会用到它)。**不要执行卸载命令。**

![image-20261231180244188](assets\image-20261231180244188.png)

> 保留sc和他的pod