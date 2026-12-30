# 开工检查

## 0. 开工检查(5min)

```bash
git pull
kubectl get nodes -o wide                    # 三台 Ready

kubectl get ns storage-lab                   # 期望 NotFound
# 如果还在:先 kubectl delete namespace storage-lab,等它彻底消失,再继续

kubectl get pv                               # 记录输出;期望 No resources found(若已有别的 PV,不要删)
kubectl get pvc -A                           # 记录输出;不要动别人的 PVC
kubectl get storageclass                     # 记录输出;没有 SC 也正常(今天的静态绑定不依赖 SC)

kubectl get ns sched-lab                     # 可顺手确认 12/30 的 namespace 已清理,期望 NotFound
git status --short                           # 期望干净(12/31 的产出已提交)

kubectl create namespace storage-lab
kubectl get pods -n storage-lab              # 期望 No resources found
```

- 今天**不改节点**的 label / taint / cordon,不装 CSI/provisioner,不创建 StorageClass;只在 `storage-lab` 和 node01 的 `/tmp/k8s-storage-lab/` 里做实验。
- 如果 `kubectl get pv` 里已经有 `pv-storage-lab-hostpath`(上次做一半的残留),或者 `storage-lab` 里还有旧 Pod/PVC,先按 [速查 §6.5](速查/K8s存储-基础与PV-PVC静态绑定-速查.md) 的清理顺序清干净;拿不准就把 `kubectl get pv,pvc -A` 发我,不要删别人的。
- **今天不需要 provisioner**:PV 是手工建好的,后端是 node01 的 hostPath;`storage-lab-manual` 只是 PV/PVC 的匹配字符串,不是 StorageClass 对象。

# A:emptyDir(同一 Pod 两容器共享;删 Pod 后消失)

`/tmp/storage-emptydir-1.yaml`:

```yaml
apiVersion: v1
kind: Pod
metadata:
  name: empty-demo
  namespace: storage-lab
spec:
  nodeSelector:
    kubernetes.io/hostname: k8s-node01
  volumes:
    - name: shared
      emptyDir: {}
  containers:
    - name: writer
      image: nginx:alpine
      command: ["sh", "-c", "sleep 3600"]
      volumeMounts:
        - name: shared
          mountPath: /data
    - name: reader
      image: nginx:alpine
      command: ["sh", "-c", "sleep 3600"]
      volumeMounts:
        - name: shared
          mountPath: /data
```

```bash
kubectl apply -f /tmp/storage-emptydir-1.yaml
kubectl wait --for=condition=Ready pod/empty-demo -n storage-lab --timeout=90s
kubectl get pod empty-demo -n storage-lab -o wide          # 期望 Running,node01,2/2

kubectl exec -n storage-lab empty-demo -c writer -- sh -c 'echo shared-by-writer > /data/share.txt'
kubectl exec -n storage-lab empty-demo -c reader -- cat /data/share.txt     # 期望:shared-by-writer

kubectl delete pod empty-demo -n storage-lab --wait=true

# 复制 /tmp/storage-emptydir-1.yaml → /tmp/storage-emptydir-2.yaml,只改 metadata.name: empty-demo-2
kubectl apply -f /tmp/storage-emptydir-2.yaml
kubectl wait --for=condition=Ready pod/empty-demo-2 -n storage-lab --timeout=90s
kubectl exec -n storage-lab empty-demo-2 -c reader -- ls -A /data    # 期望:空输出
kubectl delete pod empty-demo-2 -n storage-lab --wait=true
```

**记下**:reader 读到的 `shared-by-writer`;新 Pod 的 `ls -A /data` 为空。→ 同 Pod 容器共享 emptyDir;Pod 删除/重建 → 数据消失。

![image-20261230151111724](assets/image-20261230151111724.png)

![image-20261230151237611](assets/image-20261230151237611.png)

