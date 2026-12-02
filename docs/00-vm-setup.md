# 段階 0・0b: VM とネットワークの準備（Terraform）

Google Cloud に、専用の VPC と VM 3 台を、Terraform で作った。VM の上に、kubeadm でクラスタを作る（段階 1）。
このファイルは、決めたこと、実行した手順、つまずいた点の記録。記事にできる形で書く。

関連: [設計方針](design.html)（段階 0・0b）、[terraform/README.md](../terraform/README.md)

## 状態

- [x] 決めること（下の表）を、段階 0b に必要な分は決めた
- [x] 手順 0-1〜0-5 を終えた
- [ ] 手順 0-6（消して、作り直せることの確認）は、まだ
- [ ] この手順書を見て、VM とネットワークを作り直せる（0-6 のあとに確認する）

## 前提（済み）

- [x] Mac に gcloud と Terraform を入れた（公式の配布物。Homebrew は使えなかった。つまずきを参照）
- [x] `gcloud auth login` と `gcloud auth application-default login` を済ませた
- [x] GCP のプロジェクトを作った（組織の下）。請求を紐付けた
- [x] tfstate 用の GCS バケットを、手作業（gcloud）で作った（東京、非公開、バージョニング有効）。バケット名は、`terraform/*/backend.hcl`（コミットしない）にある
- [ ] 予算アラート（見送り中。作るときは、Terraform で）

> 公開するもの（このリポジトリ、ブログ）に、プロジェクト ID、請求アカウント ID、組織 ID、メールアドレス、IP アドレスを書かない。

## 1. 決めたこと

| 項目 | 決めたこと | 理由・調べた先 |
|---|---|---|
| クラスタの作り方 | kubeadm（Kind は使わない） | control-plane と worker の仕組みを、組み立てるところから理解したい |
| ノードの台数 | control-plane 1 台と worker 2 台 | 最小の複数ノード。台数分の費用を抑える |
| サブネット | 2 つに分ける。control-plane 用 `10.10.0.0/27`、worker 用 `10.10.0.32/27` | 役割ごとにネットワークを分ける練習。費用は、ほぼ変わらない見込み（未確認） |
| 外へ出る方法 | Cloud NAT（VM に外部 IP は付けない） | ノードをインターネットから見えなくする。3 台なら、費用は外部 IP を台数分付けるのと同程度の見込み（未確認） |
| SSH | IAP 経由だけ | 全世界に SSH を開かない |
| マシンタイプ | 3 台とも `e2-medium`（2 vCPU の共有コアと 4 GB） | 最初は小さく始める。実測して見直す。共有コアは、CPU を使い続けると制限される場合がある |
| リージョン・ゾーン | 東京（`asia-northeast1`）の `asia-northeast1-a`。3 台とも同じゾーン | 同じゾーンの内部 IP の通信は無料の想定（未確認） |
| OS | Ubuntu 24.04 LTS（イメージファミリー `ubuntu-2404-lts-amd64`） | |
| ディスク | control-plane 30GB、worker-1 40GB、worker-2 50GB。種類は、すべて `pd-balanced` | etcd のために、バランス以上にした。サイズは、減らせないので小さく始めた |
| 内部 IP を予約するか | 予約していない | 段階 1 で何度か停止と起動をしたが、内部 IP は同じだった。いつも同じになる保証があるかは未確認 |
| 自動停止の時刻 | 毎日 23 時（東京時間） | 止め忘れによる課金を防ぐ。予算アラートは見送り中のため |
| スポット VM | 使わない（通常の VM） | 突然止まらないようにする |
| 状態ファイルの置き場所 | GCS のバケット（`network/` と `vm/` は、別の `prefix`） | 手元に置くと、失くすリスクがある。ロックと履歴が使える |
| モジュール | 自作の `modules/node`（VM 1 台分）。ネットワークは、モジュールにしない | 繰り返しがあるのは VM だけ |

## 2. 手順

実行したコマンドを書く。コマンドに、ID などの実値が入る場合は、伏せる。

### 0-1. 認証

- [x] `gcloud auth application-default login` を済ませた
- [x] 使うプロジェクトが、gcloud の既定になっている

実行したこと: ブラウザが開くので、Google アカウントで認証した。

確認した結果: 認証情報が、ホームの `~/.config/gcloud/` に保存された。リポジトリの外なので、コミットされない。

### 0-2. ネットワークを作る（Terraform）

- [x] 専用の VPC（サブネットを自動で作らない）
- [x] サブネット 2 つ
- [x] ファイアウォール: IAP の範囲から TCP 22 だけを許可
- [x] ファイアウォール: ノード同士の通信を許可（ネットワークタグ `k8s-node` で絞る）
- [x] Cloud Router と Cloud NAT（2 つのサブネットの両方を対象にした）
- [x] `terraform plan` の結果を読んでから `apply` した

実行したこと（`terraform/network/` で）:

```
terraform init -backend-config=backend.hcl
terraform validate
terraform plan
terraform apply -target=google_project_service.compute   # 先に API だけ有効にした
terraform apply                                           # 残りの 8 個
```

確認した結果:
- `plan` は 9 個を作る予定だった。API の有効化を先に行い、残りの 8 個を `apply` した
- `apply` のあと、`terraform plan` は `No changes`
- `gcloud` で、VPC、サブネット、ファイアウォール、Router、NAT が、設計どおりにあることを確認した
- 状態ファイルが、バケットの `network/` に保存された

### 0-3. VM を作る（Terraform）

