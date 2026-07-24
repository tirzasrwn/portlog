package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"
)

const usage = `portlog -- fetch Portainer container logs from a copied curl command.

Usage:
  portlog [flags] <curl-command>
  pbpaste | portlog [flags]

Flags:
  -f            follow new log lines (polls every -i seconds)
  -i duration   poll interval for follow mode (default 2s)
  -n N          override tail=N from the URL (overrides tail only, not other params)
  -h            show this help

Examples:
  portlog 'curl "https://10.1.100.10:9443/api/endpoints/2/.../logs?tail=100" -b "auth_tokens=...; portainer_api_key=...; _gorilla_csrf=..." -H "X-CSRF-Token: ..." -k'
  portlog -f < curl.txt
  xclip -b -o | portlog -f -n 10
`

func main() {
	follow := flag.Bool("f", false, "follow new log lines")
	interval := flag.Duration("i", 2*time.Second, "poll interval for follow mode")
	tailN := flag.Int("n", 0, "override tail=N from the URL")
	flag.Usage = func() { fmt.Fprint(os.Stderr, usage) }
	flag.Parse()

	if flag.NArg() > 1 {
		fmt.Fprintln(os.Stderr, "portlog: too many arguments")
		flag.Usage()
		os.Exit(2)
	}

	var input string
	if flag.NArg() == 1 {
		input = flag.Arg(0)
	} else {
		b, err := io.ReadAll(os.Stdin)
		if err != nil {
			fmt.Fprintln(os.Stderr, "portlog: read stdin:", err)
			os.Exit(1)
		}
		input = string(b)
	}
	input = strings.TrimSpace(input)
	if input == "" {
		fmt.Fprintln(os.Stderr, "portlog: no curl command provided")
		flag.Usage()
		os.Exit(2)
	}

	req, err := parseCurl(input)
	if err != nil {
		fmt.Fprintln(os.Stderr, "portlog: parse:", err)
		os.Exit(1)
	}
	if *tailN > 0 {
		req.Params.Set("tail", strconv.Itoa(*tailN))
	}

	client := newClient(req)
	ctx := context.Background()

	if *follow {
		if err := followLogs(ctx, client, req, req.Params, *interval); err != nil {
			fmt.Fprintln(os.Stderr, "portlog:", err)
			os.Exit(1)
		}
		return
	}

	lines, err := fetchLogs(ctx, client, req, req.Params)
	if err != nil {
		fmt.Fprintln(os.Stderr, "portlog:", err)
		os.Exit(1)
	}
	writeLines(lines)
}
