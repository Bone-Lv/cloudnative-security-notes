package main

func majorityElement(nums []int) int {
	content := len(nums) / 2
	numMap := make(map[int]int, content)

	for _, num := range nums {
		numMap[num]++
	}

	for key, value := range numMap {
		if value > content {
			return key
		}
	}
	return 0
}

/*
func majorityElement(nums []int) int {
	candidate := 0
	count := 0

	for _, num := range nums {
		if count == 0 {
			candidate = num
			count = 1
		} else if num == candidate {
			count++
		} else {
			count--
		}
	}

	return candidate
}
*/
