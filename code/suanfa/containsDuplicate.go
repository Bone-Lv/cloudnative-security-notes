package main

func containsDuplicate(nums []int) bool {
	numMap := make(map[int]struct{}, len(nums))
	for _, item := range nums {
		if _, ok := numMap[item]; !ok {
			numMap[item] = struct{}{}
			continue
		}
		return true
	} 
	return false
}