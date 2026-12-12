```
           _       _
 _ __ __ _| |_ __ | |__
| '__/ _` | | '_ \| '_ \
| | | (_| | | |_) | | | |
|_|  \__,_|_| .__/|_| |_|
            |_|
```

A small Redis-like key-value server in Go. Speaks RESP, persists with AOF and RDB, no external dependencies.

`Go` `RESP` `In-memory`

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
```

## How it works

```
redis-cli ──TCP──▶ server ──▶ resp ──▶ command ──▶ store
                                          │
                                          ▼
                                     persistence ──▶ data/
```

- **Connect.** Each client gets its own goroutine, which reads RESP arrays off the socket.
- **Dispatch.** The command name is looked up in a map of handlers. Inside `MULTI`, commands are queued until `EXEC`.
- **Execute.** Handlers work on a single in-memory map guarded by a lock.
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

## Project layout

```
ralph/
├── cmd/
│   └── ralph/          # entry point
├── internal/
│   ├── config/         # redis.conf parsing
│   ├── resp/           # protocol values, reader and writer
│   ├── store/          # in-memory database
│   ├── persistence/    # AOF and RDB
│   ├── command/        # handlers, transactions, app state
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
| `maxmemory` | unset | Parsed, not enforced yet |
| `maxmemory-policy` | unset | Parsed, not enforced yet |

The `redis.conf` in this repository uses `data/` as `dir` and turns the AOF on.

## Known limitations

- A transaction started by one client also queues commands from other clients.
- Only `SET` is written to the AOF, so `DEL`, `EXPIRE` and `FLUSHDB` are lost when it is replayed.
- The RDB is loaded after the AOF and can overwrite newer values.
- `BGREWRITEAOF` crashes the server when the AOF is off.
- Nothing is flushed on shutdown, so stopping the server can lose recent AOF writes.

## License

[MIT](LICENSE)
