package main

import "fmt"

type Finding struct {
	Host     string
	Port     int
	Severity string
}

type Labeler interface {
	Label() string
}

func (f Finding) Label() string {
	return fmt.Sprintf("%s:%d[%s]", f.Host, f.Port, f.Severity)
}

func (f *Finding) Escalate() {
	f.Severity = "high"
}
