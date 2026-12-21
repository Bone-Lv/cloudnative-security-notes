package main

func sumOfTwoNum(nums []int, target int) []int {
	hashMap := make(map[int]int)
	for i := 0; i < len(nums); i++ {
		hashMap[nums[i]] = i
	}
	for i := 0; i < len(nums); i++ {
		complement := target - nums[i]
		if _, ok := hashMap[complement]; ok {
			if hashMap[complement] != i {
				return []int{i, hashMap[complement]}
			}
		}
	}
	/*	最优解法
				func twoSum(nums []int, target int) []int {
		    		// 预分配容量，避免 rehash
		    		seen := make(map[int]int, len(nums))

					for i, num := range nums {
						// 一次查找同时拿到下标和存在性
						if j, ok := seen[target-num]; ok {
							return []int{j, i}
						}
						seen[num] = i
					}

					return nil
				}
	*/

	return nil
}
