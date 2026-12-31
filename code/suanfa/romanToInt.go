package main

func romanToInt(s string) int {
	romanMap := map[byte]int{
		'I': 1, 'V': 5, 'X': 10, 'L': 50, 'C': 100, 'D': 500, 'M': 1000}
	sum := 0
	for i := 0; i < len(s); i++ {
		if i == len(s)-1 {
			sum += romanMap[s[i]]
			return sum
		}
		cur, next := romanMap[s[i]], romanMap[s[i+1]]
		if next > cur {
			sum += romanMap[s[i+1]] - romanMap[s[i]]
			i++
			continue
		}
		sum += cur
	}
	return sum
}

/*
func romanToInt(s string) int {
	total := 0
	prev := 0

	// 从右向左遍历，省去边a界判断
	for i := len(s) - 1; i >= 0; i-- {
		var curr int
		switch s[i] {
		case 'I':
			curr = 1
		case 'V':
			curr = 5
		case 'X':
			curr = 10
		case 'L':
			curr = 50
		case 'C':
			curr = 100
		case 'D':
			curr = 500
		case 'M':
			curr = 1000
		}

		if curr < prev {
			total -= curr
		} else {
			total += curr
		}
		prev = curr
	}

	return total
}

*/
