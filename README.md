# Typhoon Response Coordination Service

This repository contains the backend for a multi-region typhoon and rainstorm
response platform. Duty commanders publish warning bulletins, county liaisons
confirm regional readiness, and reviewers approve response escalation. The same
system coordinates shelter capacity, evacuation reservations, field incidents,
resource dispatches, durable notifications, and audit evidence.

The service uses SQLite with versioned migrations and transactional workflows.
It exposes JSON HTTP endpoints, server-side sessions, request IDs, health and
readiness probes, and a cancellable outbox worker. No online dependency is
required by the test suite.

## Run

Copy `.env.example` values into the environment, then run:

    GOTOOLCHAIN=local go run ./cmd/server

The default probes are `GET /livez` and `GET /readyz`. Tests and verification
commands are available through the Makefile. The Docker image builds the real
`cmd/server` entry point and persists SQLite data under `/data`.
