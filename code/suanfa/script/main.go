package main

func isAnagram(s string, t string) bool {
	if len(s) != len(t) {
		return false
	}
    var yuanzu [26]int 

	for i := 0; i < len(s); i++ {
		yuanzu[s[i]-'a']++
	}

	for i := 0; i < len(t); i++ {
		yuanzu[t[i]-'a']--
		if yuanzu[t[i]-'a'] < 0 {
			return false
		}
	}
	return true
}
