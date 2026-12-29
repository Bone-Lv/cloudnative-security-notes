package main
func isAnagram(s, t string) bool {
    // 1. 长度不等直接排除（字节长度即可，因为都是单字节小写字母）
    if len(s) != len(t) {
        return false
    }

    // 2. 定长数组当哈希表，栈上分配，无堆开销
    var counts [26]int

    // 3. s 加计数
    for i := 0; i < len(s); i++ {
        counts[s[i]-'a']++
    }

    // 4. t 减计数，一旦为负说明 t 中该字符超额
    for i := 0; i < len(t); i++ {
        counts[t[i]-'a']--
        if counts[t[i]-'a'] < 0 {
            return false
        }
    }
    return true
}