# functiond

Functiond is an early Go implementation of a worker pool for function execution. Its core packages provide worker orchestration, resource pooling, and a local shell worker used to exercise the pool. The project is focused on the pool and orchestration layer. It does not currently provide an HTTP service or a deployment API.

## Requirements

- Go 1.27 or later
- `/bin/sh` to run the example executable

The shell worker runs commands on the host as the current user. It does not isolate commands in containers, so only run it with trusted input.

## Build and run

Build the example executable and run it with:

```sh
make build
./bin/functiond
```

The example creates a worker set with a concurrency limit of 50, runs ten sample shell commands, waits for them to finish, and then stays alive for 30 seconds. It does not start a server or listen on a network port.

To build directly with Go:

```sh
go build -o bin/functiond ./cmd/runner
```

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
cmd/runner/              Example program using the shell worker
pkg/orchestration/       Worker interfaces, manager, worker set, and pool
pkg/runtime/shell/       Local shell worker implementation
pkg/utils/               Shared synchronization utilities
```

The pool and orchestration packages are the main implementation. The shell runtime provides a concrete worker for local development and exercising worker creation, execution, and cleanup.

## Current scope

This repository is an initial pool implementation and is under development. The example is not a production function service. Configuration is currently provided in code rather than through a CLI or environment variables.
