# Istio（サイドカー方式）

Istio 1.32.1 の default プロファイルを、kubeadm クラスタ（Kubernetes 1.37.3、Calico）に入れる。
`app-a`、`app-b` が `default` namespace で動いている前提（この2つの定義は、まだリポジトリにない）。

## 入れ方（control-plane で実行）

```bash
curl -LO https://github.com/istio/istio/releases/download/1.32.1/istio-1.32.1-linux-amd64.tar.gz
tar -xzf istio-1.32.1-linux-amd64.tar.gz
istio-1.32.1/bin/istioctl x precheck
istio-1.32.1/bin/istioctl install
kubectl label namespace default istio-injection=enabled
kubectl rollout restart deployment app-a app-b web -n default
```

このディレクトリのYAMLを `kubectl apply -f` で適用する。

## 確認したこと

| 内容 | 結果 |
| --- | --- |
| `/a`、`/b` の振り分け | それぞれ `app-a`、`app-b` が 200 を返す |
| 重み 90:10（100回） | 93:7 |
| `timeout: 1s` と3秒かかる応答 | 約1秒で 504 |
| `STRICT` で、サイドカーのない Pod から呼ぶ | 接続できない（`000`） |
| `STRICT` で、入口の Envoy 経由 | 200 |

重みとタイムアウトは実験用のため、このYAMLには含めていない。

## 注意

- `STRICT` にした namespace には、サイドカーのない入口（Contour の Ingress）からは届かない想定（未確認）
- `istioctl` は Calico の `bpfConnectTimeLoadBalancing=TCP` を警告する。このクラスタは `bpfEnabled: false` のため変更していない