> 第一个`reader`能读到writer写的说明其实数据是pod内共享的;`空输出`说明pod删除后,数据也一起被删除了

# B:hostPath(删 Pod 再建,数据还在;只在 node01)

`/tmp/storage-hostpath-1.yaml`:

```yaml
apiVersion: v1
kind: Pod
metadata:
  name: hostpath-demo
  namespace: storage-lab
spec:
  nodeSelector:
    kubernetes.io/hostname: k8s-node01
  volumes:
    - name: hostdata
      hostPath:
        path: /tmp/k8s-storage-lab/hostpath
        type: DirectoryOrCreate
  containers:
    - name: app
      image: nginx:alpine
      command: ["sh", "-c", "sleep 3600"]
      volumeMounts:
        - name: hostdata
          mountPath: /data
```

```bash
kubectl apply -f /tmp/storage-hostpath-1.yaml
kubectl wait --for=condition=Ready pod/hostpath-demo -n storage-lab --timeout=90s
kubectl exec -n storage-lab hostpath-demo -- sh -c 'echo node-local > /data/host.txt; cat /data/host.txt'
# 期望:node-local

kubectl delete pod hostpath-demo -n storage-lab --wait=true

# 复制 /tmp/storage-hostpath-1.yaml → /tmp/storage-hostpath-2.yaml,只改 metadata.name: hostpath-demo-2
kubectl apply -f /tmp/storage-hostpath-2.yaml
kubectl wait --for=condition=Ready pod/hostpath-demo-2 -n storage-lab --timeout=90s
kubectl exec -n storage-lab hostpath-demo-2 -- cat /data/host.txt
# 期望:node-local(删 Pod 后还在)
kubectl delete pod hostpath-demo-2 -n storage-lab --wait=true
```

**记下**:两次 `cat /data/host.txt` 都是 `node-local`。→ hostPath 数据和 Pod 生命周期解耦,但它就在 node01 的 `/tmp/k8s-storage-lab/hostpath`,不是跨节点存储。

![image-20261230151933604](assets/image-20261230151933604.png)

![image-20261230152938152](assets/image-20261230152938152.png)

> 绑定在`node01`上,哪怕pod被删除了也没关系,因为存储在节点中,新建pod绑定该卷一样能访问到

# C:PV + PVC 静态绑定(Retain)

**1) 先建 PV** —— `/tmp/storage-pv.yaml`:

```yaml
apiVersion: v1
kind: PersistentVolume
metadata:
  name: pv-storage-lab-hostpath
spec:
  capacity:
    storage: 1Gi
  accessModes:
    - ReadWriteOnce
  persistentVolumeReclaimPolicy: Retain
  storageClassName: storage-lab-manual
  hostPath:
    path: /tmp/k8s-storage-lab/pv
    type: DirectoryOrCreate
```

```bash
kubectl apply -f /tmp/storage-pv.yaml
kubectl get pv pv-storage-lab-hostpath
# 期望 STATUS=Available(CAPACITY=1Gi, ACCESS MODES=RWO, RECLAIM POLICY=Retain, STORAGECLASS=storage-lab-manual)
```

![image-20261230154828148](assets/image-20261230154828148.png)

> `status`为Availale

**2) 再建 PVC** —— `/tmp/storage-pvc.yaml`:

```yaml
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: pvc-storage-lab-hostpath
  namespace: storage-lab
spec:
  accessModes:
    - ReadWriteOnce
  storageClassName: storage-lab-manual
  resources:
    requests:
      storage: 512Mi
```

```bash
kubectl apply -f /tmp/storage-pvc.yaml
sleep 2                                      # 等 PV 控制器同步;第一次看可能还是 Pending,2-3 秒后再看
kubectl get pvc -n storage-lab
# 期望 STATUS=Bound, VOLUME=pv-storage-lab-hostpath, CAPACITY=1Gi(整个 PV 都给它,不是 512Mi)
kubectl get pv pv-storage-lab-hostpath
# 期望 STATUS=Bound, CLAIM=storage-lab/pvc-storage-lab-hostpath
```

