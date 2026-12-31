package main

func isPalindrome(x int) bool {
	ori := x
    if x < 0 {
		return false
	}
	num := make([]int, 0)
	// 放入栈中
	for x > 0 {
		num = append(num, x % 10)
		x /= 10
	}

	// 开始比对
	for i := len(num)-1; i > 0; i-- {
		if num[i] != ori%10 {
			return false
		}
		ori /= 10
	}
	return true
}

/*


编辑



func isPalindrome(x int) bool {
    // 1. 负数不可能是回文数（负号破坏对称性）
    // 2. 末尾是 0 的数（非 0 本身）不可能是回文数（因为开头不能是 0）
    if x < 0 || (x%10 == 0 && x != 0) {
        return false
    }

    // 个位数直接是回文数
    if x < 10 {
        return true
    }

    reversedHalf := 0
    // 当原数字大于反转后的数字时，继续反转
    for x > reversedHalf {
        reversedHalf = reversedHalf*10 + x%10
        x /= 10
    }

    // 当数字长度为奇数时，中间的数字会被反转到了 reversedHalf 的最低位
    // 此时需要通过 reversedHalf / 10 去掉中间位再进行比较
    return x == reversedHalf || x == reversedHalf/10
}
*/