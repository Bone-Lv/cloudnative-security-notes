package main

func moveZeroes(nums []int)  {
	slow := 0
    for _, num := range nums {
		if num != 0 {
			nums[slow] = num
			slow++
		}
	}
	for slow < len(nums) {
		nums[slow] = 0
		slow++
	}
}