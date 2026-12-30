package main

import (
	"fmt"
)

func main() {
	timu := "最大收益"
	switch timu {
	case "两数之和":
		fmt.Println("两数之和")
		fmt.Println(sumOfTwoNum([]int{3, 2, 4}, 6))
	case "有效的括号":
		fmt.Println("有效的括号")
		fmt.Println(isValid("()"))
	case "合并有序数组":
		fmt.Println("合并有序数组")
		merge([]int{1}, 1, []int{1}, 2)
	case "去除元素":
		fmt.Println("去除元素")
		fmt.Println(removeElement([]int{1}, 1))
	case "最长公共前缀":
		fmt.Println("最长公共前缀")
		fmt.Println(longestCommonPrefix([]string{""}))
	case "加一":
		fmt.Println("加一")
		fmt.Println(plusOne([]int{9}))
	case "爬楼梯":
		fmt.Println("爬楼梯")
		fmt.Println(climbStairs(5))
	case "最大收益":
		fmt.Println("最大收益")
		fmt.Println(maxProfit([]int{7, 6, 4, 3, 1}))
	case "移动零":
		fmt.Println("移动零")
		nums := []int{1, 2, 3}
		fmt.Println(nums)
		moveZeroes(nums)
		fmt.Println(nums)
	case "去除有序数组中的重复项":
		fmt.Println("去除有序数组中的重复项")
		fmt.Println(removeDuplicates([]int{1, 1}))
	case "包含重复项":
		fmt.Println("包含重复项")
		fmt.Println(containsDuplicate([]int{1, 1}))
	case "多数元素":
		fmt.Println("多数元素")
		fmt.Println(majorityElement([]int{1, 1}))
	case "罗马数字转整数":
		fmt.Println("罗马数字转整数")
		fmt.Println(romanToInt("II"))
	default:
		fmt.Println("num is not 10")
	}
}
