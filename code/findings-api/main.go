package main

import (
	"log"
	"net/http"
	"sync"
)

var (
	mu          sync.Mutex
	allFindings []Finding
)

const (
	maxBodyBytes = 1 << 20
)

func main() {
	// 读取一次json文件
	data, err := LoadFindings("findings.json")
	if err != nil {
		log.Fatalf("load findings.json: %v", err)
	}
	allFindings = data

	// 创建一个自己的mux
	mux := http.NewServeMux()

	// 注册handler
	mux.HandleFunc("/health", health)
	mux.HandleFunc("/findings", findings)
	mux.HandleFunc("/stats", stats)
	mux.HandleFunc("/", notFound)

	log.Println("listening on :8080")
	log.Fatal(http.ListenAndServe(":8080", mux))

}
