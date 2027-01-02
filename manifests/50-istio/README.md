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

このディレクトリのYAMLを `kubectl apply -f` で適用した。

2027-01-02 から、このディレクトリは Argo CD の Application `istio-config` が配っている（自動 Sync と `SELF HEAL` はオン、`PRUNE` はオフ）。
手で `kubectl apply` していたリソースは、Sync で「引き取った」だけで、作り直されていない。詳しくは `../60-argocd/README.md`。

## 確認したこと

| 内容 | 結果 |
| --- | --- |
| `/a`、`/b` の振り分け | それぞれ `app-a`、`app-b` が 200 を返す |
| 重み 90:10（100回） | 93:7 |
| `timeout: 1s` と3秒かかる応答 | 約1秒で 504 |
| `STRICT` で、サイドカーのない Pod から呼ぶ | 接続できない（`000`） |
| `STRICT` で、入口の Envoy 経由 | 200 |

重みとタイムアウトは実験用のため、このYAMLには含めていない。

## AuthorizationPolicy（`authorization-policy.yaml`）

`app-a` への通信を、入口の Envoy からの `GET /a` だけに絞る。

| 内容 | 結果 |
| --- | --- |
| 許可する条件のないポリシーだけを入れて、入口経由で `/a` | 403（`RBAC: access denied`） |
| 同じとき、`app-b`（ポリシーなし）へ `/b` | 200 |
| 入口の Envoy を許可 | `/a` が 200（設定の反映まで数秒かかり、最初の 1 回は 403） |
| サイドカー付きの別の Pod（`default`）から `app-a` を直接 | 403 |
| `GET /a`、`POST /a`、`GET /a/x` を各 10 回 | 200、403、403 |

サイドカーのない Pod からの接続が `000` になるのは mTLS（`STRICT`）で、身分証がある相手を `403` で断るのが AuthorizationPolicy。

ポリシーは、通信が届く先の Pod に付く。`/a` の一部を `app-b` に送る重みが残っていると、`app-b` に届いた分は、`app-a` のポリシーを素通りして 200 になる（実験中に起きた）。

## 注意

- `STRICT` にした namespace には、サイドカーのない入口（Contour の Ingress）からは届かない想定（未確認）
- `istioctl` は Calico の `bpfConnectTimeLoadBalancing=TCP` を警告する。このクラスタは `bpfEnabled: false` のため変更していない
