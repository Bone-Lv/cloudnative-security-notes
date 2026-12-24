# 实验A:指定节点的 Pod 一定被分到该节点

```bash
cat > /tmp/sched-node.yaml <<'Ecat > /tmp/sched-node.yaml <<'EOF'
apiVersion: v1
kind: Pod
metadata:
  name: sched-nodeselector
  namespace: sched-lab
spec:
  nodeSelector:
    kubernetes.io/hostname: k8s-node01
  containers:
    - name: app
      image: nginx:alpine
EOF
kubectl apply -f /tmp/sched-node.yaml
kubectl get pod -n sched-lab -o wide -w      # 等到 Running,看 NODE 是不是 <WORKER>;Ctrl+C
kubectl get pod sched-nodeselector -n sched-lab -o jsonpath='{.spec.nodeName}{"\n"}'
```

## 完整输出

![image-20261224134439772](../assets/image-20261224134439772.png)

# **实验 B:nodeSelector 匹配不上 → Pending + 事件**

```bash
cat > /tmp/sched-pending.yaml <<'EOF'
apiVersion: v1
kind: Pod
metadata:
  name: sched-pending
  namespace: sched-lab
spec:
  nodeSelector:
    disktype: hdd          # 节点上没有这个 label
  containers:
    - name: app
      image: nginx:alpine
EOF
kubectl apply -f /tmp/sched-pending.yaml
kubectl get pod -n sched-lab -o wide
kubectl describe pod sched-pending -n sched-lab | tail -25
```

## 完整输出

![image-20261224134506572](../assets/image-20261224134506572.png)

![image-20261224134256894](../assets/image-20261224134256894.png)

> 最后一条命令最重要的地方就是这一块,没有相同的字段匹配