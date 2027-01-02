package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// requests は、受けたリクエストの数。複数のgoroutineが同時に足すので、鍵ではなく atomic で守る。
var requests atomic.Int64

// counted は、ハンドラを包んで、リクエストを受けるたびに requests を1増やす。
func counted(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		next.ServeHTTP(w, r)
	})
}

// ticker は、裏で動く係。interval ごとに、ログを1行出す。
// ctx が「取り消される」と、ログを出して、終わる。
// 段階4では自前の chan struct{} で合図を送ったが、context はそれを標準の形にしたもの。
func ticker(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select { // 複数の待ち先のうち、先に来たほうを実行する
		case <-t.C: // 時計の合図
			log.Printf("tick: requests=%d", requests.Load())
		case <-ctx.Done(): // 止まれの合図
			log.Println("ticker stopped")
			return
		}
	}
}

// getenv は、環境変数 key を返す。空のときは fallback を返す。
func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// work は「1秒かかる仕事」のまね。本物なら、DBやほかのAPIを待つ時間にあたる。
func work(id int) {
	time.Sleep(1 * time.Second)
}

// runSequential は、n個の仕事を、1つずつ順番にこなして、かかった時間を返す。
func runSequential(n int) time.Duration {
	start := time.Now()
	for i := 0; i < n; i++ {
		work(i)
	}
	return time.Since(start)
}

// runConcurrent は、n個の仕事を、goroutineで同時にこなして、かかった時間を返す。
func runConcurrent(n int) time.Duration {
	start := time.Now()
	var wg sync.WaitGroup // 「全員が終わるまで待つ」ための数取り器
	for i := 0; i < n; i++ {
		wg.Add(1) // 仕事を1つ増やす。go の「前」に呼ぶ（中で呼ぶと、Wait が先に通り抜けることがある）
		go func(id int) {
			defer wg.Done() // 終わったら、必ず1つ減らす
			work(id)
		}(i)
	}
	wg.Wait() // 数取り器が 0 になるまで、ここで待つ
	return time.Since(start)
}

// countUp は、n個のgoroutineが、共有の変数 count を1ずつ増やす。
// safe=false のときは、鍵をかけない。数が合わなくなり、-race が警告する（データ競合の実験用）。
func countUp(n int, safe bool) int {
	var wg sync.WaitGroup
	var mu sync.Mutex
	count := 0
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if safe {
				mu.Lock()
				count++
				mu.Unlock()
			} else {
				count++
			}
		}()
	}
	wg.Wait()
	return count
}

// parseN は、クエリ ?n=... を読む。なければ 3、範囲は 1〜20 に収める。
func parseN(r *http.Request) int {
	n, err := strconv.Atoi(r.URL.Query().Get("n"))
	if err != nil {
		return 3
	}
	if n < 1 {
		return 1
	}
	if n > 20 {
		return 20
	}
	return n
}

func main() {
	message := getenv("MESSAGE", "hello from Go")
	version := getenv("VERSION", "v0")
	addr := ":" + getenv("PORT", "8080")

	// Kubernetes の livenessProbe / readinessProbe が見に来る口。
	http.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, "ok")
	})

	// 1秒かかる仕事を n 個こなす。mode=sequential は順番に、それ以外（初期値）は goroutine で同時に。
	http.HandleFunc("/slow", func(w http.ResponseWriter, r *http.Request) {
		n := parseN(r)
		mode := r.URL.Query().Get("mode")
		var d time.Duration
		if mode == "sequential" {
			d = runSequential(n)
		} else {
			mode = "concurrent"
			d = runConcurrent(n)
		}
		fmt.Fprintf(w, "n=%d mode=%s took=%.1fs\n", n, mode, d.Seconds())
	})

	// データ競合の実験。?n=1000&safe=true|false
	http.HandleFunc("/counter", func(w http.ResponseWriter, r *http.Request) {
		n, err := strconv.Atoi(r.URL.Query().Get("n"))
		if err != nil || n < 1 || n > 100000 {
			n = 1000
		}
		safe := r.URL.Query().Get("safe") != "false"
		fmt.Fprintf(w, "n=%d safe=%t count=%d\n", n, safe, countUp(n, safe))
	})

	// "/" は「それ以外のすべてのパス」にも一致するので、"/" ちょうどのときだけ答える。
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		fmt.Fprintf(w, "message: %s\nversion: %s\n", message, version)
	})

	// 裏で動く係を始める。間隔は TICK_SECONDS（初期値 5 秒）。
	tick, err := strconv.Atoi(getenv("TICK_SECONDS", "5"))
	if err != nil || tick < 1 {
		tick = 5
	}

	// SIGTERM（Kubernetes が Pod を止めるときの合図）か SIGINT（Ctrl+C）が来ると、ctx が取り消される。
	ctx, stopSignals := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stopSignals()

	// 裏の係専用の ctx。全体の ctx の子なので、SIGTERM でも止まるし、/ticker/stop でも単独で止められる。
	tickerCtx, cancelTicker := context.WithCancel(ctx)
	defer cancelTicker()

	var bg sync.WaitGroup // 裏の係が終わるのを待つための数取り器
	bg.Add(1)
	go func() {
		defer bg.Done()
		ticker(tickerCtx, time.Duration(tick)*time.Second)
	}()

	// 裏の係だけを止める口（段階4の実験用）。cancel は何回呼んでも安全なので、sync.Once は要らない。
	http.HandleFunc("/ticker/stop", func(w http.ResponseWriter, r *http.Request) {
		cancelTicker()
		fmt.Fprintln(w, "ticker stopping")
	})

	srv := &http.Server{Addr: addr, Handler: counted(http.DefaultServeMux)}

	// 待ち受けは別の goroutine で行う。main は下で、止まれの合図を待つ。
	go func() {
		log.Println("listening on", addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err) // ポート使用中など。Shutdown による正常な終了（ErrServerClosed）は除く
		}
	}()

	<-ctx.Done() // SIGTERM か Ctrl+C が来るまで、ここで待つ
	log.Println("shutting down: no new connections, waiting for requests in flight")

	// 新しい接続を断り、処理中のリクエストが終わるのを待つ。待つ上限は 25 秒。
	// Kubernetes の既定の猶予（terminationGracePeriodSeconds）は 30 秒なので、それより短くする。
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Println("shutdown:", err)
	}

	cancelTicker() // 裏の係にも止まれを伝えて、
	bg.Wait()      // 終わるのを待つ
	log.Println("bye")
}
