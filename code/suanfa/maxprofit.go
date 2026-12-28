package main

import "math"

func maxProfit(prices []int) int {
	min := math.MaxInt
	profit := 0

	for _, price := range prices {
		if price < min {
			min = price
		} else if price-min > profit {
			profit = price - min
		}
	}
	return profit
}

/*
func maxProfit(prices []int) int {
    small, big := 0, 0
	profit := 0
	next := 0
	for {
		small = next
		flag := false
		for idx, item := range prices[small:] {
			if item > prices[big] {
				// 记录最大值索引
				big = idx + small
				if profit < prices[big] - prices[small] {
					profit = prices[big] - prices[small]
				}
			}
			if !flag && item < prices[small] {
				next = idx
				flag = true
			}
		}
		if !flag || small >= big{
			return profit
		}
	}
}
*/
/*
	1.for 循环遍历,第一个为基准,big指针标记出来最大值
	2.记录出最大收益
	3.当右边没有比它大的数时循环停止
*/
