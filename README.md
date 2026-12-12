# functiond

Functiond is a Go library for running functions on pooled workers. Its deployment API registers worker sets as revisions and routes each call to the active revision. The example runner uses local shell workers and exports execution spans over OTLP/HTTP.

## Requirements

- Go 1.27 or later
- `/bin/sh` to run the example executable

The shell worker runs commands on the host as the current user. It does not isolate commands in containers, so only run it with trusted input.

## Build and run

In OpenObserve, open **Data sources → Custom → Traces → OTLP HTTP** and copy the authorization value. Set the organization in the base endpoint and the trace stream in the headers. The exporter appends `/v1/traces` to `OTEL_EXPORTER_OTLP_ENDPOINT`.

```sh
export OTEL_EXPORTER_OTLP_ENDPOINT='http://openobserve.lan/api/default'
export OTEL_EXPORTER_OTLP_HEADERS='authorization=Basic%20<base64-token>,stream-name=<stream>'
```

Run the example rollout from the repository root. In OpenObserve’s **Traces** view, select the configured stream and look for service `functiond` and span `execution`.

```sh
go run ./cmd/runner
```

The runner registers two revisions with one worker slot each. It activates v1 and holds a request open to verify that a second request times out waiting for the worker. It then activates v2 and checks that v2 serves a new call while the original v1 request finishes. Finally, it checks that v2 recovers from a failed shell command and an execution timeout, then deregisters the deployment and verifies shutdown.

A successful run ends with `rollout passed`. A failed check exits with a nonzero status. To build and run the same example as a binary, run the following commands.

```sh
make build
./bin/functiond
```

You can also build directly with `go build -o bin/functiond ./cmd/runner`.

## Executing a request

Once the manager has a deployment registered as `test` and a revision is active, create a reusable caller. This example uses the same logging middleware as the runner.

```go
caller := execution.NewExec(registry, "test", middleware.Logger(slog.Default()))
req, err := execution.FormRequest([]byte("printf hello"))
if err != nil {
    return nil, err
}
return caller.Execute(ctx, req)
```

`FormRequest` assigns a UUIDv7 to each new request, including requests with identical payloads. `NewExec` builds the middleware chain once. With middleware A followed by B, a call enters A, enters B, then looks up the deployment by name. The deployment forwards the request to its active revision. On return, B finishes before A. The runner’s logger records the request ID and elapsed time so a caller can match an execution log to its request.

The worker set waits for a lease under the caller’s context. Once it acquires a lease, it starts the execution timeout and releases the lease when the call returns. A failed shell command returns both an error and a result containing the original request ID, combined stdout and stderr, and a wrapped error in `Result.Err`. A failure to acquire a lease can return a nil result.

After successful deregistration, the same caller’s next lookup returns `manager.ErrorDeploymentNotExists`. In that case, `Exec` returns the lookup error together with a result carrying the request ID.

## QUIC client and server

From the repository root, generate a local CA and separate server and client credentials with OpenSSL, then start the server.

```sh
./scripts/quic-dev-certs.sh
go run ./cmd/quic-server
```

In a second terminal at the repository root, start the client.

```sh
go run ./cmd/quic-client
```

The client connects to UDP `127.0.0.1:4443`. Both peers verify certificates. The server opens a stream and sends `ping`. The client replies with `pong`. Restart the server while the client is running to see the exchange repeat after reconnection.

Both commands support `-addr`, `-ca`, `-cert`, and `-key`. For separate hosts, bind the server to a reachable UDP address and use a server certificate covering its DNS name or IP. The client also accepts `-server-name` to specify the expected certificate name. Each peer needs its own certificate and private key plus the public CA certificate. Keep the CA signing key on the issuing machine.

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
pkg/execution/           Named execution wrapper, middleware chain, requests, and results
pkg/middleware/          Request logging with slog
pkg/manager/             Named worker set registration and lookup
pkg/workerset/           Worker set lifecycle and per-request worker acquisition
pkg/pool/                Bounded resource pool and leases
pkg/runtime/             Worker interface
pkg/runtime/shell/       Local shell worker implementation
pkg/utils/               Shared synchronization and string utilities
```

## Current scope

This repository is an initial pool implementation and is under development. The example is not a production function service. The runner configures the worker pool in code and reads trace exporter settings from the environment.
