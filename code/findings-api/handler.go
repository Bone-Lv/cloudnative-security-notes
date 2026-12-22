package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

// 要用到的结构体
type hostCount struct {
	Host  string `json:"host"`
	Count int    `json:"count"`
}

type statsResponse struct {
	Total      int            `json:"total"`
	UniqueCVE  int            `json:"unique_cve"`
	BySeverity map[string]int `json:"by_severity"`
	ByHost     []hostCount    `json:"by_host"`
}

func findings(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		getFindings(w, r)
	case http.MethodPost:
		postFindings(w, r)
	default:
		http.Error(w, "method not allowed:", http.StatusMethodNotAllowed)
	}
}

func postFindings(w http.ResponseWriter, r *http.Request) {

	// 解析出请求体
	var finding Finding
	if err := json.NewDecoder(r.Body).Decode(&finding); err != nil {
		http.Error(w, "invalid request body: "+err.Error(), http.StatusBadRequest)
		return
	}
	finding.Host = strings.TrimSpace(finding.Host)

	// 校验参数
	if err := validateFinding(finding); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	// 写入内存
	mu.Lock()
	allFindings = append(allFindings, finding)
	mu.Unlock()

	// 写response
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	if err := json.NewEncoder(w).Encode(finding); err != nil {
		log.Printf("encode created finding: %v", err)
	}
}

func getFindings(w http.ResponseWriter, r *http.Request) {

	// 校验请求参数
	q := r.URL.Query()
	host := q.Get("host")

	// 校验最小等级
	var severityOrder = []string{"low", "medium", "high"}
	min := q.Get("min")
	if min == "" {
		min = "low"
	}
	minRank := slices.Index(severityOrder, min)
	if minRank < 0 {
		http.Error(w, "invalid min: use low, medium or high", http.StatusBadRequest)
		return
	}

	// 校验port
	port := 0
	if s := q.Get("port"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > 65535 {
			http.Error(w, "invalid port", http.StatusBadRequest)
			return
		}
		port = n
	}

	// 根据请求参数过滤数据
	mu.Lock()
	list := filterFindings(allFindings, minRank, host, port)
	mu.Unlock()

	// 读出数据之后再设响应头、写 JSON
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(list); err != nil {
		log.Printf("encode findings: %v", err)
	}
}

func health(w http.ResponseWriter, r *http.Request) {
	// 判断请求方法对不对
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(map[string]string{"status": "ok"}); err != nil {
		log.Printf("encode health: %v", err)
	}
}

func stats(w http.ResponseWriter, r *http.Request) {
	// 判断请求方法对不对
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// 读取变量
	mu.Lock()
	findings := make([]Finding, len(allFindings))
	copy(findings, allFindings)
	mu.Unlock()

	// 先定义统计数量变量
	unique := make(map[string]struct{})                            // 统计唯一cve数
	bySeverity := map[string]int{"low": 0, "medium": 0, "high": 0} // 统计各个危险程度的数量
	byHost := make(map[string]int)                                 // 统计每个主机错误数量

	// 聚合
	for _, f := range findings {
		// 判断cve是否为空
		if f.CVE != "" {
			unique[f.CVE] = struct{}{}
		}

		// 统计byServerity
		if f.Severity != "" {
			bySeverity[f.Severity] += 1
		}

		// 统计byHost
		if f.Host != "" {
			byHost[f.Host] += 1
		}
	}

	// 组装并排序counts
	counts := make([]hostCount, 0, len(byHost))
	for host, n := range byHost {
		counts = append(counts, hostCount{Host: host, Count: n})
	}
	slices.SortFunc(counts, func(x, y hostCount) int {
		if c := cmp.Compare(y.Count, x.Count); c != 0 {
			return c
		}
		return cmp.Compare(x.Host, y.Host)
	})

	// 组装body
	out := statsResponse{
		Total:      len(findings),
		UniqueCVE:  len(unique),
		BySeverity: bySeverity,
		ByHost:     counts,
	}

	// 写响应体
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(out); err != nil {
		log.Printf("writng response: %v", err)
		return
	}

}

func validateFinding(f Finding) error {

	// 检查host
	if strings.TrimSpace(f.Host) == "" {
		return errors.New("invalid host(not empty)")
	}
	if f.Port < 1 || f.Port > 65535 {
		return errors.New("invalid port(1 - 65535)")
	}
	switch f.Severity {
	case "low", "medium", "high":
	default:
		return errors.New("invalid severity(low/medium/high)")
	}
	return nil
}
