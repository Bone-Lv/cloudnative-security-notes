package main

import "fmt"

func main() {
	f := Finding{Host: "10.0.0.1", Port: 22, Severity: "medium"}
	var l Labeler = &f
	// 打印标签信息
	fmt.Println(l.Label())

	// 升级severity并打印
	f.Escalate()
	fmt.Println(f.Label())

	// 测试类型断言
	var x any = &f
	if l2, ok := x.(Labeler); ok {
		fmt.Println(l2.Label())
	}
	_, ok := x.(int)
	fmt.Printf("ok==%t\n", ok)

}
