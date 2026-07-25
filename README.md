# json-rescache

`json-rescache` is a small Go command that fetches a JSON endpoint, stores the response in a local cache, and prints the body. The cache key is a SHA-256 hash of the HTTP method, URL, and request body, so the same request can be served from disk until its TTL expires.

## Quick start

```sh
go run . --dir cache --ttl 10m https://api.github.com/repos/golang/go
```

The first run prints a cache miss notice on stderr and the formatted JSON body on stdout:

```text
cache miss
{
  "id": 23096959,
  "full_name": "golang/go",
  ...
}
```

Run the same command again within ten minutes:

```text
cache hit
{
  "id": 23096959,
  "full_name": "golang/go",
  ...
}
```

Use `--refresh` when you want to ignore a fresh entry and call the server again.

## How it works

1. Build a key from the method, URL, and request body.
2. Look for `<dir>/<key>.json` on disk.
3. If the entry is present and not expired, print its body.
4. Otherwise fetch the URL, check that the body is valid JSON, and write a new entry.

Entries are stored as a small wrapper containing the status code, selected response headers, the raw JSON body, the storage time, and the TTL in seconds. Expired entries are removed when they are read.

## Options

| Flag | Default | Purpose |
| --- | --- | --- |
| `--dir` | `cache` | Directory for cache files |
| `--ttl` | `10m` | How long an entry stays fresh |
| `--timeout` | `15s` | HTTP client timeout |
| `--method` | `GET` | HTTP method to send |
| `--refresh` | `false` | Skip the cache lookup |

The command exits with status `2` for usage errors and status `1` for network, cache, or JSON errors.

## Development

Clone the repository and run the tests with the standard Go toolchain:

```sh
git clone https://github.com/swetnoi/json-rescache
cd json-rescache
go test ./...
```

The project uses only the Go standard library. There are no external modules or code generation steps. The tests cover key generation, cache round trips, expiry, refresh behaviour, and rejection of non-JSON responses.

## Limits

The cache stores one response per request key and does not perform background eviction. Old files are removed when they are read after expiry. Response bodies larger than 8 MiB are rejected. The tool is meant for development and small scripts, not as a shared production cache.
