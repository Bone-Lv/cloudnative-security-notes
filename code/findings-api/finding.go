package main

import (
	"encoding/json"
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

func LoadFindings(path string) ([]Finding, error) {
	// 打开文件
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("读取文件%s:%w", path, err)
	}
	defer f.Close()

	// 解析文件
	var findings []Finding
	err = json.NewDecoder(f).Decode(&findings)
	if err != nil {
		return nil, fmt.Errorf("解析文件%s: %w", path, err)
	}

	return findings, nil

}

func filterFindings(fingdings []Finding, minRank int, host string, port int) []Finding {
	severityOrder := []string{"low", "medium", "high"}
	out := make([]Finding, 0)
	for _, f := range fingdings {
		idx := slices.Index(severityOrder, f.Severity)
		if idx < minRank {
			continue
		}
		if host != "" && host != f.Host {
			continue
		}
		if port != 0 && port != f.Port {
			continue
		}
		out = append(out, f)
	}
	return out
}
