# cluster/

kubeadm で 3 台のクラスタを作るためのファイルと手順。
VM とネットワークは [terraform/](../terraform/README.md) で作る。

```
cluster/
├── prep-node.sh               全ノード共通の準備（モジュール、sysctl、containerd、kubeadm など）
└── calico/custom-resources.yaml  Calico の導入の指示（VXLAN）
```

## 作る順番

| 順 | 実行する場所 | すること |
|---|---|---|
| 1 | 全ノード | `bash prep-node.sh` |
| 2 | control-plane | `sudo kubeadm init --kubernetes-version v1.37.3 --pod-network-cidr=192.168.0.0/16` |
| 3 | control-plane | `admin.conf` を `~/.kube/config` にコピーする |
| 4 | control-plane | Calico の CRD と operator を適用し、`calico/custom-resources.yaml` を適用する |
| 5 | control-plane | `sudo kubeadm token create --print-join-command` |
| 6 | worker | 5 で表示されたコマンドを `sudo` で実行する |
| 7 | control-plane | `kubectl get nodes` で、全ノードが `Ready` か確認する |

4 のコマンド:

```bash
kubectl create -f https://raw.githubusercontent.com/projectcalico/calico/v3.33.1/manifests/v3_projectcalico_org.yaml
kubectl create -f https://raw.githubusercontent.com/projectcalico/calico/v3.33.1/manifests/tigera-operator.yaml
kubectl create -f custom-resources.yaml
kubectl get tigerastatus
```

## 検証の状況
- `prep-node.sh` は、worker 2 台で実行して確認した。control-plane では、同じ内容を手で実行した（`init` の前の control-plane では、このスクリプトを試していない）
- `calico/custom-resources.yaml` は、このファイルそのものを適用して試していない。クラスタは、公式のファイルを適用したあと、`kubectl patch` で `VXLAN` に直した。稼働中の設定（`vxlanMode: Always`、`cidr`、`blockSize`）とは一致する
- ノードをまたぐ Pod の通信は、まだ確認していない

## Git に入れないもの
- `/etc/kubernetes/` の `*.conf`、`pki/`
- トークンとハッシュを含む `join` コマンド
- `~/.kube/config`
