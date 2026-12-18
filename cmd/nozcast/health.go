package main

import (
	"cmp"
	"context"
	"fmt"
	"net"
	"net/http"
	"time"
)

// checkHealth asks the server running beside it whether it answers. It reads
// only the port, so it never touches the database.
func checkHealth(ctx context.Context, getenv func(string) string) error {
	_, port, err := net.SplitHostPort(cmp.Or(getenv("NOZCAST_ADDR"), ":8080"))
	if err != nil {
		return fmt.Errorf("NOZCAST_ADDR: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://127.0.0.1:"+port+"/healthz", nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("the server answers %s", resp.Status)
	}
	return nil
}
