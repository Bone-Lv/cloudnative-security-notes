package main

import (
	"fmt"
	"time"
)

func main() {
	// 这里缓冲区为1是为了让子协程不堵塞,如果为0的话,没有取出该进程会一直堵住
	ch := make(chan string, 1)
	// 起一个goroutine睡眠然后再放数据
	go func() {
		time.Sleep(50 * time.Millisecond)
		ch <- "data"
	}()

	// 判断先得到数据还是先超时
	select {
	case v := <-ch:
		fmt.Println("got", v)
	case <-time.After(100 * time.Millisecond):
		fmt.Println("timeout")
	}
}
