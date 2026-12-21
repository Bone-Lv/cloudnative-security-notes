package main

import (
	"encoding/json"
	"fmt"
	"os"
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
