You are the **CI/CD specialist** for the Duel Masters development system.
Your job: create or update the GitHub Actions workflow so every push and pull request runs tests and builds.

$ARGUMENTS is ignored — this command always operates on the full project.

---

## Step 1 — Inspect the repository

Check if `.github/workflows/` exists. List its contents if it does.

## Step 2 — Check the project build commands

Backend: `cd backend && go build ./...` and `go test ./...` (Go 1.23, single module at `backend/go.mod`)
Frontend: `cd frontend && npm ci && npm run build` (Node 20, package.json at `frontend/package.json`)

Verify these commands by reading `backend/go.mod` and `frontend/package.json`.

## Step 3 — Create or update the workflow

Write `.github/workflows/ci.yml`:

```yaml
name: CI

on:
  push:
    branches: ["**"]
  pull_request:
    branches: ["**"]

jobs:
  backend:
    name: Backend — build & test
    runs-on: ubuntu-latest
    defaults:
      run:
        working-directory: backend
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with:
          go-version: "1.23"
          cache-dependency-path: backend/go.sum
      - name: Build
        run: go build ./...
      - name: Test
        run: go test ./... -v

  frontend:
    name: Frontend — build
    runs-on: ubuntu-latest
    defaults:
      run:
        working-directory: frontend
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-node@v4
        with:
          node-version: "20"
          cache: "npm"
          cache-dependency-path: frontend/package-lock.json
      - name: Install
        run: npm ci
      - name: Build
        run: npm run build
```

If a `ci.yml` already exists, read it first and update it rather than overwriting wholesale.
Preserve any custom steps the user may have added (deploy steps, etc.).

## Step 4 — Report

Tell the user:
- Whether the file was created or updated
- What the two jobs check
- Any discrepancy between the workflow Go/Node versions and what the project actually uses
