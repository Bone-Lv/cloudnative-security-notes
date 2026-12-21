package main

import (
	"log"
	"net/http"
)

func main() {
	// 创建一个自己的mux
	mux := http.NewServeMux()

	// 注册handler
	mux.HandleFunc("/health", health)
	mux.HandleFunc("/findings", findings)
	mux.HandleFunc("/stats", stats)

	log.Println("listening on :8080")
	log.Fatal(http.ListenAndServe(":8080", mux))

}
