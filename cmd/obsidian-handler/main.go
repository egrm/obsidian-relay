package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/egrm/obsidian-relay/internal/wire"
)

const (
	obsidianBin    = "/Applications/Obsidian.app/Contents/MacOS/Obsidian"
	defaultTimeout = 60 * time.Second
)

func main() {
	f := os.NewFile(0, "socket")
	conn, err := net.FileConn(f)
	f.Close()
	if err != nil {
		os.Exit(1)
	}
	defer conn.Close()

	var req wire.Request
	if err := json.NewDecoder(conn).Decode(&req); err != nil {
		respond(conn, wire.Response{Stderr: "decode error: " + err.Error(), ExitCode: 1})
		return
	}

	if !obsidianRunning() {
		respond(conn, wire.Response{Stderr: "Obsidian app is not running\n", ExitCode: 1})
		return
	}

	timeout := defaultTimeout
	if req.Timeout > 0 {
		timeout = time.Duration(req.Timeout) * time.Second
	}

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, obsidianBin, req.Args...)
	cmd.Dir = req.Cwd
	cmd.Env = buildEnv()

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	exitCode := 0
	if err := cmd.Run(); err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
		} else {
			exitCode = 1
		}
	}

	respond(conn, wire.Response{
		Stdout:   stdout.String(),
		Stderr:   stderr.String(),
		ExitCode: exitCode,
	})
}

func respond(conn net.Conn, resp wire.Response) {
	json.NewEncoder(conn).Encode(resp)
}

func obsidianRunning() bool {
	err := exec.Command("pgrep", "-x", "Obsidian").Run()
	return err == nil
}

func buildEnv() []string {
	tmpdir := getTmpdir()
	home := os.Getenv("HOME")
	if home == "" {
		home = "/Users/" + os.Getenv("USER")
	}
	return []string{
		"HOME=" + home,
		"USER=" + os.Getenv("USER"),
		"PATH=/usr/bin:/bin:/usr/sbin:/sbin:/usr/local/bin",
		"TMPDIR=" + tmpdir,
		"LANG=en_US.UTF-8",
	}
}

func getTmpdir() string {
	out, err := exec.Command("getconf", "DARWIN_USER_TEMP_DIR").Output()
	if err != nil {
		return "/tmp"
	}
	return strings.TrimSpace(string(out))
}