- [x] Compute Engine の API を有効にした（0-2 で）
- [x] VM 3 台（外部 IP なし、OS Login、タグ）
- [x] **自動停止のスケジュールを、同じコードに入れた**
- [x] `terraform plan` の結果を読んでから `apply` した（台数、マシンタイプ、ディスク、外部 IP を確認）

実行したこと（`terraform/vm/` で）:

```
terraform init -backend-config=backend.hcl
terraform validate
terraform plan      # 5 個（VM 3 台、自動停止のポリシー、IAM の権限）
terraform apply
```

確認した結果:
- 3 台とも `RUNNING`。内部 IP は、それぞれのサブネットの範囲に入った。**外部 IP は付いていない**
- 自動停止のポリシーが、3 台すべてに紐付いている
- IAM の権限（自動停止のため）も、エラーなく作られた
- `terraform plan` は `No changes`

### 0-4. SSH でつなぐ

- [x] IAP 経由で、3 台すべてに SSH できた
- [ ] VS Code の Remote SSH でつながった（拡張は入れた。接続の設定は、まだ）
- [x] ファイアウォールを、不必要に開けていない

実行したこと:

```
gcloud compute ssh <VM 名> --zone=asia-northeast1-a --tunnel-through-iap --command "hostname"
```

確認した結果:
- 初回は、SSH の鍵が自動で作られ、公開鍵が OS Login に登録された。秘密鍵は、誰にも見せない
- 3 台のホスト名が返った。外部 IP のない VM に、インターネットに何も公開せずに、つなげられた

### 0-5. 疎通を確認する

- [x] ノード同士で通信できる（内部 IP）
- [x] Cloud NAT 経由で、外に出られる（パッケージの取得）
- [x] 自動停止のポリシーが、3 台に付いていることを確認した
- [ ] 自動停止が、実際に動くことの確認（初回の 23 時のあと）

実行したこと（control-plane から、worker へ ping と、パッケージのサイトへの接続）:

```
gcloud compute ssh <control-plane の VM 名> --zone=asia-northeast1-a --tunnel-through-iap \
  --command "ping -c 3 <worker の内部 IP>; curl -sI https://pkgs.k8s.io | head -1"
```

確認した結果:
- `ping` が 3 回とも成功（損失 0%、往復は 0.4〜1.7 ミリ秒）。別のサブネットの間でも、通信できた
- `curl` が `HTTP/2 302` を返した。NAT 経由で、インターネットに出られている

### 0-6. 作り直せることを確認する

- [ ] `terraform destroy` で消せた（実行前に、対象を確認した）
- [ ] もう一度 `apply` して、同じ状態に戻せた

実行したこと:

確認した結果:

## 3. つまずいたこと

| 日付 | 症状（エラーの要点） | 原因 | 直し方 |
|---|---|---|---|
| 2026-11-22 | `brew install` で、gcloud が入らない | 古い Command Line Tools、Homebrew の所有者が別アカウント、Intel Mac は Homebrew の Tier 3（bottle がなく、ソースからのビルドになる） | 公式の配布物で入れた（gcloud、Terraform）。Homebrew は、触らない |
| 2026-11-22 | gcloud のインストールで、Python 3.9 では動かない | gcloud が Python 3.10 以上を求める | インストールスクリプトが、同梱の Python を入れた |
| 2026-11-22 | `terraform apply` で `No configuration files` | `.tf` のないフォルダで実行した | `terraform/network` に移動して実行した。何も作られていない |
| 2026-11-22 | SSH のあとに、端末に文字化け | IAP のトンネルが閉じたときの、端末の残り文字 | 害はない。`reset` で直る |
| 2026-11-22 | `default` の VPC に、SSH を全世界に開くルールがある | Compute Engine の API を有効にすると、Google が自動で作る | 専用の VPC を使うので、実害はない。削除は任意（未実施） |

## 4. 作り直す手順（メモ）

- 作る: `terraform/network` で `init`（初回だけ）→ `apply`。次に `terraform/vm` で `init`（初回だけ）→ `apply`
- 消す: `terraform/vm` で `destroy`。次に `terraform/network` で `destroy`（逆の順番）。実行前に、`plan -destroy` で対象を確認する
- 状態ファイルのバケットは、手作業で作ったので、Terraform では消えない
- VM を消すと、ディスクも消える。kubeadm で作ったクラスタは、作り直しになる

## 5. 日々の運用（起動と停止）

- 作業を終えたら、VM を停止する。ディスクだけが課金される
- 自動停止は、毎日 23 時（東京時間）。起動は、手動

```
gcloud compute instances stop <VM 名...> --zone=asia-northeast1-a
gcloud compute instances start <VM 名...> --zone=asia-northeast1-a
```

後片付けの確認:

- [x] 使い終わった VM を停止した（3 台とも。2026-11-22）
- [ ] 長く使わないときは、Terraform で消した（削除の前に、対象を確認する）
- [ ] 課金が発生していないことを、コンソールで確認した

課金が残るもの（停止中）: ディスク 3 台分、Cloud NAT の外部 IP（使用状況による。未確認）。

## 6. 記事にできそうな点

- Terraform で、GCP の専用 VPC、IAP、Cloud NAT を作る流れ（`-target` で、先に API を有効にした理由）
- 外部 IP のない VM に、IAP 経由で SSH する
- `default` の VPC が自動で作られること
- Homebrew の Support Tiers（Intel Mac の事情）と、公式バイナリの使い分け
- 状態ファイルを、GCS に置く理由（鶏と卵の問題）

## 7. 次に進む前の確認

- [x] Kubernetes 1.37 以上の kubeadm のパッケージが使えるか確認した（v1.37.3 を導入した）
- [ ] VS Code の Remote SSH の接続の設定ができた
- [ ] この手順書を、レビューしてもらった
