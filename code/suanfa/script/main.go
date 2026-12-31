package main

func romanToInt(s string) int {
	total := 0
	pre := 0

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
		if curr < pre {
			total -= curr
		}else {
			total += curr
		}
		pre = curr
	}
	return total
}