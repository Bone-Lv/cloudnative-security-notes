# kubeadm做了什么事

1. `预检`,关闭swap分区等前置检查
2. 生产CA和各个组件的证书 ->`/etc/kubernetes/pki`
3. 生成kubeconfig(admin/kubelet/controller-manager/scheduler 等)
4. 写控制面`静态pod`清单 -> /etc/kubernetes/manifests/(apiserver,controller-manager,scheduler,etcd)
5. 写 kubectl 配置,装 kubectl/kube-proxy,(**生成Bootstrap token 给kubeadm join用**)
6. 装 CoreDns/kube-proxy; CNI 要自己装; worker用`kubeadm join`加入

# 当前集群能看到的东西

- `/etc/kubernetes/pki`下的证书
- `kube config`可查询配置
- `/etc/kubernetes/manifests/`(apiserver,controller-manager,scheduler,etcd)可查询他们的yaml文件
- `sudo kubeadm token list`可查看token
- `kubectl config view --minify -o jsonpath='{.clusters[0].cluster.server}{"\n"}'`查看d