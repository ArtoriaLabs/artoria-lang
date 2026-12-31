# System services

Import `std.os` for process arguments, environment, files, clocks and
CPU availability. Use `std.fs.path.Path` for path operations and
`std.os.process.Command` to pass separate arguments without a shell.
Narrow imports such as `std.os.arguments` and `std.os.clock` load only
the modules needed for those services.

```atl
import std.os

func load() Result<@owned string> {
	return os.read_text(os.arg(0)?)
}
```

For named arguments, use `Parser` from `std.cli`.

```atl
from std.cli import Parser

func options() Result<void, Error> {
	scoped parser := Parser.new()?
	parser.option("config", 'c', required: true)?
	parser.flag("verbose", 'v')?
	scoped args := parser.process()?
	path := args.require("config")?
	if args.boolean("verbose")? ?? false {
		println(path)
	}
}
```

`parse(words)` accepts separated arguments. `parse_text(text)` splits
quoted words without expansion. Use `repeatable: true` and
`args.values(name)?` for repeated options. `--` ends option parsing.

`read_into` appends to a reusable byte buffer and preserves its original
length on failure. `list_files` and `list_dirs` return sorted, owned names.
Modules under `std.os` implement OS calls, file layouts and text conversion.
The entry project can replace the providers in `std.platform`.
Use `std.build.build_id` for the linker-generated image identifier and
`std.memory.counters` for heap metrics in `-mem` builds.

`std.memory.Block` owns uninitialized native storage. Its address stays
valid until destruction. For direct output into a byte buffer, reserve
capacity before calling `buffer.spare()` in an unsafe block.
Keep exclusive access to the buffer and call `buffer.advance(n)?` with only the
number of bytes the producer initialized.

`std.fs.file.File` provides positioned reads, writes and nonblocking
region locks. Unlock the same range you locked. An unsafe call to
`file.map_shared(size, MapMode.read_write)?` requires a stable file extent
until the mapping is closed. Use `read_at` and `write_at` for copies or
`load_u32` and `store_u32` for aligned atomic words.

## SQLite

```atl
from std.database.sqlite3 import Database, Value
from std.fs.path import Path

func save(path Path, name string, data byte[]) Result {
	scoped db := Database.open(path)?
	db.execute("CREATE TABLE IF NOT EXISTS files(name TEXT PRIMARY KEY, body BLOB)")?
	db.execute("REPLACE INTO files VALUES (?, ?)", Value.Text(name), Value.Blob(data))?
	db.close()?
}
```

`Database.memory()?` creates a private database. Bind values with
`Value.Null`, `Integer`, `Real`, `Text` or `Blob`. `db.query` returns owned
rows. Text and blob views borrow the rows. A prepared statement owns its
bindings. Use `db.batch(sql)?`, `batch.append(...)` and `db.execute_many(batch)?`
for an atomic group of changes with the same SQL.

For a single statement, `OR FAIL` keeps earlier rows, `OR ABORT` undoes
the statement and `OR ROLLBACK` cancels the transaction. If a trigger
uses `RAISE(FAIL, message)`, `RAISE(ABORT, message)` or
`RAISE(ROLLBACK, message)`, read `db.trigger_message()` before the next
statement. `RAISE(IGNORE)` skips the row without reporting an error.

`Database.open(Path(":memory:"))?` also creates a private database.
Use `Database.deserialize(image, read_only: true)?` for an immutable
snapshot. Each connection has its own `temp` schema.

Use `begin`, `commit` and `rollback` for explicit transactions. Close
discards pending changes. With `PRAGMA journal_mode=WAL` readers retain
their snapshot. A deferred writer that lost its snapshot must roll back
before retrying. `db.wal_checkpoint()?` reports how many log frames have
been copied. Use `db.close()?` to report cleanup errors. Keep the log
with its database until the last connection closes successfully.

Lock contention returns `CommonError.Busy` immediately by default.
Use `Database.open(path, timeout_ms: 1500)?` or `PRAGMA busy_timeout=1500`
to wait on a connection. A pinned read snapshot cannot be replaced while
upgrading it to a writer. On a busy explicit commit, the transaction
stays open and you can retry the commit.

`PRAGMA query_only=ON` blocks writes on that connection. Compare
`PRAGMA data_version` values on the same connection to detect a refreshed
snapshot. A write exceeding `PRAGMA max_page_count` rolls back the
transaction and returns `CommonError.CapacityExceeded`.

Enable `PRAGMA foreign_keys=ON` per connection before starting a transaction.
A deferred constraint can make `commit` fail. Correct the rows and try again
or roll back. Use `PRAGMA foreign_key_check` to inspect existing violations.

