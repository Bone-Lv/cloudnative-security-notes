package main

func isValid(s string) bool {
	start := 0
	length := len(s)
	end := len(s) - 1
	for start < end {
		var target byte
		switch s[start] {
		case '(':
			target = ')'
		case '{':
			target = '}'
		case '[':
			target = ']'
		default:
			return false
		}
		if target != s[end] {
			end--
		} else {
			flag1, flag2 := true, true
			if end != length {
				flag1 = isValid(s[end+1 : length])
			}
			if start+1 != end {
				flag2 = isValid(s[start+1 : end])
			}
			return flag1 && flag2
		}
	}
	return false
}

/*
func isValid(s string) bool {
	// 栈：存放待匹配的左括号
	stack := make([]rune, 0, len(s))

	// 右括号 → 左括号 的映射表
	pairs := map[rune]rune{
		')': '(',
		']': '[',
		'}': '{',
	}

	for _, char := range s {
		switch char {
		case '(', '[', '{':
			// 左括号：压栈
			stack = append(stack, char)

		case ')', ']', '}':
			// 右括号：栈空说明没有左括号可匹配
			if len(stack) == 0 {
				return false
			}
			// 栈顶不是对应的左括号 → 类型不匹配
			if stack[len(stack)-1] != pairs[char] {
				return false
			}
			// 匹配成功，弹出栈顶
			stack = stack[:len(stack)-1]

		default:
			// 忽略其他字符（如果题目保证只有括号，可删掉）
			continue
		}
	}

	// 栈为空说明全部匹配完成
	return len(stack) == 0
}
*/
