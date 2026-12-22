package main

import (
	"context"
	"errors"
	"fmt"
	"time"
)

func main() {
	cases := []struct{ op, timeout time.Duration }{
		{200 * time.Millisecond, 50 * time.Millisecond},
		{50 * time.Millisecond, 300 * time.Millisecond},
	}
	for _, c := range cases {
		ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
		data, err := waitdata(ctx, c.op)
		fmt.Printf("got: %s err=%v deadline=%t\n", data, err, errors.Is(err, context.DeadlineExceeded))
		cancel()
	}
}

func waitdata(ctx context.Context, d time.Duration) (string, error) {
	c := make(chan string, 1)
	go func() {
		time.Sleep(d)
		c <- "data"
	}()

	select {
	case <-c:
		return "data", nil
	case <-ctx.Done():
		// ctx可以往下传
		return "", fmt.Errorf("超时返回: %w", ctx.Err())
	}
}
