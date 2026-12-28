package main

func removeDuplicates(nums []int) int {
	slow := 1
	sum := 1
	for _, num := range nums {
		if nums[slow-1] == num {
			continue
		}
		nums[slow] = num
		sum++
		slow++
	}
	return sum
}
