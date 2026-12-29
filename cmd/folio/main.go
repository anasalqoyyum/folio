package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

const version = "0.1.1"

const usage = `folio upload [--title "Title"] FILE
folio --version

Upload a private .html, .htm, .md or .markdown file up to 4 MiB.
Set FOLIO_URL and FOLIO_TOKEN for a remote server. Local uploads
use http://127.0.0.1:4545 and ~/.config/folio/agent.env.`

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "folio:", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		fmt.Fprintln(out, usage)
		return nil
	}
	if args[0] == "--version" || args[0] == "version" {
		fmt.Fprintln(out, version)
		return nil
	}
	if args[0] != "upload" {
		return errors.New(usage)
	}

	flags := flag.NewFlagSet("upload", flag.ContinueOnError)
	flags.Usage = func() { fmt.Fprintln(out, usage) }
	title := flags.String("title", "", "artifact title")
	if err := flags.Parse(args[1:]); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if flags.NArg() != 1 {
		return errors.New(usage)
	}

	path := flags.Arg(0)
	ext := filepath.Ext(path)
	format := map[string]string{
		".htm":      "html",
		".html":     "html",
		".md":       "markdown",
		".markdown": "markdown",
	}[strings.ToLower(ext)]
	if format == "" {
		return errors.New("expected an HTML or Markdown file")
	}
	if *title == "" {
		*title = strings.TrimSuffix(filepath.Base(path), ext)
	}

	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, (4<<20)+1))
	if err != nil {
		return err
	}
	if len(data) == 0 || len(data) > 4<<20 || !utf8.Valid(data) {
		return errors.New("expected nonempty UTF-8 content up to 4 MiB")
	}

	base := strings.TrimRight(os.Getenv("FOLIO_URL"), "/")
	token := os.Getenv("FOLIO_TOKEN")
	if base == "" {
		base = "http://127.0.0.1:4545"
		if token == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				return err
			}
			config, err := os.ReadFile(filepath.Join(home, ".config", "folio", "agent.env"))
			if err == nil {
				for line := range strings.SplitSeq(string(config), "\n") {
					if v, ok := strings.CutPrefix(line, "AGENT_TOKEN="); ok {
						token = strings.TrimSpace(v)
					}
				}
			}
		}
	}

	u, err := url.Parse(base)
	if err != nil || u.Hostname() == "" || u.User != nil ||
		u.RawQuery != "" || u.Fragment != "" || u.Path != "" ||
		(u.Scheme != "https" && base != "http://127.0.0.1:4545") {
		return errors.New("FOLIO_URL must be an HTTPS origin or http://127.0.0.1:4545")
	}
	if token == "" {
		return errors.New("set FOLIO_TOKEN to your agent token")
	}

	body, err := json.Marshal(map[string]string{
		"title":   *title,
		"format":  format,
		"content": string(data),
	})
	if err != nil {
		return err
	}

	r, err := http.NewRequest("POST", base+"/api/artifacts", bytes.NewReader(body))
	if err != nil {
		return err
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer "+token)

	client := http.Client{
		Timeout: 45 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	res, err := client.Do(r)
	if err != nil {
		return err
	}
	defer res.Body.Close()

	var result struct{ URL, Error string }
	err = json.NewDecoder(io.LimitReader(res.Body, 8192)).Decode(&result)
	if res.StatusCode != 201 {
		if result.Error != "" {
			return errors.New(result.Error)
		}
		return fmt.Errorf("upload failed (%s)", res.Status)
	}
	if err != nil || result.URL == "" {
		return errors.New("missing artifact URL in response")
	}
	fmt.Fprintln(out, result.URL)
	return nil
}
