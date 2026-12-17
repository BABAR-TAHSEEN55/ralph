```
           _       _
 _ __ __ _| |_ __ | |__
| '__/ _` | | '_ \| '_ \
| | | (_| | | |_) | | | |
|_|  \__,_|_| .__/|_| |_|
            |_|

A small Redis-like key-value server in Go. Speaks RESP, persists with AOF and RDB, no external dependencies.
```

<p align="center">
  <img alt="Go 1.27.4+" src="https://img.shields.io/badge/Go-1.27.4%2B-00ADD8?logo=go&logoColor=white">
  <img alt="protocol RESP" src="https://img.shields.io/badge/protocol-RESP-244c5a">
  <img alt="storage in-memory" src="https://img.shields.io/badge/storage-in--memory-44cc11">
</p>

---

## Demo

```sh
# terminal 1: server
$ just run
INFO listening on :6379

# terminal 2: client
$ redis-cli
127.0.0.1:6379> SET name ralph
OK
127.0.0.1:6379> GET name
"ralph"
127.0.0.1:6379> EXPIRE name 100
(integer) 1
127.0.0.1:6379> TTL name
(integer) 100
127.0.0.1:6379> MULTI
OK
127.0.0.1:6379(TX)> SET lang go
QUEUED
127.0.0.1:6379(TX)> GET lang
QUEUED
127.0.0.1:6379(TX)> EXEC
1) OK
2) "go"

# any client can watch every command the server receives
127.0.0.1:6379> MONITOR
OK
1765000000.123456 [0 127.0.0.1:52100] "SET" "name" "ralph"
```

## How it works

```mermaid
flowchart LR
    client([redis-cli]) <-->|RESP over TCP| server
    server -->|parse| resp
    server -->|dispatch| command
    command --> store[(store)]
    command -->|memory full| policies[policies: eviction]
    policies --> store
    command -->|append / snapshot| persistence
    persistence <--> disk[(AOF + RDB)]
```

- **Connect.** Each client gets its own goroutine, which reads RESP arrays off the socket.
- **Dispatch.** The command name is looked up in a map of handlers. Inside `MULTI`, commands are queued until `EXEC`.
- **Execute.** Handlers work on a single in-memory map guarded by a lock. The store tracks approximate memory use.
- **Evict.** When a `SET` would push memory past `maxmemory`, the configured eviction policy removes keys until the new value fits.
- **Monitor.** Every command is also fed to clients that ran `MONITOR`, through a buffered channel per monitor.
- **Persist.** `SET` is appended to the AOF. RDB snapshots are taken on the `save` rules, or on `SAVE` and `BGSAVE`.

## Design

| Choice | Reason |
|---|---|
| Goroutine per connection | Keeps each client's read loop simple, with no event loop to manage |
| One `sync.RWMutex` over the store | One place to reason about concurrent access |
| Lazy expiry | An expired key is removed when it is next looked up, so no sweeper is needed |
| AOF written under the store lock | The log keeps the same order as the updates |
| `appendfsync` modes | `always` flushes on every write, `everysec` flushes once a second |
| `BGSAVE` copies the key map first | Encoding to disk happens without holding the lock |
| RDB written to a temp file, then renamed | A crash mid-write keeps the previous snapshot |
| `gob` for RDB | Built into Go, so no serialization library is needed |
| Sampled eviction | Policies pick victims from `maxmemory-samples` keys instead of scanning the whole keyspace, as Redis does |
| Buffered feed per `MONITOR` client | A slow monitor cannot block other clients. If its buffer fills, it is disconnected |

## Project layout

```
ralph/
├── cmd/
│   └── ralph/          # entry point
├── internal/
│   ├── config/         # redis.conf parsing
│   ├── resp/           # protocol values, reader and writer
│   ├── store/          # in-memory database
│   ├── policies/       # maxmemory eviction (random, LRU, LFU)
│   ├── persistence/    # AOF and RDB
│   ├── command/        # handlers, clients, MONITOR, transactions, app state
│   └── server/         # TCP listener
├── docs/               # notes
├── justfile
└── redis.conf
```

## Commands

| Group | Commands |
|---|---|
| Keys | `SET`, `GET`, `DEL`, `EXPIRE`, `TTL`, `DBSIZE`, `FLUSHDB` |
| Transactions | `MULTI`, `EXEC`, `DISCARD` |
| Persistence | `SAVE`, `BGSAVE`, `BGREWRITEAOF` |
| Debugging | `MONITOR` |
| Other | `PING`, `ECHO`, `COMMAND` |

## Quick start

You need Go, [just](https://github.com/casey/just) and `redis-cli`.

```sh
git clone https://github.com/BABAR-TAHSEEN55/ralph.git
cd ralph
just run
```

The server listens on `:6379` and reads `./redis.conf`, so start it from the repository root. `just build` puts the binary in `bin/ralph`.

## Configuration

| Key | Default | Meaning |
|---|---|---|
| `dir` | `.` | Directory for data files |
| `save <seconds> <changes>` | `900 1`, `300 10` | RDB snapshot rule, repeatable |
| `dbfilename` | `backup.rdb` | RDB file name |
| `appendonly` | `no` | Turns the AOF on |
| `appendfilename` | `appendonly.aof` | AOF file name |
| `appendfsync` | `everysec` | `always`, `everysec` or `no` |
| `maxmemory` | unset (no limit) | Memory limit for stored keys. Accepts bytes or `kb`, `mb`, `gb` suffixes |
| `maxmemory-policy` | `noeviction` | What to do when the limit is hit, see below |
| `maxmemory-samples` | `50` | Number of keys sampled per eviction round |

The `redis.conf` in this repository uses `data/` as `dir`, turns the AOF on and sets `maxmemory 200mb`.

### Eviction policies

`SET` enforces `maxmemory`. With `noeviction` (or any policy not listed as implemented), a write that does not fit returns an `OOM` error.

| Policy | Status | Evicts |
|---|---|---|
| `noeviction` | Implemented | Nothing, writes fail with `OOM` |
| `allkeys-random` | Implemented | Random keys from the sample |
| `allkeys-lru` | Implemented | Least recently accessed key in the sample |
| `allkeys-lfu` | Implemented | Least frequently accessed key in the sample |
| `volatile-lru`, `volatile-lfu`, `volatile-random`, `volatile-ttl` | Parsed, not implemented yet | Behave like `noeviction` |

## License

[MIT](LICENSE)
