# ---- ステージ1: ビルド用（Go の道具が入った、大きいイメージ）----
FROM golang:1.27.5-alpine AS build
WORKDIR /src

# go.mod を先に入れる。ソースだけを変えたとき、ここまでの層は、作り直さずに使い回される。
COPY go.mod ./
COPY main.go ./

# CGO_ENABLED=0: C のライブラリに頼らない、単独で動く実行ファイルにする（scratch で動かすために必要）。
# -trimpath: ビルドした場所のパスを、実行ファイルに残さない。
# -ldflags="-s -w": デバッグ用の情報を外して、小さくする。
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/hello-go .

# ---- ステージ2: 実行用（中身は、実行ファイル1つだけ）----
FROM scratch
COPY --from=build /out/hello-go /hello-go

# root ではない番号のユーザーで動かす。scratch には、ユーザーの名簿がないので、番号で指定する。
USER 65532:65532

EXPOSE 8080

# 配列の形（exec 形式）で書く。こうすると、hello-go 自身が PID 1 になり、Kubernetes の SIGTERM を、直接受け取れる。
# 文字列の形（shell 形式）だと、間に sh が入り、SIGTERM が hello-go に届かないことがある。
ENTRYPOINT ["/hello-go"]
