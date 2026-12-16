package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"slices"
)

type Finding struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Severity string `json:"severity"`
	CVE      string `json:"cve"`
}

func main() {

	if err := run(); err != nil {
		switch {
		case errors.Is(err, os.ErrNotExist):
			fmt.Fprintln(os.Stderr, "JSON文件不存在:", err)
		case errors.Is(err, os.ErrPermission):
			fmt.Fprintln(os.Stderr, "没有读取JSON文件的权限:", err)
		default:
			fmt.Fprintln(os.Stderr, err)
		}
		os.Exit(1)
	}
}
func run() error {
	// 声明参数标志
	minSeverityFlag := flag.String("min", "low", "严重级别")
	file := flag.String("file", "findings.json", "要分析的 JSON 文件")
	flag.Parse()

	// 读取JSON文件
	f, err := os.Open(*file)
	if err != nil {
		return fmt.Errorf("读取%s文件:%w", *file, err)
	}
	defer f.Close()

	// 定义一个切片来存储解析后的JSON数据
	var findings []Finding
	if err := json.NewDecoder(f).Decode(&findings); err != nil {
		return fmt.Errorf("解析%s文件:%w", *file, err)
	}

	// 过滤严重级别
	severities := []string{"low", "medium", "high"}
	rank := slices.Index(severities, *minSeverityFlag)
	if rank < 0 {
		return fmt.Errorf("未知的严重级别:%s", *minSeverityFlag)
	}
	var temp []Finding
	for _, item := range findings {
		idx := slices.Index(severities, item.Severity)
		if idx >= rank {
			temp = append(temp, item)
		} else if idx < 0 {
			fmt.Fprintf(os.Stderr, "未知的严重级别:%s已跳过\n", item.Severity)
		}
	}
	findings = temp

	// 统计并打印findings的个数
	length := len(findings)
	if length == 0 {
		fmt.Println("共0条")
		fmt.Println("唯一CVE:0个")
		return nil
	}
	fmt.Printf("共%d条\n", length)

	// 统计并打印唯一CVE个数
	CVEMap := make(map[string]struct{}, len(findings))
	for _, item := range findings {
		if item.CVE != "" {
			CVEMap[item.CVE] = struct{}{}
		}
	}
	fmt.Printf("唯一CVE:%d个\n\n", len(CVEMap))

	// 按严重级别统计
	severityCount := make(map[string]int, 3)
	for _, item := range findings {
		severityCount[item.Severity]++
	}
	// 打印按严重级别统计的结果
	fmt.Println("按严重级别:")
	// 按照严重级别排序
	for i := len(severities) - 1; i >= rank; i-- {
		fmt.Printf("%s\t\t%d (%.1f%%)\n",
			severities[i], severityCount[severities[i]], float64(severityCount[severities[i]])/float64(len(findings))*100)
	}
	fmt.Println()

	// 按主机统计
	hostCount := make(map[string]int)
	for _, item := range findings {
		hostCount[item.Host]++
	}
	// 将map放进切片
	type kv struct {
		host  string
		count int
	}
	kvs := make([]kv, 0, len(hostCount))
	for host, count := range hostCount {
		kvs = append(kvs, kv{host, count})
	}

	// 排序
	compare := func(i, j kv) int {
		// 先按照次数排序(降序)
		if c := cmp.Compare(j.count, i.count); c != 0 {
			return c
		}
		// 再按照主机排序(升序)
		return cmp.Compare(i.host, j.host)
	}
	slices.SortFunc(kvs, compare)

	// 打印按主机统计的结果
	fmt.Println("按主机:")
	for _, item := range kvs {
		fmt.Printf("%s\t\t%d\n", item.host, item.count)
	}

	return nil
}
