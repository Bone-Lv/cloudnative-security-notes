package main

import (
	"context"
	"fmt"
)

func main() {
	done := make(chan struct{})
	nums := make(chan int)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// 起一个worker,循环往nums发1,2,3....
	go func() {
		defer close(done)
		i := 1
		for {
			select {
			case nums <- i:
				i++
			case <-ctx.Done():
				fmt.Println("worker stop:", ctx.Err())
				return
			}
		}
	}()

	// 接收前三个数据后就取消进程
	for i := 0; i < 3; i++ {
		fmt.Printf(" %d,", <-nums)
	}
	cancel()

	// 确认worker已退出
	<-done
}
