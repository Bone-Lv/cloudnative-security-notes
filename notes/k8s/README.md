# K8s 笔记目录

> 2026-12-24 建立,2027-01-03 更新。规则:**先按主题分文件夹**;主题内用 `笔记NN-主题.md`(知识)、`实验NN-主题.md`(实验)、`K8s<主题><NN>-<标题>-速查.md`(速查,NN 与同主题学习顺序一致)。不要按日期/天数字堆文件。
> 图片统一放 [`assets/`](assets/);子目录里的文章用 `../assets/图片名` 引用。

## 目录(按学习顺序)

### 01-集群与kubeadm
| 文件 | 内容 |
|---|---|
| [kubeadm流程回溯.md](01-集群与kubeadm/kubeadm流程回溯.md) | `kubeadm init` 做了哪些事 + 现有集群里的证据(证书 / manifests / kubeconfig / token / kubelet / CoreDNS / CNI) |

### 02-调度器
| 类别 | 文件 |
|---|---|
| 知识笔记 | [笔记01-调度器基础.md](02-调度器/笔记01-调度器基础.md) · [笔记02-污点与容忍.md](02-调度器/笔记02-污点与容忍.md) · [笔记03-Pod亲和与反亲和.md](02-调度器/笔记03-Pod亲和与反亲和.md) · [笔记04-拓扑分布约束.md](02-调度器/笔记04-拓扑分布约束.md) · [笔记05-优先级与抢占.md](02-调度器/笔记05-优先级与抢占.md) · [笔记06-调度框架与扩展点.md](02-调度器/笔记06-调度框架与扩展点.md.md) |
| 速查 | [02-污点容忍与节点亲和](02-调度器/K8s调度02-污点容忍与节点亲和-速查.md) · [03-Pod亲和反亲和](02-调度器/K8s调度03-Pod亲和反亲和-速查.md) · [04-拓扑分布约束](02-调度器/K8s调度04-拓扑分布约束-速查.md) · [05-优先级与抢占](02-调度器/K8s调度05-优先级与抢占-速查.md) · [06-调度框架与收口](02-调度器/K8s调度06-调度框架与收口-速查.md) |
| 实验 | [01-nodeSelector与Pending](02-调度器/实验01-nodeSelector与Pending.md) · [02-污点与容忍](02-调度器/实验02-污点与容忍.md) · [03-节点亲和性](02-调度器/实验03-节点亲和性.md) · [04-Pod亲和与反亲和](02-调度器/实验04-Pod亲和与反亲和.md) · [05-拓扑分布约束](02-调度器/实验05-拓扑分布约束.md) · [06-优先级与抢占](02-调度器/实验06-优先级与抢占.md) |

### 03-存储
| 类别 | 文件 |
|---|---|
| 知识笔记 | [笔记01-存储基础与PV-PVC静态绑定.md](03-存储/笔记01-存储基础与PV-PVC静态绑定.md) · [笔记02-StorageClass与动态供给.md](03-存储/笔记02-StorageClass与动态供给.md) |
| 速查 | [01-基础与PV-PVC静态绑定](03-存储/K8s存储01-基础与PV-PVC静态绑定-速查.md) · [02-StorageClass与动态供给](03-存储/K8s存储02-StorageClass与动态供给-速查.md) |
| 实验 | [01-emptyDir/hostPath与PV-PVC静态绑定](03-存储/实验01-emptyDir-hostPath与PV-PVC静态绑定.md) · [02-StorageClass与动态供给](03-存储/实验02-StorageClass与动态供给.md) |
| 补存储前半(1/3–1/4) | 速查:[03-Volume类型与配置卷](03-存储/K8s存储03-Volume类型与配置卷-速查.md) · [04-NFS与localPV-CSI](03-存储/K8s存储04-NFS与localPV-CSI-速查.md);待写:`笔记03-Volume类型与配置卷.md`、`笔记04-NFS与localPV-CSI.md`、`实验03-ConfigMap与Secret配置卷.md`、`实验04-localPV与nodeAffinity.md` |

### 04-工作负载控制器
| 类别 | 文件 |
|---|---|
| 速查 | [K8s控制器01-工作负载控制器-速查.md](04-工作负载控制器/K8s控制器01-工作负载控制器-速查.md) |
| 复习笔记/实验 | 待写(1/5–1/6,排在存储补完之后):`笔记01-控制器模式与Deployment.md`、`笔记02-StatefulSet与批处理控制器.md`、`实验01-Deployment滚动更新与回滚.md`、`实验02-StatefulSet与Job-CronJob.md` |

### 05-网络
| 类别 | 文件 |
|---|---|
| 速查 | [K8s网络01-Service-速查.md](05-网络/K8s网络01-Service-速查.md)(Service 复习 2 天,1/7–1/8) |
| 待写 | `笔记01-Service基础与类型.md`、`笔记02-Service数据面与排查.md`、`实验01-Service类型与Endpoints.md`、`实验02-Service数据面与排查.md`;后面 CNI/Calico/Ingress/NetworkPolicy(寒 W2)继续放这里 |

### 以后的主题(还没写,先占好编号)
- `06-RBAC与准入控制/` — 证书、SA、RBAC、Kyverno(寒 W3)
- `07-安全专题/` — 基线、镜像/供应链、运行时安全等(阶段 2)

## 命名约定(速查)

- 知识笔记:`笔记NN-主题.md`;实验:`实验NN-主题.md`;速查:`K8s<主题><NN>-<标题>-速查.md`。
- 例:`K8s存储02-StorageClass与动态供给-速查.md`、`K8s调度05-优先级与抢占-速查.md`。
- 速查与同主题的学习序号对齐(调度 02–06 对应笔记 02–06;存储 01–02 对应笔记 01–02);`plan/速查/` 保留同名副本,方便每天照着做。
- 非笔记类教程(Typora、VS Code Remote-SSH、Mermaid 等)留在 `plan/速查/`,**不进本仓库**。
- 一个实验一份记录:YAML/命令 + 真实输出/截图 + **一句话结论(看到了什么、为什么)**。
- 截图统一放 `assets/`;移动文章后记得把 `assets/...` 改成 `../assets/...`。

## 当前进度(2027-01-02 自报)

- [x] 3 节点 kubeadm 集群(旧环境复用;已打快照)
- [x] 调度器基础 + 进阶:污点容忍 / 节点亲和 / Pod 亲和反亲和 / 拓扑分布 / 优先级抢占 / 调度框架(笔记 01–06、实验 01–06)
- [x] 存储:emptyDir/hostPath、PV/PVC 静态绑定、StorageClass + local-path 动态供给(笔记 01–02、实验 01–02);保留 local-path 插件
- [ ] 存储前半补课:Day1 Volume 类型与配置卷(1/3);Day2 NFS/local PV/CSI/ephemeral(1/4)
- [ ] 控制器复习(排在存储之后):Day1 控制器模式 + Deployment/ReplicaSet(1/5);Day2 StatefulSet/DaemonSet/Job/CronJob(1/6)
- [ ] Service 复习(排在控制器之后):1/7–1/8

## 相关

- 计划:`D:\DSH\workspace\plan\计划\云原生安全路线图-大二学年.md` §3.7 / §4.2(在 plan 工作区,不在本仓库)
- 每日任务:`D:\DSH\workspace\plan\今日.md`(在 plan 工作区)
- 自测:`D:\DSH\workspace\plan\K8S自测\README.md`(在 plan 工作区)
- Go/HTTP 笔记:[notes/go/README.md](../go/README.md)