> `storage-lab-manual` 只是匹配用的 `storageClassName` 字符串;集群里**没有**同名 StorageClass 对象,这是正常的。**先 PV、后 PVC**。

**3) 建使用 PVC 的 Pod** —— `/tmp/storage-pv-pod.yaml`:

```yaml
apiVersion: v1
kind: Pod
metadata:
  name: pv-demo
  namespace: storage-lab
spec:
  nodeSelector:
    kubernetes.io/hostname: k8s-node01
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
        claimName: pvc-storage-lab-hostpath
```

```bash
kubectl apply -f /tmp/storage-pv-pod.yaml
kubectl wait --for=condition=Ready pod/pv-demo -n storage-lab --timeout=90s
kubectl get pod pv-demo -n storage-lab -o wide      # 期望 Running on node01
kubectl exec -n storage-lab pv-demo -- sh -c 'echo pv-persisted > /data/pv.txt; cat /data/pv.txt'
# 期望:pv-persisted

kubectl delete pod pv-demo -n storage-lab --wait=true
kubectl get pvc -n storage-lab                       # 仍 Bound
kubectl get pv pv-storage-lab-hostpath               # 仍 Bound
```

![image-20261230155336670](assets/image-20261230155336670.png)

![image-20261230160303266](assets/image-20261230160303266.png)

> 哪怕被删除了依旧是Bound,因为这是集群级和命名空间级资源不受pod被删除的影响

**4) 重建 Pod(新名字)读同一 PVC:**

```bash
# 复制 /tmp/storage-pv-pod.yaml → /tmp/storage-pv-pod-2.yaml,只改 metadata.name: pv-demo-2
kubectl apply -f /tmp/storage-pv-pod-2.yaml
kubectl wait --for=condition=Ready pod/pv-demo-2 -n storage-lab --timeout=90s
kubectl exec -n storage-lab pv-demo-2 -- cat /data/pv.txt
# 期望:pv-persisted(删 Pod 后数据还在)
kubectl delete pod pv-demo-2 -n storage-lab --wait=true
```

![image-20261230160719252](assets/image-20261230160719252.png)

> 依旧能读取到对应的数据

**5) 删 PVC,看 Retain 的 Released:**

```bash
kubectl delete pvc pvc-storage-lab-hostpath -n storage-lab --wait=true
kubectl get pvc -n storage-lab                       # No resources found
kubectl get pv pv-storage-lab-hostpath               # 期望 STATUS=Released;CLAIM 仍显示旧的 storage-lab/pvc-storage-lab-hostpath
```

![image-20261230161053728](assets/image-20261230161053728.png)

> `pvc`被删除后, `pv` 处于 `released` 状态

**6) 证明数据还在 node01** —— `/tmp/storage-peek.yaml`:

```yaml
apiVersion: v1
kind: Pod
metadata:
  name: hostpath-peek
  namespace: storage-lab
spec:
  nodeSelector:
    kubernetes.io/hostname: k8s-node01
  restartPolicy: Never
  volumes:
    - name: labdir
      hostPath:
        path: /tmp/k8s-storage-lab
        type: Directory
  containers:
    - name: peek
      image: nginx:alpine
      command: ["sh", "-c", "ls -l /host/pv; echo '---'; cat /host/pv/pv.txt; sleep 3"]
      volumeMounts:
        - name: labdir
          mountPath: /host
```

```bash
kubectl apply -f /tmp/storage-peek.yaml
sleep 3
kubectl logs hostpath-peek -n storage-lab            # 期望能看到 pv.txt,内容 pv-persisted
kubectl get pod hostpath-peek -n storage-lab         # 稍后 Completed
```

![image-20261230161628264](assets/image-20261230161628264.png)

> PVC被删除之后pv存储的数据不变,还是留在原地

# 清理

