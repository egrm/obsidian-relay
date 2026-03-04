package main

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"syscall"
	"time"

	"github.com/egrm/obsidian-relay/internal/wire"
)

const (
	obsidianBin = "/Applications/Obsidian.app/Contents/MacOS/Obsidian"
	relayAddr   = "127.0.0.1:47291"
	dialTimeout = 2 * time.Second
	reqTimeout  = 60
)

func main() {
	conn, err := net.DialTimeout("tcp", relayAddr, dialTimeout)
	if err != nil {
		fallback()
	}
	defer conn.Close()

	cwd, _ := os.Getwd()
	req := wire.Request{
		Args:    os.Args[1:],
		Cwd:     cwd,
		Timeout: reqTimeout,
	}

	if err := json.NewEncoder(conn).Encode(req); err != nil {
		fallback()
	}

	var resp wire.Response
	if err := json.NewDecoder(conn).Decode(&resp); err != nil {
		fmt.Fprintf(os.Stderr, "obsidian: relay decode error: %v\n", err)
		os.Exit(1)
	}

	os.Stdout.WriteString(resp.Stdout)
	os.Stderr.WriteString(resp.Stderr)
	os.Exit(resp.ExitCode)
}

func fallback() {
	env := os.Environ()
	args := append([]string{obsidianBin}, os.Args[1:]...)
	if err := syscall.Exec(obsidianBin, args, env); err != nil {
		fmt.Fprintf(os.Stderr, "obsidian: exec failed: %v\n", err)
		os.Exit(1)
	}
}
