package script

func removeElement(nums []int, val int) int {
	slow := 0
	for _, item := range nums {
		if item != val {
			nums[slow] = item
			slow++
		}
	}
	return slow
}
