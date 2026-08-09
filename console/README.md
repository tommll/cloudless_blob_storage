# Cloudless Blob Console

A standalone UI for using the platform: browse logical buckets, upload/download/delete
objects, and drive migrations. It is a separate app from `bucket-gateway/ui` (which only
manages migrations) and shares no code with it.

React + Vite + TypeScript, no runtime dependencies beyond React.

## Run

```bash
cd console
npm install
npm run dev            # http://localhost:3001
```

The dev server proxies `/gw/*` to the gateway (default `http://localhost:8083`, override
with `GATEWAY_URL=... npm run dev`). Point it elsewhere at runtime from the gateway-URL
button in the header — that value is stored in `localStorage`.

`npm run build` emits a static bundle in `dist/`, servable by any web server.

## What it talks to

The console drives the gateway's existing HTTP surface directly; no new endpoints:

| Action | Request |
| --- | --- |
| List objects | `GET /{bucket}?prefix=&marker=` |
| Upload | `PUT /{bucket}/{key}` (raw body, progress via XHR) |
| Download | `GET /{bucket}/{key}` |
| Delete | `DELETE /{bucket}/{key}` |
| Migrations | `GET/POST/PATCH/DELETE /api/v1/migrations` |

Two quirks of the current gateway are handled in `src/api.ts`:

- `ListObjects` writes JSON while labelling the response `application/xml`, and the Go
  structs carry no json tags — so the fields arrive capitalized (`Objects`, `Key`, `Size`,
  `LastModified`). The client parses that shape.
- `/health` is registered *after* the S3 catch-all route, so it is answered by
  `ListObjects` and returns 404. The status indicator therefore treats any HTTP reply as
  proof the gateway is up, and only a transport error as down.

## Buckets are tracked client-side

The gateway has no `ListBuckets` endpoint — the routing table is only readable one logical
name at a time — so the console keeps your working set of bucket names in `localStorage`.
A name only resolves if a route for it already exists in the gateway's routing table;
otherwise the browser shows `Bucket "x" is not routable`.

## Before it can serve real data

The gateway needs backend work that this app deliberately does not touch:

1. `main.go` calls `api.NewK8sClient()`, which calls `ctrl.GetConfigOrDie()`. Outside a
   Kubernetes cluster that exits the process with status 1 and no message, despite the
   caller being written to tolerate an error. The gateway cannot start locally until this
   returns an error instead of dying.
2. `loadConfig()` in `main.go` returns an empty `Config`, so `CloudManager` is built with
   zero providers and every request fails with `unsupported cloud provider`.
3. `newRoutingStore()` returns an empty in-memory store with no way to populate it over
   HTTP, so every bucket is `404 Bucket not found`. Routes are only created by the
   Kubernetes bucket-operator.
