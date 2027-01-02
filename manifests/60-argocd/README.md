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

Application の作り方と、Sync の結果は、試したあとに追記する。
