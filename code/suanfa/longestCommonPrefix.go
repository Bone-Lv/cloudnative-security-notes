package main

func longestCommonPrefix(strs []string) string {
	if len(strs) == 0 {
		return ""
	}
	prefix := strs[0]
	for _, str := range strs {
		if len(prefix) > len(str) {
			prefix = prefix[:len(str)]
		}
		for idx := 0; idx < len(prefix); idx++ {

			if prefix[idx] != str[idx] {
				if idx == 0 {
					return ""
				}
				prefix = prefix[:idx]
				break
			}
		}
	}
	return prefix
}

/*
func longestCommonPrefix(strs []string) string {
    if len(strs) == 0 {
        return ""
    }

    // 以第一个字符串为基准
    prefix := strs[0]

    for _, str := range strs[1:] { // 从第二个开始比较即可
        // 不断缩短 prefix，直到它是 str 的前缀
        // 这里利用了 HasPrefix 或者手动比较
        for len(str) < len(prefix) || (len(prefix) > 0 && str[:len(prefix)] != prefix) {
            prefix = prefix[:len(prefix)-1]
            if prefix == "" {
                return ""
            }
        }
    }
    return prefix
}
*/