`ATTACH DATABASE ? AS archive` makes `archive.table_name` available on
that connection. Unqualified names search `temp`, `main`, then attached
databases in attachment order. Transactions and savepoints cover all
participating databases. Rollback journals coordinate disk commits with
a super-journal. WAL provides crash atomicity per file only.

Query schema information directly in SQL. For example, this lists
columns of user tables across attached databases, including generated
columns. Use `pragma_table_info` to omit hidden and generated columns.

```sql
SELECT t.schema, t.name, c.name, c.type
FROM pragma_table_list AS t
JOIN pragma_table_xinfo(t.name, t.schema) AS c
WHERE t.type = 'table' AND t.name NOT GLOB 'sqlite_*'
ORDER BY t.schema, t.name, c.cid
```

Use `ALTER TABLE` to preserve dependent schema objects during renames.
`CREATE TABLE copy AS SELECT ...` copies the results without constraints
or indexes. Run `ANALYZE` after a large change in data distribution and
`EXPLAIN QUERY PLAN SELECT ...` to inspect index choices. Use
`PRAGMA integrity_check` to check pages, records and indexes.

Queries support correlated subqueries and recursive `WITH`. Use `UNION` to
visit each distinct row once. `UNION ALL` retains repeated paths. Within
a recursive term, `ORDER BY` selects the next row to expand and `LIMIT`
bounds the traversal. An outer sort or aggregate can require all rows,
so put the bound inside the recursion for a potentially infinite graph.

Window functions support named windows, `ROWS`, `RANGE`, `GROUPS`,
`FILTER` on aggregates and `EXCLUDE`. `percentile(y,p)` takes 0 to 100.
`percentile_cont` and `percentile_disc` take 0 to 1.

Use `json(...)` for text and `jsonb(...)` for an opaque SQLite BLOB.
Bind binary JSON with `Value.Blob`. Check untrusted binary data with
`json_valid(value,8)`. Use `json_tree` to walk nested documents.

Choose `PRAGMA auto_vacuum=FULL` or `INCREMENTAL` before creating tables.
Run `VACUUM` outside a transaction to add or remove pointer maps from an
existing database. `VACUUM INTO ?` writes a compact snapshot to a new or
empty file. In WAL mode the original keeps its page size.

## Statistics

`std.math.statistics.median` and `quantile` skip NaNs and leave the input
unchanged. Use `sorted_quantile` on ascending, non-missing samples.

For decimal columns, `std.math.statistics.decimal` provides `median`,
`median_in_place` and `describe`. The latter returns mean, variance,
deviation and z-score methods. The default sample divisor is `n - 1`.
Use `ddof: 0` for a population. A constant sample has no z-score.
`DecimalMoments.add` and `merge` accumulate exactly across batches.
Results use half-even rounding by default.

### Rolling statistics

`std.math.statistics.rolling` provides `mean`, `sum`, `count`, `min`,
`max`, `variance`, `stddev`, `median` and `quantile`. A trailing window
requires its full width unless you specify `min_periods`. Numeric measures
skip nonfinite values and report NaN for insufficient samples. `count`
counts non-NaN values and uses the frame length for `min_periods`.

Use `Measure.over` for half-open `Bounds` on irregular series. Use
`over_into` or `trailing_into` to reuse an output slice. `Quantiles`
keeps a rank index across selections, including disjoint ranges.

## HTTP and HTTPS

```atl
from std.net.http import Client, Response, TrustStore

func request(url, pem string) Result<Response> {
	scoped roots := TrustStore.from_pem(pem)?
	client := Client{trust: roots}
	return client.get(url)
}
```

`Client{}` uses system roots for HTTPS. A private PEM bundle replaces them
for that client. Keep the store alive while using the client. Reuse
`TrustStore.system()?` to avoid reloading system roots across requests.
HTTP is plaintext. HTTPS verifies the certificate path and service identity
before sending a request. It never falls back to HTTP.

`Client{}` uses HTTP/1.1. Import `Versions` from `std.net.http` to choose
`Client{versions: Versions.http2 | Versions.http11}` for ALPN negotiation.
`Versions.http2` alone requires HTTP/2 over TLS or uses prior knowledge
on plaintext connections. `Versions.http10` requests HTTP/1.0.
`Versions.http3` requires HTTPS over QUIC. Combine it with `Versions.http2`
or `Versions.http11` to permit TCP fallback on transport unavailability.
QUIC gets half the remaining deadline, up to two seconds, when TCP is allowed.
Inspect `session.version()` or `response.version` for the selected protocol.
The client never replays a request to change versions.

