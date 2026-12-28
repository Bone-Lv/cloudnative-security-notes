package main

func plusOne(digits []int) []int {
	end := len(digits) - 1
	if len(digits) == 0 {
		return nil
	}
	// 最后一位等于9
	if digits[end] == 9 {
		digits[end] = 0
		var i int
		for i = end - 1; i >= 0; i-- {
			if digits[i] == 9 {
				digits[i] = 0
			} else {
				digits[i] += 1
				break
			}
		}
		if i == -1 && digits[0] == 0 {
			new := make([]int, len(digits)+1)
			new[0] = 1
			for idx, num := range digits {
				new[idx+1] = num
			}
			return new
		}
	} else { // 最后一位不是9
		digits[end] += 1
	}

	return digits
}

/*
	我的思路:
	1. 先把数组变成真的数字
	2. 加一后再转换成数字
*/

/*
	func plusOne(digits []int) []int {
    n := len(digits)

    // 从最后一位开始遍历
    for i := n - 1; i >= 0; i-- {
        if digits[i] < 9 {
            // 当前位不是9，直接加一并返回
            digits[i]++
            return digits
        }
        // 当前位是9，加一后变成0，继续向前进位
        digits[i] = 0
    }

    // 如果所有位都是9，需要在最前面新增一位1
    // 例如 [9, 9, 9] -> [1, 0, 0, 0]
    newDigits := make([]int, n+1)
    newDigits[0] = 1
    return newDigits
}
*/
