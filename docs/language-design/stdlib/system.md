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

A response owns its headers, trailers and body. Use `client.open(origin)?`
to reuse a connection, check `session.ready()` before another request,
and use `move(session).close()?` to send the TLS shutdown alert and observe
any write error. Dropping an abandoned session only releases resources.

TLS is experimental. It supports TLS 1.3 with X25519 and HTTP/1.1. The
verifier checks a bundled list of distrusted keys and local Windows
disallow entries. It does not fetch CRLs or OCSP responses or implement
all system trust policies. The implementation needs independent review.