On HTTP/2 and HTTP/3, `id := session.submit(Method.get, "/prices")?` starts a stream.
Submit other requests before calling `session.receive(id)?` in any order.
Use `session.cancel(id)?` to release one request and discard its response.
The server may have already processed it. Set `Network{qpack: Qpack{}}`
to use HTTP/3 without dynamic compression tables.
`headers.add("X-Token", token, sensitive: true)?` prevents indexing its value.

A response owns its headers, trailers and body. Use `client.open(origin)?`
to reuse a connection, check `session.ready()` before another request,
and use `move(session).close()?` to send the protocol shutdown and observe
any write error. Dropping an abandoned session only releases resources.

Use `Client<Http4>{transport: Http4{...}}` for a custom protocol. The
`Transport` contract in `std.net.http` names an owned `Connection` and
`open(destination, deadline)`. Implement `Channel` on the connection.
The client parses the URL, validates headers and supplies limits. The
transport must enforce those limits and authenticate secure destinations.
Return a response even for a 404. Implement `Multiplexed` for `submit` and
`receive` and optionally `Cancellable` for `cancel`. Access protocol-specific
operations with `session.connection()` or `session.connection_mut()`.

For a custom byte stream, implement `ByteStream` from `std.net.stream`.
`StreamConnection<@owned S>.start(move(stream), version, destination, deadline)`
reuses HTTP/1 or HTTP/2 over it. `std.net.tls.Stream<@owned S>` adds TLS
independently of HTTP. Use `TcpTls` for TCP. Offer ALPN names with
`ProtocolList` and check `stream.tls_info().protocol()` before sending data.
For a datagram endpoint, implement `Datagram` from `std.net.datagram` and
use `Session<@owned D>` from `std.net.http.http3.session` or `std.net.quic`.
The latter exposes QUIC streams independently of HTTP. To accept unreliable
messages, set `limits.datagram_size` on `std.net.quic.defaults()` and pass
those limits in `Config`. `session.datagram_capacity()` gives the largest
payload the peer can receive, or `null` if it did not opt in. Queue with
`write_datagram(data)?` or `write_owned_datagram(move(data))?`. Use
`flush(deadline)?` to send, `step(deadline)?` to make progress and
`read_datagram()?` to take an owned message when `available_datagrams()`
is positive. Full send queues report `Busy`. Full receive queues drop
new messages. Lost messages are never retransmitted.

HTTPS negotiates TLS 1.3 or 1.2. Import `Config`, `Version`, `Ciphers` and
`Groups` from `std.net.tls` to restrict the offer. For example,
`Client{tls: Config{minimum: Version.tls13}}` requires 1.3. After opening
a session, `session.tls_info()` reports the suite, group, `version()` and
ALPN `protocol()`.

TLS is experimental. Both versions support X25519, P-256, P-384,
AES-128/256-GCM and ChaCha20-Poly1305. TLS 1.2 requires ECDHE, extended
master secret and secure renegotiation signaling. Connections use a full
handshake without resumption or client credentials.
The verifier checks a bundled list of distrusted keys and local Windows
disallow entries. It does not fetch CRLs or OCSP responses or implement
all system trust policies. The implementation needs independent review.

### HTTP server

`std.net.http.server` serves HTTP/1.0 and HTTP/1.1. Bind an address
explicitly. Port zero selects a free port. This example uses loopback.

```atl
from std.net import Ip, Listener
from std.net.http.server import App, Context, Server

func serve() Result {
	scoped listener := Listener.new(Ip.parse("127.0.0.1")?, 8080)?
	scoped app := App.new()?
	app.get("/hello", func(@borrow_mut ctx Context) Result => ctx.text("Hello"))?
	@borrow server := Server{listener: listener, app: app}
	server.serve(workers: 4)?
}
```

Use the same handler signature for a named function. In an imported
module mark functions with `@route(path: "/users/{name}", method: Method.get)`
and register the module with `app.register<handlers>()?`. Import `route`
and `Method` from `std.net.http.server`. Registration rolls back on failure.
Handlers must be safe to run on workers. For application state, implement
`Service.handle` on your own type, use `Router<T>.resolve(ctx)?` to select
a typed action and lend the state for that call.

Literal segments take priority over `{name}` and a final `{rest...}`.
Use `ctx.request.param("name")`, `ctx.query("key", occurrence)` and
`ctx.request.body()` to read the request. Write through `ctx.response`
when borrowing request fields. The server sets framing headers.

`workers` counts the calling thread. `server.shutdown()` stops acceptance
and lets active handlers finish. Idle reads expire on their own deadline.
`Config` defaults to 30 seconds, 64 KiB of headers and a 16 MiB body.
`serve_once(deadline)` accepts one connection. `serve_stream(stream, app)?`
accepts an existing `ByteStream`. The listener uses plaintext TCP.
