# K8s 网络(一):Service 复习速查(2 天)

> **用在哪**:2027-01-07–01-08(Day12–13)Service 复习。配套:笔记 `笔记01-Service基础与类型.md`、`笔记02-Service数据面与排查.md`;实验 `实验01-Service类型与Endpoints.md`、`实验02-Service数据面与排查.md`。
> **顺序**:存储前半补完(1/3–1/4)→ 控制器复习(1/5–1/6)→ Service 复习(1/7–1/8)→ 再往下走。
> 官方原文:[Service](https://kubernetes.io/zh-cn/docs/concepts/services-networking/service/) · [DNS for Services and Pods](https://kubernetes.io/docs/concepts/services-networking/dns-pod-service/) · [Virtual IPs and Service Proxies](https://kubernetes.io/docs/reference/networking/virtual-ips/) · [EndpointSlices](https://kubernetes.io/docs/concepts/services-networking/endpoint-slices/)。

## 0. 两天怎么用

| 天 | 读 | 写 / 做 | 交付 |
|---|---|---|---|
| Day1 1/7 | §1–§4、§7 | 笔记01(5问)+ 实验01(ClusterIP/NodePort/Headless + Endpoints/DNS) | 笔记01 + 实验01 |
| Day2 1/8 | §5–§6、§8 | 笔记02(5问)+ 实验02(kube-proxy 模式/iptables 规则、ExternalName、LoadBalancer、排查) | 笔记02 + 实验02 |

> 先把 Day1 的 Deployment/Service 删干净再做 Day2;两天都用 `svc-lab` 命名空间,结束必须删。

## 1. Service 到底是什么

**Service 是一层稳定的 L4 访问入口**:给一组 Pod 一个固定的虚拟 IP + DNS 名,请求被转发到当前 Ready 的 Pod;Pod 删了/重建/换 IP,Service 的 IP 和名字不变。

- **selector → Endpoints/EndpointSlice**:Service 的 `spec.selector` 匹配同 namespace 的 Pod;控制面自动维护 Endpoints(旧)和 EndpointSlice(推荐,`discovery.k8s.io/v1`),里面是 Ready endpoint 的 IP:port。
- **不碰 Pod 网络命名空间**:ClusterIP 是虚拟 IP,由每个节点上的 **kube-proxy** 用 iptables/IPVS/nftables 规则把访问 VIP 的流量 DNAT 到某个 endpoint。Pod 自己只是监听端口。
- **不是负载均衡器本身**:它只是"稳定的 VIP+规则";真正的后端分发靠 kube-proxy 规则(随机/哈希等)、NodePort/LB 在节点外层。
- Service 只在同一 namespace 里选 Pod;跨 namespace 要写 FQDN 或 Service 无 selector 手动 endpoint。

## 2. Service 类型(4 种 + Headless)

| 类型 | 怎么访问 | 说明 |
|---|---|---|
| **ClusterIP**(默认) | 集群内 `svc` 名字/ClusterIP | 仅在集群内可达;Pod 用 `svc.ns.svc.cluster.local` 或短名 |
| **NodePort** | 任一节点的 `IP:nodePort` | 在 30000–32767(默认范围)开端口;每个节点都监听;是 LoadBalancer 的基础 |
| **LoadBalancer** | 云/外部 LB 的 EXTERNAL-IP | 通常 = NodePort + 云厂商 LB controller;本地集群没有 LB controller 时 EXTERNAL-IP 一直 `<pending>` |
| **ExternalName** | DNS CNAME 到外部域名 | **没有 ClusterIP、不转发流量**;只在 DNS 层返回 CNAME,需 DNS 能解析 |
| **Headless**(`clusterIP: None`) | DNS 返回所有 Pod IP | 不做 VIP 转发;每个 Pod 有稳定 DNS(StatefulSet 用);`web-headless` 的 DNS 返回多个 A 记录 |

- **端口字段**:`port` = Service 端口;`targetPort` = 容器上的端口(不写默认等于 `port`);`nodePort` = NodePort 端口;`protocol` 默认 TCP;多端口时每个端口要 `name`。
- **sessionAffinity**:默认 `None`(每个请求独立分发);`ClientIP` 按客户端 IP 粘性,`sessionAffinityConfig.clientIP.timeoutSeconds` 默认 10800 秒。
- **externalTrafficPolicy**(仅 NodePort/LoadBalancer):`Cluster`(默认,流量可再转给任意节点上的 endpoint,会 SNAT、源 IP 可能丢失)/ `Local`(只发给本节点上的 endpoint,保留源 IP;本节点没有 endpoint 时丢包)。
- **internalTrafficPolicy**(ClusterIP):`Cluster`(默认)/`Local`(只发给本节点 endpoint)。

## 3. Endpoints / EndpointSlice 与"无 selector 的 Service"

- Endpoints(旧对象)与 EndpointSlice(推荐)都是由 Service selector 自动生成的;EndpointSlice 默认每片最多 100 个 endpoint(可改),label `kubernetes.io/service-name=<svc>`。
- 只有 **Ready** 的 Pod 才会进 EndpointSlice(默认);`publishNotReadyAddresses: true` 可强制发布未 Ready 的地址。
- **无 selector 的 Service**:不自动生成 EndpointSlice;需要手工创建 EndpointSlice(或旧 Endpoints),label `kubernetes.io/service-name` 对上 Service;常见于把外部数据库/自建服务接进 Service 体系(也可直接建 `type: ExternalName`)。
- 查:`kubectl -n <ns> get endpoints <svc>`、`kubectl -n <ns> get endpointslices -l kubernetes.io/service-name=<svc>`、`kubectl -n <ns> describe svc <svc>`。
- **坑**:Pod 不 Ready → 没 endpoint → 访问 Service 超时/连接拒绝;Service selector 写错/namespace 不对 → Endpoints 为空;NodePort 端口冲突 → Service 建不起来。

## 4. DNS:集群里怎么解析 Service

- 普通 ClusterIP Service:`<svc>.<ns>.svc.cluster.local` → Service 的 ClusterIP;同 namespace 可直接用 `<svc>`。
- Headless:`<svc>.<ns>.svc.cluster.local` → 一组 Pod IP;Pod 级 DNS:`<pod-hostname>.<svc>.<ns>.svc.cluster.local`(StatefulSet 的稳定 DNS 就是这样)。
- ExternalName:`<svc>.<ns>.svc.cluster.local` → CNAME 外部域名(不返回 ClusterIP)。
- Pod 里默认 `resolv.conf` 有 search 域(`<ns>.svc.cluster.local svc.cluster.local cluster.local`),所以短名可用;跨 namespace 用 FQDN。
- 测试:`kubectl -n svc-lab exec client -- nslookup web`、`nslookup web.svc-lab.svc.cluster.local`、`wget -qO- http://web.svc-lab.svc.cluster.local`。

## 5. kube-proxy 与数据面(复习重点)

- kube-proxy 通常以 DaemonSet 跑在每个节点(kube-system);每个节点上都有把 Service VIP → 后端 endpoint 的转发规则。
- 常见 mode:
  - **iptables**:规则链 `KUBE-SERVICES`、`KUBE-SVC-*`、`KUBE-SEP-*`;按条件 DNAT 到某个 endpoint;默认随机选后端。
  - **IPVS**:内核 L4 负载均衡,`ipvsadm -Ln` 可看;支持调度算法。
  - **nftables**:较新版本才有(具体版本以官方/实际为准)。
  - `kubectl -n kube-system get ds kube-proxy -o jsonpath='{.spec.template.spec.containers[0].args}'` / `kubectl -n kube-system logs <kube-proxy-pod>` 看实际 mode。
- 在节点上观察(只读,别改规则):
  - `CIP=$(kubectl -n svc-lab get svc web -o jsonpath='{.spec.clusterIP}')`
  - `sudo iptables-save -t nat | grep -i "$CIP" | head` 或 `sudo ipvsadm -Ln | grep -A3 "$CIP"`(mode 对应,命令不存在/看不到就跳过,记录 mode 即可)。
- 排查顺序:① Service 的 selector 对得上 Pod 吗?② `get endpointslices` 有没有 Ready endpoint?③ Pod 端口和 `targetPort` 对得上吗?④ DNS 解析对不对?⑤ 从 `kubectl -n <ns> exec client -- wget http://<svc>:<port>` 测试;⑥ 看 kube-proxy 日志 / node 规则;⑦ NetworkPolicy 有没有拦(后面网络策略学)。
- 安全视角:Service 只是 L4 入口,不是安全边界;ClusterIP 在集群内默认可达;NodePort 在每个节点暴露端口;LoadBalancer 对外;暴露攻击面要结合 NetworkPolicy / 防火墙 / Ingress;`ExternalName` 只是 DNS,别误以为它做了流量代理。

## 6. 对照:典型问题怎么选(口述版)

| 需求 | 选 |
|---|---|
| 集群内稳定访问一组无状态 Pod | ClusterIP Service |
| 集群外临时访问(测试) | NodePort |
| 云上正式对外 | LoadBalancer Service(或 Ingress/Gateway) |
| 把外部域名作为集群内 DNS 名访问 | ExternalName |
| StatefulSet 每个 Pod 要有稳定 DNS | Headless Service(`clusterIP: None`) |
| 外部数据库手动接入 | 无 selector 的 Service + 手工 EndpointSlice(或 ExternalName) |

## 7. 实验 01(Day1 1/7,约 90min):ClusterIP / NodePort / Headless + Endpoints + DNS

**前置自检**:`kubectl get ns svc-lab` 期望 NotFound(若存在先删);三台节点 Ready;`git status --short` 干净;30080 没被别的 Service 占用(`kubectl get svc -A | grep 30080` 应无输出;有就换一个,比如 30081)。

`svc-demo.yaml`:

```yaml
apiVersion: v1
kind: Namespace
metadata:
  name: svc-lab
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: web
  namespace: svc-lab
spec:
  replicas: 3
  selector:
    matchLabels:
      app: web
  template:
    metadata:
      labels:
        app: web
    spec:
      containers:
        - name: nginx
          image: nginx:alpine
          ports:
            - containerPort: 80
---
apiVersion: v1
kind: Pod
metadata:
  name: client
  namespace: svc-lab
spec:
  containers:
    - name: client
      image: nginx:alpine
      command: ["sleep", "3600"]
---
apiVersion: v1
kind: Service
metadata:
  name: web
  namespace: svc-lab
spec:
  selector:
    app: web
  ports:
    - name: http
      port: 80
      targetPort: 80
      protocol: TCP
---
apiVersion: v1
kind: Service
metadata:
  name: web-np
  namespace: svc-lab
spec:
  type: NodePort
  selector:
    app: web
  ports:
    - name: http
      port: 80
      targetPort: 80
      nodePort: 30080
      protocol: TCP
---
apiVersion: v1
kind: Service
metadata:
  name: web-headless
  namespace: svc-lab
spec:
  clusterIP: None
  selector:
    app: web
  ports:
    - name: http
      port: 80
      targetPort: 80
```

```bash
kubectl apply -f svc-demo.yaml
kubectl -n svc-lab rollout status deployment/web --timeout=120s
kubectl -n svc-lab wait --for=condition=Ready pod/client --timeout=120s
kubectl -n svc-lab get pods -o wide --show-labels
kubectl -n svc-lab get svc
kubectl -n svc-lab get endpoints
kubectl -n svc-lab get endpointslices
```

**A. 应看到**:
- 3 个 `web-*` Pod Running + 1 个 `client` Pod Running;
- `svc/web` 有 ClusterIP(如 `10.96.x.x`),`svc/web-np` TYPE NodePort(有 PORT 80:30080/TCP、ClusterIP),`svc/web-headless` CLUSTER-IP 为 `None`;
- `endpoints/web`、`endpoints/web-np`、`endpoints/web-headless` 各列出 3 个 Pod IP:80;`endpointslices` 里每个 Service 一条/多条 slice,`ENDPOINTS` 显示 3 个 `IP:80`(Ready)。

**B. ClusterIP 访问 + DNS 解析(从 client Pod 里)**

```bash
kubectl -n svc-lab exec client -- sh -c 'wget -qO- http://web.svc-lab.svc.cluster.local | head -3'
kubectl -n svc-lab exec client -- nslookup web.svc-lab.svc.cluster.local
kubectl -n svc-lab exec client -- sh -c 'wget -qO- http://web | head -3'
```

**应看到**:`wget` 返回 nginx 欢迎页的 HTML 前几行(包含 `Welcome to nginx!` 或 `nginx` 字样);`nslookup` 返回 `web.svc-lab.svc.cluster.local` 对应的是 Service 的 **ClusterIP**(不是 Pod IP);短名 `web` 在同 namespace 的 Pod 里也能解析/访问。

**C. NodePort 访问(从节点 shell,不是从 Pod 里)**

```bash
# 在任一节点的终端(VM shell)执行:
curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:30080
# 期望输出 200(说明本节点的 30080 已转发到后端 nginx)
kubectl -n svc-lab get svc web-np
```

**应看到**:`200`;`web-np` 的 PORT 列 `80:30080/TCP`。**从其他节点用该节点 IP:30080 也应能访问**(注意 VM 防火墙/安全组如果拦了,先在节点本机测;不要改集群网络)。

**D. Headless:看 Pod IP 直接出现在 DNS**

```bash
kubectl -n svc-lab get svc web-headless
kubectl -n svc-lab get endpointslices -l kubernetes.io/service-name=web-headless
kubectl -n svc-lab exec client -- nslookup web-headless.svc-lab.svc.cluster.local
```

**应看到**:Service 的 CLUSTER-IP 是 `None`;EndpointSlice 里 3 个 endpoint(Ready);`nslookup` 返回 **多个 Pod IP**(数量以就绪 Pod 数为准,通常 3 个),而不是一个 ClusterIP。这就是 Headless 和普通 ClusterIP 的核心区别。

**E. 清理**

```bash
kubectl delete namespace svc-lab
kubectl get ns svc-lab        # 期望 NotFound
```

**记录**:每组命令 + 关键真实输出 + 一句自己的结论 → `实验01-Service类型与Endpoints.md`。
**异常先停**:Pod 起不来 → describe Pod(镜像/调度);Service 没有 endpoints → `kubectl -n svc-lab get pods --show-labels` 看 label 是否是 app=web,namespace 是否一致,Pod 是否 Ready;NodePort 连不上 → 先在节点本机 `curl 127.0.0.1:30080` 排除防火墙;`wget` 不在客户端 → 用 `kubectl -n svc-lab exec client -- sh -c 'which wget curl'` 看有什么(nginx:alpine 一般有 wget);拿不准发我输出。

## 8. 实验 02(Day2 1/8,约 90min):数据面观察 + ExternalName + LoadBalancer

**前置**:1/7 的 `svc-lab` 已删;重新建 namespace + Deployment `web` + Pod `client`(复用 §7 的 `svc-demo.yaml` 里前三个对象即可;Service 也重建 `web` 方便观察)。`kubectl apply -f svc-demo.yaml` 即可(包含 web/NodePort/Headless,不冲突);等 `rollout status` 和 client Ready。

**A. 看 kube-proxy 模式(只读)**

```bash
kubectl -n kube-system get pods -l k8s-app=kube-proxy -o wide
kubectl -n kube-system get ds kube-proxy -o jsonpath='{.spec.template.spec.containers[0].args}'; echo
kubectl -n kube-system logs ds/kube-proxy --tail=30 | grep -i -E 'mode|proxy' || true
```

**应看到**:kube-proxy Pod 在每台节点上 Running;日志/参数里能看到实际 mode(`iptables`、`ipvs` 或 `nftables` 之一);**把这个 mode 记到实验记录里**(不同 mode,下面看规则的命令不同)。

**B. 看 Service VIP 的转发规则(在任一节点 shell;只读)**

```bash
CIP=$(kubectl -n svc-lab get svc web -o jsonpath='{.spec.clusterIP}')
echo "ClusterIP=$CIP"
sudo iptables-save -t nat | grep -i "$CIP" | head        # iptables mode
# 若 mode=ipvs(或 iptables 看不到):
# sudo ipvsadm -Ln | grep -A3 "$CIP"
# 若 mode=nftables:
# sudo nft list ruleset | grep -i "$CIP" | head
```

**应看到**(以实际 mode 为准):iptables 下有 `KUBE-SERVICES` 里匹配该 ClusterIP 的规则、指向 `KUBE-SVC-...` 链;IPVS 下能看到 VIP 和 RealServer;nftables 下有对应 ip daddr 规则。**看不到就记录当前 mode + 命令输出,不追、不改规则**(不同发行版/iptables 版本路径不同也正常)。

**C. ExternalName:只有 DNS,不代理流量**

`externalname.yaml`:

```yaml
apiVersion: v1
kind: Service
metadata:
  name: ext
  namespace: svc-lab
spec:
  type: ExternalName
  externalName: example.com
```

```bash
kubectl apply -f externalname.yaml
kubectl -n svc-lab get svc ext
kubectl -n svc-lab get endpointslices -l kubernetes.io/service-name=ext
kubectl -n svc-lab exec client -- nslookup ext.svc-lab.svc.cluster.local || true
```

**应看到**:`ext` 的 TYPE 是 ExternalName,CLUSTER-IP 为 `<none>`,EXTERNAL-IP 是 `example.com`;没有 EndpointSlice;`nslookup` 显示 canonical name = `example.com`(如果集群 DNS 能访问上游解析;不通也没关系,记录输出即可)。说明 ExternalName 只是返回 CNAME,**没有代理/转发**;真正连不连得上取决于外部域名/网络。

**D. LoadBalancer:本地集群没有 LB controller → EXTERNAL-IP pending**

`weblb.yaml`:

```yaml
apiVersion: v1
kind: Service
metadata:
  name: web-lb
  namespace: svc-lab
spec:
  type: LoadBalancer
  selector:
    app: web
  ports:
    - name: http
      port: 80
      targetPort: 80
```

```bash
kubectl apply -f weblb.yaml
kubectl -n svc-lab get svc web-lb
# 等 10–20s 再看,期望 EXTERNAL-IP 仍 <pending>;本地没有云 LB controller 是正常现象
```

**应看到**:TYPE LoadBalancer,EXTERNAL-IP `<pending>`(可能一直没有);PORT 80:3xxxx/TCP(NodePort 也会分配);ClusterIP 有值,集群内仍可通过 ClusterIP/DNS 访问它。**这不是出错**:要 EXTERNAL-IP 需要云 LB controller 或 MetalLB 之类的实现(现在不装)。

**E. 清理**

```bash
kubectl delete namespace svc-lab
kubectl get ns svc-lab                         # NotFound
kubectl get svc -A | grep -E '30080|web-lb' || echo "no svc-lab svc left"
```

**记录**:mode、规则输出、ExternalName 的 DNS 输出、LoadBalancer pending 截图/输出 → `实验02-Service数据面与排查.md`。

**异常先停**:`iptables-save`/`ipvsadm` 命令不存在 → 记录即可,别安装/改规则;`nslookup` 卡住 → Ctrl+C,记录即可;Pod 起不来 → describe;其他不动。

## 9. 自测 10 问(先合上速查写,再对答案)

**Day1(5 题)**
1. Service 的 selector 选的是谁?Endpoints/EndpointSlice 里放的是什么?Pod 不 Ready 会怎样?
2. ClusterIP、NodePort、LoadBalancer、ExternalName 四种类型分别在什么层工作?各自什么时候用?
3. `port`、`targetPort`、`nodePort` 分别是什么?Headless Service 怎么声明?它的 DNS 返回什么?
4. Service 的 DNS 短名和 FQDN 分别怎么用?Headless 的 Pod DNS 是什么形式?
5. 为什么没有 selector 的 Service 需要手工 EndpointSlice?

**Day2(5 题)**
6. kube-proxy 在 Service 里起什么作用?常见 mode 有哪些?怎么确认你集群用哪个?
7. 请求到 ClusterIP 后,数据面大致怎么到某个 Pod?iptables 模式里 `KUBE-SERVICES`/`KUBE-SVC-*`/`KUBE-SEP-*` 各是什么?
8. `externalTrafficPolicy: Cluster` 与 `Local` 的区别?`internalTrafficPolicy` 呢?
9. LoadBalancer 类型在本地集群显示 `<pending>` 是为什么?ExternalName 会做流量代理吗?
10. 访问 Service 失败,按什么顺序排查?至少说出 4 个可能原因。

## 10. 参考答案(先自己写完再看)

1. selector 匹配**同 namespace**的 Pod;Endpoints/EndpointSlice 放被选中的、默认 Ready 的 Pod 的 IP:port;Pod 不 Ready 时一般不进 EndpointSlice(除非 `publishNotReadyAddresses: true`),访问可能超时/拒绝。
2. ClusterIP:集群内虚拟 IP(四层转发);NodePort:每个节点上开端口(L4);LoadBalancer:通常 NodePort + 云/外部 LB,提供 EXTERNAL-IP(L4);ExternalName:DNS CNAME,不代理流量。ClusterIP 用于集群内稳定访问;NodePort 用于测试/临时外部访问;LoadBalancer 用于云上正式对外;ExternalName 用于把外部域名映射成集群内 DNS 名。
3. `port` 是 Service 对外端口;`targetPort` 是容器上实际监听端口(不写=port);`nodePort` 是节点上暴露的端口(默认 30000–32767 范围);Headless 写 `clusterIP: None`;DNS 返回所有 Ready Pod 的 IP(一组 A 记录),不是单个 ClusterIP。
4. 同 namespace 可用短名 `<svc>(.<ns>.svc.cluster.local 也可)`,跨 namespace 用 FQDN `<svc>.<ns>.svc.cluster.local`;Headless 的 Pod 级 DNS 是 `<pod-hostname>.<svc>.<ns>.svc.cluster.local`(StatefulSet 的 Pod 名/主机名固定才有意义)。
5. 没有 selector 时控制面不知道 Endpoints 应该来自哪些 Pod,不会自动生成;要手工创建 EndpointSlice(或旧 Endpoints)并打 `kubernetes.io/service-name: <svc>` label 来把地址和 Service 关联起来。
6. kube-proxy 在每个节点上把 Service VIP 的流量按规则 DNAT/转发到后端 endpoint;常见 mode:iptables、IPVS、nftables(较新版本),还有 Windows 的 kernelspace/winkernel 等。看 DaemonSet 参数或 Pod 日志里的 `Using ... proxy mode` / 配置 mode;记录实际值即可。
7. Pod 访问 ClusterIP → 节点上的 kube-proxy 规则匹配目的 IP:port → DNAT 到某个 Ready endpoint 的 Pod IP:port → 到达该 Pod。iptables:`KUBE-SERVICES` 是入口规则(匹配 ClusterIP),`KUBE-SVC-*` 负责按概率选择后端,`KUBE-SEP-*` 做具体 DNAT;每个节点都有。
8. `externalTrafficPolicy`:Cluster(默认)可把流量转到任意节点上的 endpoint,可能 SNAT、源 IP 丢失;Local 只发给本节点上的 endpoint,保留源 IP,本节点无 endpoint 则丢弃。`internalTrafficPolicy`:Cluster(默认)或 Local(只给本节点 endpoint),用于集群内 ClusterIP 访问。
9. LoadBalancer 需要云厂商的 LB controller(或 MetalLB 等实现)为它分配/创建负载均衡器并回填 EXTERNAL-IP;本地 kubeadm 集群没有这个 controller,所以一直 `<pending>`,不是 Service 坏了;ClusterIP/NodePort 仍可用。ExternalName **不代理流量**,只在 DNS 返回 CNAME。
10. ①看 Service selector/namespace 是否匹配到 Pod(`kubectl get pods --show-labels`、`get endpointslices`);②看 Pod 是否 Ready、targetPort 是否对;③从 Pod 内测 DNS(`nslookup`)和直连 ClusterIP/名字(`wget`);④看 kube-proxy mode/日志/节点 iptables 或 ipvs 规则;⑤看是否是 NodePort/LoadBalancer 类型/外部网络/防火墙问题;⑥后面学了 NetworkPolicy 也要检查是否被策略拦截。

## 11. 官方文档

- Service:https://kubernetes.io/zh-cn/docs/concepts/services-networking/service/
- EndpointSlices:https://kubernetes.io/docs/concepts/services-networking/endpoint-slices/
- DNS for Services and Pods:https://kubernetes.io/docs/concepts/services-networking/dns-pod-service/
- Virtual IPs and Service Proxies(kube-proxy / iptables / IPVS):https://kubernetes.io/docs/reference/networking/virtual-ips/
- Headless Services(在同一 Service 页内)

> 以上核对自 Kubernetes 官方文档(2026-12 抓取);不同版本细节(如 nftables mode、sessionAffinity 默认值)以 `kubectl explain`/实际集群为准,拿不准先停、先发我。
