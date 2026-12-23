package main

// 最优解自己没写出来
func singleNumber(nums []int) int {
    result := 0
    for _, num := range nums {
        result = result ^ num
    }
    return result
    
}