package main
func climbStairs(n int) int {
	if n <= 2 {
		return n
	}

	p1 := 2
	p2 := 1

	for i := 3; i <= n; i++ {
		current := p1 + p2
		p2 = p1 
		p1 = current 
	}  

	return p1
}

/*
	1. 先创建一个长度为n的切片
	2. 每次去掉一个,然后加到开头,指针往前移
	3. 爬法=爬法加长度
	4. 当倒数第二个为2时就停

*/

/*
	package main

import "fmt"

func climbStairs(n int) int {
    // 基础情况：如果只有 1 阶或 2 阶，直接返回
    if n <= 2 {
        return n
    }

    // prev2 代表 f(n-2)，初始为 f(1) = 1
    // prev1 代表 f(n-1)，初始为 f(2) = 2
    prev2 := 1
    prev1 := 2

    // 从第 3 阶开始迭代到第 n 阶
    for i := 3; i <= n; i++ {
        current := prev1 + prev2 // 当前阶的方法数
        prev2 = prev1            // 滚动更新：n-2 移到 n-1
        prev1 = current          // 滚动更新：n-1 移到 n
    }

    return prev1
}

func main() {
    n := 5
    fmt.Printf("爬 %d 阶台阶共有 %d 种方法\n", n, climbStairs(n))
}
*/