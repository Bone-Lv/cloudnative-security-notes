package main

import "fmt"

func main() {
	nums := []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}
	c := make(chan int, 3)
	geshu := []int{3, 3, 4}
	start := 0
	for _, item := range geshu {
		go getSum(nums[start:start+item], c)
		start += item
	}
	total := 0
	for i := 0; i < 3; i++ {
		total += <-c
	}
	fmt.Println("total=", total)
}

func getSum(nums []int, c chan int) {
	sum := 0
	for _, num := range nums {
		sum += num
	}
	c <- sum
}

// 没想出来最简单的随机切分成三个序列的办法,感觉想的方法都比较复杂
