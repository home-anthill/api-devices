# AGENTS.md

Use ASCII hyphen-minus (U+002D, `-`) for minus signs in project files. Replace Unicode minus signs (U+2212) with ASCII hyphen-minus when editing.

Assume the current design and data format in code changes and explanations. Omit legacy compatibility, fallbacks, and migration paths unless the user explicitly requests them.

This file provides guidance to agents when working with code in this repository.

## Project Overview

**api-devices** is a gRPC microservice in the home-anthill home automation platform. It manages device registration and control, using MongoDB for persistence and MQTT for device communication. Written in Go 1.26.2.

## Build & Development Commands

**First time setup:**
```bash
make deps           # Install dev tools (shadow, staticcheck, air, go-cover-treemap) and update modules
```

**Common commands:**
```bash
make build          # Generate protobuf, vet, lint, then compile to ./build/api-devices
make run            # Generate protobuf, vet, lint, then start with air (hot-reload)
make test           # Generate protobuf, vet, lint, run tests with race detection and coverage (sets ENV=testing)
make proto          # Regenerate Go code from .proto files
make vet            # Run go vet + shadow analysis
make lint           # Run staticcheck
make check          # Run govulncheck to find vulnerabilities
```

**Run a single test:**
```bash
ENV=testing go test -v -count=1 -run "TestName" ./...
```

**Test framework:** Ginkgo v2 (BDD) + Gomega for integration tests; standard Go tests are used where simpler unit coverage is sufficient. Integration tests require a running MongoDB replica set and use `controllers-test` when `ENV=testing`. Coverage is generated to `./coverage/` (HTML + SVG treemap).

## Architecture

### Startup Sequence

1. `initialization/start.go` loads the environment, opens MongoDB, ensures command indexes, and constructs the stores, MQTT client, and controller command service.
2. MQTT connects and subscribes to acknowledgments before gRPC starts serving. `initialization/server.go` registers device, registration, and health handlers.
3. `main.go` serves gRPC, handles termination signals, and closes gRPC, MQTT, and MongoDB.

### gRPC Services

- `api/device_handler.go` implements `GetValue`, `DeleteValue`, `SetValues`, and `GetCommand`. It maps requests and responses, handles gRPC errors, and delegates command behavior to `controllercommands.Service`.
- `api/registration_handler.go` validates registration requests and delegates controller upserts to the controller store.
- Protobuf contracts and generated files live in `api/device/` and `api/register/`.

### Controller Commands

- `controllercommands/service.go` validates and signs batches, reserves one pending command per device, publishes the command, and reports its status. The maximum batch size is four features.
- `controllercommands/acknowledgment.go` verifies the device, command, timestamp, signature, and applied values before completing a command.
- `controllercommands/signing.go` owns the MQTT wire format and signing rules.
- `mqttclient/` owns broker configuration, connection, subscriptions, and publishing. The same command service instance handles RPC submissions and MQTT acknowledgments.
- Commands publish to `devices/{uuid}/values` at QoS 0. Signed replies arrive on `devices/{uuid}/acks/{commandId}`. Publish success leaves the command pending.

### MongoDB

- The database is `controllers`, or `controllers-test` when `ENV=testing`.
- `db/controllers.go` owns the `controllers` collection. `db/controller_commands.go` owns `controller_commands`, its pending-command index, expiry, and completion transaction.
- A verified acknowledgment completes the pending record and writes confirmed controller values in one transaction. Integration tests require MongoDB transaction support.

## Docker

Multi-stage Dockerfile:
- **Builder stage**: Go 1.26.2 Alpine container, installs protoc tooling, verifies modules, and compiles the binary
- **Runtime stage**: Hardened Alpine base image (`dhi.io/alpine-base:3.23`)
  - Runs as non-root (UID 65534/nobody)
  - Pre-creates `/logs` directory owned by `nobody`
  - Sets `ENV=prod` and `LOG_FOLDER=/logs/` as defaults
  - Published to Docker Hub as `ks89/api-devices:{tag}`

## Testing

**Setup**: MongoDB replica set must be running for integration tests that exercise MongoDB behavior.

**Test structure:**
- **Repository tests** run with `make test`: generates protobuf, runs vet, shadow, staticcheck, then `ENV=testing go test -v -race -count=1 -coverpkg ./... -coverprofile ./coverage/profile.cov ./...`
- **Integration tests** in `integration_tests/`: Connect to real MongoDB (replica set required for transaction-capable CI setups)
  - Use `controllers-test` database (auto-created on first run)
  - Ginkgo v2 (BDD) test framework with Gomega matchers
  - Test suites in `*_test.go` files; main suite in `tests_suite_test.go`
