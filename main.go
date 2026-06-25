package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	fs := flag.NewFlagSet("rescache", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	dir := fs.String("dir", "cache", "directory that holds cached responses")
	ttl := fs.Duration("ttl", 10*time.Minute, "freshness window for cached responses")
	timeout := fs.Duration("timeout", 15*time.Second, "HTTP request timeout")
	refresh := fs.Bool("refresh", false, "ignore a fresh cache entry and fetch again")
	method := fs.String("method", "GET", "HTTP method to use")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: rescache [flags] URL")
		return 2
	}
	if *ttl < 0 {
		fmt.Fprintln(os.Stderr, "rescache: ttl cannot be negative")
		return 2
	}
	cache, err := NewDiskCache(*dir, *ttl)
	if err != nil {
		fmt.Fprintln(os.Stderr, "rescache:", err)
		return 1
	}
	client := &http.Client{Timeout: *timeout}
	entry, hit, err := FetchJSON(context.Background(), client, strings.ToUpper(*method), fs.Arg(0), nil, *ttl, cache, *refresh)
	if err != nil {
		fmt.Fprintln(os.Stderr, "rescache:", err)
		return 1
	}
	if hit {
		fmt.Fprintln(os.Stderr, "cache hit")
	} else {
		fmt.Fprintln(os.Stderr, "cache miss")
	}
	var pretty bytes.Buffer
	if err := json.Indent(&pretty, entry.Body, "", "  "); err != nil {
		fmt.Fprintln(os.Stderr, "rescache: format response:", err)
		return 1
	}
	fmt.Println(pretty.String())
	return 0
}
