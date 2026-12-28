package script

func singleNumber(nums []int) int {

	num := 0
	for _, item := range nums {
		num = num ^ item
	}
	return num
}
