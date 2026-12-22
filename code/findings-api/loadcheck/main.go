package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"
)

type result struct {
	status200 bool
	jsonok    bool
	err       error
}

func main() {
	// 定义外部参数
	var n int
	var url string
	flag.IntVar(&n, "n", 100, "起多少个线程")
	flag.StringVar(&url, "url", "http://localhost:8080/findings", "请求地址")
	flag.Parse()

	// 定义chan
	start := make(chan struct{})
	out := make(chan result, n)

	for i := 0; i < n; i++ {
		go func() {
			// 如果关闭了的话就一起发送
			<-start
			out <- checkOne(url)
		}()
	}
	startTime := time.Now()
	close(start)
	jsonOK, status200 := 0, 0
	for i := 0; i < n; i++ {
		r := <-out
		if r.jsonok {
			jsonOK++
		}
		if r.status200 {
			status200++
		}
		if r.err != nil {
			log.Println(r.err)
		}
	}
	elapsed := time.Since(startTime)
	fmt.Printf("total=%d status200=%d jsonOK=%d elapsed=%v\n", n, status200, jsonOK, elapsed)

}
func checkOne(url string) result {
	rp, err := http.Get(url)
	if err != nil {
		log.Println("send GET", err)
		return result{err: err}
	}
	// 关闭Body
	defer rp.Body.Close()
	// 检查响应状态码
	if rp.StatusCode != http.StatusOK {
		log.Println("status=", rp.StatusCode)
		return result{err: fmt.Errorf("status=%d", rp.StatusCode)}
	}
	r := result{status200: true}
	// 判断ct
	ct := rp.Header.Get("Content-Type")
	if !strings.HasPrefix(ct, "application/json") {
		log.Println("Content-Type=", ct)
		r.err = fmt.Errorf("content-type=%q", ct)
		return r
	}
	// 获取json
	var list []json.RawMessage
	if err := json.NewDecoder(rp.Body).Decode(&list); err != nil {
		log.Println("invalid json", err)
		r.err = fmt.Errorf("decode: %w", err)
		return r
	}
	if len(list) != 5 {
		log.Println("false num", len(list))
		r.err = fmt.Errorf("len=%d, want 5", len(list))
		return r
	}
	r.jsonok = true
	return r
}