### 记录 + 清理

把 A/B/C 的 YAML、关键输出(`get pods -o wide`、`get pv`/`get pvc` 各阶段、两次 `cat /data/pv.txt`、`logs hostpath-peek`、Events 如有)写进 `notes/k8s/03-存储/实验07-emptyDir-hostPath与PV-PVC静态绑定.md`;每组用自己的一句话写结论(可带"A/B/C 步骤 + 为什么"小表)。

**清理(按顺序):**

```bash
# 1) 删临时读数据的 Pod
kubectl delete pod hostpath-peek -n storage-lab --ignore-not-found

# 2) 删 Released 的 PV(Released 了才可以删;被 PVC 绑定时会被 pv-protection 拖住)
kubectl delete pv pv-storage-lab-hostpath

# 3) 清空 node01 上 /tmp/k8s-storage-lab 下内容:用 /tmp/storage-clean.yaml(见下)
```

`/tmp/storage-clean.yaml`:

```yaml
apiVersion: v1
kind: Pod
metadata:
  name: hostpath-clean
  namespace: storage-lab
spec:
  nodeSelector:
    kubernetes.io/hostname: k8s-node01
  restartPolicy: Never
  volumes:
    - name: labdir
      hostPath:
        path: /tmp/k8s-storage-lab
        type: Directory
  containers:
    - name: clean
      image: nginx:alpine
      command: ["sh", "-c", "rm -rf /host/*; echo cleaned; sleep 2"]
      volumeMounts:
        - name: labdir
          mountPath: /host
```

```bash
kubectl apply -f /tmp/storage-clean.yaml
sleep 4
kubectl get pod hostpath-clean -n storage-lab        # 期望 Completed
kubectl logs hostpath-clean -n storage-lab           # 期望 cleaned

# 4) 删 namespace 并做最终检查
kubectl delete namespace storage-lab
kubectl get ns storage-lab                           # 期望 NotFound
kubectl get pv                                       # 期望没有 pv-storage-lab-hostpath
kubectl get pvc -A | grep storage-lab || echo "no storage-lab PVC"
kubectl get storageclass                             # 应和开工时一样(今天没建 SC)
```

> 删 namespace 不会删 PV(集群级),也不会删 node01 上的 hostPath 数据(Retain);所以上面必须单独删 PV、跑 clean Pod。`/tmp/k8s-storage-lab` 这个空目录会留在 node01 上,不影响;能 ssh 到 node01 可 `sudo rm -rf /tmp/k8s-storage-lab`。

![image-20261230162501882](assets/image-20261230162501882.png)

![image-20261230162657920](assets/image-20261230162657920.png)

**和预期不一样时**:先别改别人的 PV/PVC,也别继续下一步,跑这些并保留输出:

```bash
kubectl get pods -n storage-lab -o wide
kubectl get pvc -n storage-lab
kubectl get pv
kubectl describe pv pv-storage-lab-hostpath
kubectl describe pvc pvc-storage-lab-hostpath -n storage-lab
kubectl get events -n storage-lab --sort-by=.lastTimestamp | tail -25
kubectl describe pod <出问题的Pod> -n storage-lab | tail -30
```

常见原因:PV 没先建/PVC 的 storageClassName 不一致/容量或访问模式不匹配 → PVC Pending;Pod 没钉在 node01 → hostPath 看到另一个目录;没删旧 Pod 就删 PVC → PVC 卡 Terminating(pvc-protection);PVC 还在就删 PV → PV 卡 Terminating(pv-protection);Peek Pod 已 Completed 后用 `kubectl logs`(不是 `exec`)。

> 如果 Pod 是 Running,但 `exec` 写 `/data` 报 `Permission denied`:先在 k8s-node01 上看 SELinux 状态(`getenforce`);若是 `Enforcing`,不要自己关 SELinux 或改节点,把 `kubectl describe pod` 和 `getenforce` 输出发我。

