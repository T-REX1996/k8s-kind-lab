#!/usr/bin/env bash
# kubeadm のノードの前提の設定（段階 1 の A、ステップ 2〜5）。
# control-plane で手で実行して理解した内容を、そのままスクリプトにしたもの。
# 使い方（ノードの中で）: bash prep-node.sh
set -euo pipefail # 途中で失敗したら、そこで止める

K8S_MINOR="v1.37"
K8S_PKG="1.37.3-1.1" # 全ノードで同じ版にする
PAUSE_OLD="registry.k8s.io/pause:3.10.1"
PAUSE_NEW="registry.k8s.io/pause:3.10.2" # kubeadm config images list の版に合わせる

echo "== 2. カーネルモジュール =="
printf 'overlay\nbr_netfilter\n' | sudo tee /etc/modules-load.d/k8s.conf
sudo modprobe overlay
sudo modprobe br_netfilter

echo "== 3. sysctl =="
sudo tee /etc/sysctl.d/k8s.conf <<EOF
net.bridge.bridge-nf-call-iptables  = 1
net.bridge.bridge-nf-call-ip6tables = 1
net.ipv4.ip_forward                 = 1
EOF
sudo sysctl --system >/dev/null

echo "== 4. containerd =="
sudo apt-get update
sudo apt-get install -y containerd
sudo mkdir -p /etc/containerd
containerd config default | sudo tee /etc/containerd/config.toml >/dev/null
sudo sed -i 's/SystemdCgroup = false/SystemdCgroup = true/' /etc/containerd/config.toml
sudo sed -i "s#${PAUSE_OLD}#${PAUSE_NEW}#" /etc/containerd/config.toml
sudo systemctl restart containerd

echo "== 5. kubeadm, kubelet, kubectl =="
sudo apt-get install -y apt-transport-https ca-certificates curl gpg
sudo mkdir -p -m 755 /etc/apt/keyrings
curl -fsSL "https://pkgs.k8s.io/core:/stable:/${K8S_MINOR}/deb/Release.key" |
  sudo gpg --dearmor --yes -o /etc/apt/keyrings/kubernetes-apt-keyring.gpg
echo "deb [signed-by=/etc/apt/keyrings/kubernetes-apt-keyring.gpg] https://pkgs.k8s.io/core:/stable:/${K8S_MINOR}/deb/ /" |
  sudo tee /etc/apt/sources.list.d/kubernetes.list
sudo apt-get update
sudo apt-get install -y "kubelet=${K8S_PKG}" "kubeadm=${K8S_PKG}" "kubectl=${K8S_PKG}"
sudo apt-mark hold kubelet kubeadm kubectl

echo "== 確認 =="
lsmod | grep -E "^(overlay|br_netfilter)"
sysctl net.ipv4.ip_forward
containerd --version
sudo containerd config dump | grep -E "SystemdCgroup|sandbox = "
systemctl is-active containerd
kubeadm version -o short
apt-mark showhold
