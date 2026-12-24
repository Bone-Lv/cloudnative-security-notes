# K8s 笔记目录

> 2026-12-24 建立。规则:**先按主题分文件夹,再在主题里放"主笔记 + 实验"**;不要按日期/天数字堆文件,以后多起来也能一眼找到。
> 图片统一放 [`assets/`](assets/),子目录里的文章用 `../assets/图片名` 引用。

## 目录(按学习顺序,以后有空主题再补文件)

### 01-集群与kubeadm
| 文件 | 内容 |
|---|---|
| [kubeadm流程回溯.md](01-集群与kubeadm/kubeadm流程回溯.md) | `kubeadm init` 做了哪些事 + 在现有集群里对应的证据(证书 / manifests / kubeconfig / token / kubelet / CoreDNS / CNI) |

### 02-调度器
| 文件 | 内容 |
|---|---|
| [调度器基础.md](02-调度器/调度器基础.md) | 控制面/节点组件;调度器 watch → 过滤 → 打分 → 绑定;5 个自测问题与答案 |
| [实验01-nodeSelector与Pending.md](02-调度器/实验01-nodeSelector与Pending.md) | 实验 A:nodeSelector 指定节点;实验 B:nodeSelector 匹配不上 → Pending + Event |

### 以后的主题(还没写,先占好编号)
- `03-存储/` — PV/PVC/StorageClass、三种存储生命周期(前置 3)
- `04-网络/` — Service/CNI/Calico/Ingress/NetworkPolicy(寒 W2)
- `05-RBAC与准入控制/` — 证书、SA、RBAC、Kyverno(寒 W3)
- `06-安全专题/` — 基线、镜像/供应链、运行时安全等(阶段 2)

## 命名约定

- 主题文件夹用两位编号 + 中文名:`01-集群与kubeadm`、`02-调度器`……
- 每个主题:一个 `主题基础.md`(可长期追加) + 实验用 `实验NN-简短名字.md`(例:实验01-nodeSelector与Pending.md)。
- 不再用 `前置Day1-...`、`2026-12-24-...` 这类"按天/按阶段"的前缀;阶段变化后再看目录,文件不用改名。
- 一个实验一份记录:YAML/命令 + 真实输出/截图 + **一句话结论(看到了什么、为什么)**。
- 截图统一放 `assets/`;移动文章后记得把 `assets/...` 改成 `../assets/...`。

## 当前进度(2026-12-24)

- [x] 已有 3 节点 kubeadm 集群(旧环境,复用;已打快照)
- [x] `kubeadm init` 流程回溯 + 集群体检
- [x] 调度器基础:架构、watch、过滤、打分、绑定
- [x] 调度实验 1:nodeSelector / Pending 事件
- [ ] 调度实验 2:污点与容忍(taint/toleration)
- [ ] 调度实验 3:节点亲和 / Pod 亲和(反亲和)(下一天)
- [ ] 存储后半(PV/PVC/StorageClass)

## 相关

- 计划:`D:\DSH\workspace\plan\计划\云原生安全路线图-大二学年.md` §3.7 / §4.3(在 plan 工作区,不在本仓库)
- 自测:`D:\DSH\workspace\plan\K8S自测\README.md`(在 plan 工作区)
- Go/HTTP 笔记:[notes/go/README.md](../go/README.md)
