package main

// 原来写的代码实现不了
func removeElement(nums []int, val int) int {
	slow := 0
	for fast := 0; fast < len(nums); fast++ {
		if nums[fast] != val {
			nums[slow] = nums[fast]
			slow++
		}
		// 如果等于 val，什么都不做，fast 继续往前走
		// 这样 slow 就"停"在了第一个需要被覆盖的位置
	}
	return slow
}

/*
	1. fast和slow各代表什么: fast是快指针负责遍历循环,slow是慢指针,给合法元素覆盖的位置
	2. slow++ 是为了移到下一个位置给下一个合法元素提供覆盖的位置;slow不动是因为,当前元素不合法不用移动到下一位,并没有执行覆盖操作
	3. 因为slow的数值刚好等于前面数列的长度,前面都是覆盖过的合法元素;fast指针已经遍历完了,说明所有的合法元素都已经覆盖完了
*/