- **MQTT unit tests** in `mqttclient/`: Validate UUID rejection/acceptance with the mock MQTT client
- **MQTT mocking** via `testutils/mqtt_client_mock.go`: Fully mocked, no broker required
- **DB helpers** in `testutils/db_utils.go`: Drop collections, find documents, insert test data

**Coverage**: `make test` generates:
- HTML report: `./coverage/cover.html`
- SVG treemap: `./coverage/out.svg`
- Coverage profile: `./coverage/profile.cov`

## Environment Configuration

Copy `.env_template` to `.env` (gitignored). Key variables:

| Variable | Purpose | Example |
|----------|---------|---------|
| `ENV` | Execution mode | `development`, `testing`, `prod` |
| `LOG_FOLDER` | Log output directory | `./logs/` or `/logs/` (Docker) |
| `MONGODB_URL` | Database connection | `mongodb://localhost:27017/` |
| `GRPC_URL` | gRPC listen address | `:50051` |
| `GRPC_TLS` | Enable gRPC TLS | `true`/`false` |
| `CERT_FOLDER_PATH` | TLS certificate folder (if GRPC_TLS=true) | `cert/` |
| `MQTT_URL` | MQTT broker address | `tcp://localhost` |
| `MQTT_PORT` | MQTT broker port | `1883` |
| `MQTT_TLS` | Enable MQTT TLS | `true`/`false` |
| `MQTT_CA_FILE` | MQTT CA certificate (if MQTT_TLS=true) | `cert/ca.crt` |
| `MQTT_CERT_FILE` | MQTT client certificate (if MQTT_TLS=true) | `cert/client.crt` |
| `MQTT_KEY_FILE` | MQTT client key (if MQTT_TLS=true) | `cert/client.key` |
| `CONTROLLER_COMMAND_TIMEOUT_SECONDS` | Pending acknowledgment timeout (5 to 60 seconds) | `15` |
| `MQTT_CLIENT_ID` | MQTT client identifier | `apiDevices` |
| `MQTT_AUTH` | Enable MQTT authentication | `true`/`false` |
| `MQTT_USER` | MQTT username (if MQTT_AUTH=true) | `api_devices_pub` |
| `MQTT_PASSWORD` | MQTT password (if MQTT_AUTH=true) | `ApiDevicesPassword1!` |
| `API_TOKEN_HASH_SECRET` | Mandatory HMAC secret/pepper for controller API token lookup hashes; startup rejects values shorter than 32 characters | `change-me` |
| `API_TOKEN_ENCRYPTION_KEY` | Mandatory 32-byte raw or base64/base64url AES-GCM key for encrypted API token storage | `0123456789abcdef0123456789abcdef` |

## Code Patterns and Conventions

**Go style** (per parent AGENTS.md):
- Use tabs for indentation
- Never discard errors with `_`
- Construct stores, the command service, the MQTT client, and gRPC handlers in `initialization/start.go` and `initialization/server.go`.
- Zap logging with structured fields via `logger.Infof()`, `logger.Errorf()`, etc.
- Use per-request context in gRPC handlers (never cache `context.Background()`)

**Security patterns:**
- **UUID validation**: Device UUIDs are parsed with `github.com/google/uuid` in gRPC handlers and MQTT publishing before topic interpolation
- **Request validation**: gRPC handlers validate apiToken, deviceUuid, mac fields with FindOne queries (encodes auth check in DB lookup)
- **API token storage**: Raw profile API tokens are not persisted in controller documents. `apiTokenHash` is used for lookup, and `apiTokenEncrypted` is decrypted only when signing MQTT commands for a controller.
- **Credential masking**: MONGODB_URL, MQTT_USER, MQTT_PASSWORD are masked in startup logs
- **TLS error propagation**: TLS misconfiguration returns errors instead of panicking

**Concurrency:**

- Controller submission has a five-second processing budget and honors earlier caller cancellation. Cancellation stops waiting but cannot retract a publish already submitted.
- Command expiry defaults to 15 seconds. The MongoDB store releases an expired reservation when the next command is submitted. Late and duplicate acknowledgments cannot update confirmed values.
- Keep MQTT publishing outside transaction retries. Only acknowledgment completion and controller state writes run in the transaction.

**Protobuf conventions:**
- Proto files: `api/device/device.proto` and `api/register/register.proto`
- Generated files: `*.pb.go` and `*_grpc.pb.go` — **do not edit these directly**
- Regenerate with `make proto` after modifying `.proto` files

## Shared device identity contract

Keep identity rules aligned with admission, register, api-devices, and
esp32-configurator, including their tests. MAC addresses must be six
colon-separated hexadecimal octets and must be uppercased before processing,
lookup, or persistence. Model must be 2–50 printable ASCII characters;
manufacturer must be 3–50 printable ASCII characters (spaces and punctuation
are allowed; control characters and non-ASCII text are rejected).
