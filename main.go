package main

import (
	"context"
	"errors"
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
  portlog [flags] <service>
  portlog --service <name> [flags]
  portlog --list
  portlog ui [--addr 127.0.0.1:0] [--no-open]
  pbpaste | portlog [flags]

Flags:
  -f            follow new log lines (polls every -i seconds)
  -i duration   poll interval for follow mode (default 2s)
  -n N          override tail=N from the URL (overrides tail only, not other params)
  --list        list stored service names (uses curls/<name>.curl in $PWD)
  --service     use the stored curl for this name
  -h            show this help

Examples:
  portlog 'curl "https://10.1.100.10:9443/api/endpoints/2/.../logs?tail=100" -b "auth_tokens=...; portainer_api_key=...; _gorilla_csrf=..." -H "X-CSRF-Token: ..." -k'
  portlog -f < curl.txt
  xclip -b -o | portlog -f -n 10
  portlog ui && portlog api -n 50
`

func main() {
	if len(os.Args) > 1 && os.Args[1] == "ui" {
		if err := runUI(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "portlog:", err)
			os.Exit(1)
		}
		return
	}

	follow := flag.Bool("f", false, "follow new log lines")
	interval := flag.Duration("i", 2*time.Second, "poll interval for follow mode")
	tailN := flag.Int("n", 0, "override tail=N from the URL")
	list := flag.Bool("list", false, "list stored service names")
	service := flag.String("service", "", "use the stored curl for this service name")
	flag.Usage = func() { fmt.Fprint(os.Stderr, usage) }
	flag.Parse()

	if *list {
		if err := printServices(os.Stdout, defaultStoreDir); err != nil {
			fmt.Fprintln(os.Stderr, "portlog:", err)
			os.Exit(1)
		}
		return
	}

	if flag.NArg() > 1 {
		fmt.Fprintln(os.Stderr, "portlog: too many arguments")
		flag.Usage()
		os.Exit(2)
	}

	var input, source string
	switch {
	case *service != "" && flag.NArg() == 1:
		fmt.Fprintln(os.Stderr, "portlog: give either --service or a positional argument, not both")
		os.Exit(2)
	case *service != "":
		text, err := readService(defaultStoreDir, *service)
		source, _ = servicePath(defaultStoreDir, *service)
		if err != nil {
			fmt.Fprintln(os.Stderr, "portlog: no stored curl for", strconv.Quote(*service)+";", "run portlog --list or portlog ui")
			os.Exit(1)
		}
		input = text
	case flag.NArg() == 1:
		text, src, err := resolveInputArg(flag.Arg(0), defaultStoreDir)
		source = src
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				fmt.Fprintln(os.Stderr, "portlog: no stored curl for", strconv.Quote(flag.Arg(0))+";", "run portlog --list or portlog ui")
			} else {
				fmt.Fprintln(os.Stderr, "portlog:", err)
			}
			os.Exit(1)
		}
		input = text
	default:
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

	req, err := parseInput(input, source)
	if err != nil {
		fmt.Fprintln(os.Stderr, "portlog:", err)
		os.Exit(1)
	}
	if err := prepareLogsRequest(req); err != nil {
		fmt.Fprintln(os.Stderr, "portlog:", err)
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

// resolveInputArg returns an inline curl unchanged, otherwise reads the stored
// curl for a service name in dir.
func resolveInputArg(arg, dir string) (text, source string, err error) {
	trimmed := strings.TrimSpace(arg)
	if strings.HasPrefix(strings.ToLower(trimmed), "curl") {
		return trimmed, "", nil
	}
	text, err = readService(dir, trimmed)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", "", fmt.Errorf("no stored curl for %q: %w", trimmed, err)
		}
		return "", "", err
	}
	source, _ = servicePath(dir, trimmed)
	return text, source, nil
}

// parseInput parses a curl, naming the file when it came from the store.
func parseInput(text, source string) (*Request, error) {
	req, err := parseCurl(text)
	if err != nil {
		if source != "" {
			return nil, fmt.Errorf("%s: %w", source, err)
		}
		return nil, err
	}
	return req, nil
}

// printServices writes stored service names, one per line, never contents.
func printServices(w io.Writer, dir string) error {
	names, err := listServices(dir)
	if err != nil {
		return err
	}
	for _, n := range names {
		if _, err := fmt.Fprintln(w, n); err != nil {
			return err
		}
	}
	return nil
}
