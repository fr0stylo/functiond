# functiond

Functiond is a Go library for running functions on pooled workers. Its deployment API registers worker sets as revisions and routes each call to the active revision. The example runner uses local shell workers and runs entirely on the host without opening a network port.

## Requirements

- Go 1.27 or later
- `/bin/sh` to run the example executable

The shell worker runs commands on the host as the current user. It does not isolate commands in containers, so only run it with trusted input.

## Build and run

Run the example rollout from the repository root.

```sh
go run ./...
```

The runner registers two revisions with one worker slot each. It activates v1 and holds a request open to verify that a second request times out waiting for the worker. It then activates v2 and checks that v2 serves a new call while the original v1 request finishes. Finally, it checks that v2 recovers from a failed shell command and an execution timeout, then deregisters the deployment and verifies shutdown.

A successful run ends with `rollout passed`. A failed check exits with a nonzero status. To build and run the same example as a binary, run the following commands.

```sh
make build
./bin/functiond
```

You can also build directly with `go build -o bin/functiond ./cmd/runner`.

## Development

```sh
make help       # Show available targets
make test       # Run all Go tests with coverage
make lint       # Run golangci-lint
make fmt        # Format Go source files
make generate   # Generate interface mocks
make clean      # Remove bin/
```

## Project structure

```text
cmd/runner/              Local rollout scenario
pkg/deployment/          Revision registration, activation, routing, and shutdown
pkg/execution/           Execution interface and result type
pkg/manager/             Named worker set registration and lookup
pkg/workerset/           Worker set lifecycle and per-request worker acquisition
pkg/pool/                Bounded resource pool and leases
pkg/runtime/             Worker interface
pkg/runtime/shell/       Local shell worker implementation
pkg/utils/               Shared synchronization and string utilities
```

## Current scope

This repository is an initial pool implementation and is under development. The example is not a production function service. Configuration is currently provided in code rather than through a CLI or environment variables.
