# obsidian-relay

A Go relay that lets [Claude Code](https://claude.ai/code) communicate with the [Obsidian CLI](https://github.com/obsidianmd/obsidian-api) from inside its macOS sandbox.

## The Problem

Claude Code runs under a macOS [Seatbelt](https://www.manpagez.com/man/7/sandbox/) sandbox. That sandbox permits outbound TCP connections to localhost, but blocks Unix socket connections and arbitrary process execution. Obsidian's CLI communicates with the running Obsidian app through a Unix domain socket (`SingletonSocket`), which Claude Code cannot reach.

The result: Claude Code cannot use the Obsidian CLI directly, even when Obsidian is running and the CLI is installed.

## The Solution

obsidian-relay bridges the gap using **launchd inetd-style socket activation**. launchd holds a TCP socket on `127.0.0.1:47291` permanently. When a connection arrives, launchd spawns a fresh `obsidian-handler` process with the socket passed as stdin. The handler runs the Obsidian CLI binary, streams the result back over the connection, and exits.

From inside the sandbox, Claude Code runs the `obsidian` client binary — a drop-in replacement for the shell wrapper — which connects via TCP, sends the command arguments as JSON, and receives stdout/stderr/exit code back. The sandbox sees only a plain TCP connection to localhost.

Benefits of this architecture:
- **Zero idle memory.** No persistent daemon process. launchd holds the socket; handlers only exist while serving a request.
- **No crash recovery.** Nothing to crash. launchd restarts on the next connection automatically.
- **Clean fallback.** If the relay is unavailable, the `obsidian` client falls back to `syscall.Exec` and runs the Obsidian binary directly. Outside the sandbox, it just works.

## Why Go over Python

The original relay was a Python HTTP server — a persistent daemon that had to be kept running, recovered on crash, and carried a Python runtime. The Go rewrite compiles to two static binaries with no runtime dependencies. Cold start for `obsidian-handler` is around 10–20ms, imperceptible to users. The inetd model also eliminates the need for any daemon management.

## Architecture

```
Claude Code (sandboxed)
    |
    | TCP :47291
    v
launchd (holds socket, never sleeps)
    |
    | spawns per connection
    v
obsidian-handler (reads stdin=socket, runs Obsidian CLI, writes response, exits)
```

Two binaries are produced:

- **`obsidian`** — the client. Drop-in replacement for the existing `obsidian` shell wrapper. Connects to `127.0.0.1:47291`, sends a JSON request, reads the JSON response, mirrors stdout/stderr, and exits with the correct code. Falls back to direct `syscall.Exec` if the relay is not reachable.
- **`obsidian-handler`** — the server side. Spawned by launchd with the accepted connection on fd 0. Decodes the request, checks that Obsidian is running, executes the CLI binary, and encodes the response.

## Protocol

The wire protocol is newline-delimited JSON over a plain TCP stream. One request per connection.

**Request** (client to handler):

```json
{"args": ["vault", "info=name"], "cwd": "/Users/alice/projects/notes", "timeout": 60}
```

| Field     | Type     | Description                                      |
|-----------|----------|--------------------------------------------------|
| `args`    | string[] | CLI arguments, passed directly to Obsidian       |
| `cwd`     | string   | Working directory for the Obsidian process       |
| `timeout` | int      | Seconds before the handler kills the process (0 = default 60s) |

**Response** (handler to client):

```json
{"stdout": "The Garden\n", "stderr": "", "exitCode": 0}
```

| Field      | Type   | Description                        |
|------------|--------|------------------------------------|
| `stdout`   | string | Captured standard output           |
| `stderr`   | string | Captured standard error            |
| `exitCode` | int    | Exit code of the Obsidian process  |

If Obsidian is not running, the handler returns `exitCode: 1` with `stderr: "Obsidian app is not running\n"`.

## How it works

Three components work together:

```
1. launchd
   - Holds TCP socket on 127.0.0.1:47291 permanently (survives across logins, never idles out)
   - Spawns obsidian-handler for each incoming connection

2. obsidian-handler
   - Short-lived process, one per request
   - Receives accepted connection on fd 0 (stdin)
   - Decodes JSON request, runs the Obsidian CLI binary, encodes response
   - Exits when done; no cleanup, no state

3. obsidian (client binary)
   - Drop-in replacement for any shell wrapper at ~/.local/bin/obsidian
   - Called by Claude Code (or any tool) as if it were the standard Obsidian CLI
   - Connects to 127.0.0.1:47291, sends args as JSON, reads response, mirrors stdout/stderr
   - Falls back to direct syscall.Exec if the relay is not reachable (works fine outside the sandbox)
```

From Claude Code's perspective: it runs `obsidian vault info=name` and gets back the result. It sees only a TCP connection to localhost — which the Seatbelt sandbox permits — never a Unix socket or a subprocess exec.

## Full setup from scratch

### Prerequisites

- macOS (launchd and Seatbelt are macOS-specific)
- Obsidian.app installed at `/Applications/Obsidian.app`
- Go 1.22 or later (`brew install go` if needed)
- `~/.local/bin` exists and is on your `PATH`

To add `~/.local/bin` to your PATH if it is not already there, add this line to `~/.zshrc` (or `~/.bash_profile`):

```bash
export PATH="$HOME/.local/bin:$PATH"
```

### Install

```bash
git clone https://github.com/egrm/obsidian-relay
cd obsidian-relay
make install
```

`make install` does the following in order:

1. Builds `obsidian` and `obsidian-handler` from source.
2. Copies both binaries to `~/.local/bin/`.
3. Renders `launchd/md.obsidian.relay.plist.tmpl` into `~/Library/LaunchAgents/md.obsidian.relay.plist`, substituting the correct paths for your user.
4. Runs `launchctl bootstrap gui/$(id -u) ...` to register and immediately start the service.

The socket at `127.0.0.1:47291` is available as soon as `make install` returns.

### Verify

Check that launchd is holding the socket:

```bash
launchctl print gui/$(id -u)/md.obsidian.relay
```

The output should show `state = waiting` (waiting for connections) and the socket listed under `sockets`.

With Obsidian running, test an end-to-end command:

```bash
obsidian version
```

### Subsequent logins

The launchd service is registered as a LaunchAgent, so it loads automatically at login. No further setup is needed.

### Build universal binary

To build a fat binary (arm64 + amd64) for distribution:

```bash
make universal
```

## Requirements

- macOS (uses launchd and macOS Seatbelt)
- Go 1.22 or later
- Obsidian.app installed at `/Applications/Obsidian.app`
- Obsidian must be running when commands are invoked

## Uninstall

```bash
make uninstall
```

Removes the launchd service, the plist, and both binaries from `~/.local/bin/`.

## Logs

Handler output is written to `~/.local/log/obsidian-handler.log`.

## License

MIT
