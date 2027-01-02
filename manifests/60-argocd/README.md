# Argo CD

Argo CD v3.6.7 を、`argocd` namespace に入れる（公式の `install.yaml` を `kubectl apply --server-side --force-conflicts`）。

```bash
kubectl create namespace argocd
kubectl apply -n argocd --server-side --force-conflicts \
  -f https://raw.githubusercontent.com/argoproj/argo-cd/v3.6.7/manifests/install.yaml
```

## hello-go

`apps/hello-go/` の Go 製サンプルアプリ（goroutine の学習用）を、Argo CD で配る。

- イメージ: `ghcr.io/t-rex1996/hello-go:v1`（公開）
- `hello-go/` の YAML を、Argo CD の Application から `hello-go` namespace に配る
- `terminationGracePeriodSeconds` は 30 秒。アプリは SIGTERM を受けたら、処理中のリクエストを最大 25 秒待ってから終わる

## Application の作り方

Application は、UI の `+ NEW APP` で作った（Application 自体の YAML は、まだリポジトリにない）。

| 項目 | `hello-go` | `istio-config` |
| --- | --- | --- |
| Repository URL | このリポジトリ | 同左 |
| Revision | `HEAD` | 同左 |
| Path | `manifests/60-argocd/hello-go` | `manifests/50-istio` |
| 送り先 | in-cluster、namespace `hello-go`（`AUTO-CREATE NAMESPACE`） | in-cluster、namespace は空（YAML 側の `namespace` に従う） |
| 最初の Sync | Manual | Manual |

## 試したことと結果

| 内容 | 結果 |
| --- | --- |
| `hello-go` を Application にした直後 | `OutOfSync` と `Missing`。`DIFF` で確認して、Sync。`Synced` と `Healthy` |
| 自動 Sync なしで、`kubectl scale` で replicas を 2 から 5 にした | `OutOfSync`。`DIFF` は `replicas` の 1 行だけ。`Healthy` のまま |
| 自動 Sync と `SELF HEAL` をオンにして、同じことをした | 約 5 秒で 2 に戻った |
| Git で `VERSION` を `v2` にして PR をマージ（自動 Sync） | マージの約 3 分後に Pod が入れ替わった。入れ替えの間も、8 秒おきの `curl` は失敗しなかった |
| `git revert` で戻して PR をマージ | 約 1 分以内に `v1` に戻った。古い ReplicaSet（`0/0` で残っていた）が再利用された |
| すでにクラスタにある Istio の YAML を、`istio-config` にした | 6 つすべてが `OutOfSync`。`DIFF` は、どれも `argocd.argoproj.io/tracking-id` の 1 行だけ。Sync で目印だけが付き、リソースは作り直されなかった（年齢はそのまま） |
| Git に書いていない項目（Telemetry の `disabled`）を手で足した | 戻らない。`Synced` のまま（Git が決めていない項目は見張らない） |
| Git にあるリソース（Telemetry）を消した | 数秒で作り直された |

自動 Sync をオンにした Application では、画面の `HISTORY AND ROLLBACK` の Rollback は使えない。戻すときは、Git を戻す（`git revert`）。

Git が更新に気づくまで、最大で約 3 分かかる（初期値の確認間隔）。すぐ反映したいときは、画面の `REFRESH` を押す。

## 注意

- Argo CD は、Git に書いてある項目だけを比べる。Git に書いていない設定は、手で足せてしまう
- `PRUNE` は、オフのまま（Git から消したものを、クラスタからも自動で消す設定）
