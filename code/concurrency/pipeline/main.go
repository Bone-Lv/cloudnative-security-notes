package main

import "fmt"

func main() {
	jobs := make(chan int, 3)
	quit := make(chan int)
	// 创建生产者
	go func() {
		// 将1到10放入jobs,发完就close
		for i := 1; i <= 10; i++ {
			jobs <- i
		}
		// close
		close(jobs)
	}()

	// 创建消费者
	go func() {
		sum := 0
		// 消费
		for v := range jobs {
			sum += v
		}
		quit <- sum
	}()

	// 主进程
	sum := <-quit
	fmt.Println("sum=", sum)

}
