# Command-line reference

```
grpcui [flags] address
```

`address` is the gRPC server: `host:port`, an IPv6 address in brackets (`[::1]:9000`), or a
socket path with `-unix`. Exactly one address is required. Usage errors exit with status 2,
other errors with 1. `grpcui -help` prints every flag.

Repeatable flags are given once per value, for example `-H 'a: 1' -H 'b: 2'`.

## General

| Flag | Default | Description |
|---|---|---|
| `-help` | | Print usage and exit. |
| `-version` | | Print the version and exit. |
| `-healthcheck` | | Check whether the web UI of a running grpcui answers, and exit with 0 if so or 1 if not. Not whether the gRPC server is up. Uses `-bind`, `-port` and `-base-path`; without `-port`, those of the running grpcui process (only on Linux, for containers). |
| `-v`, `-vv`, `-vvv` | off | Verbose output. `-v`: gRPC warnings and errors, and a line per HTTP request. `-vv`: also gRPC info logs and request/response dumps without bodies. `-vvv`: everything, with bodies. |
| `-debug-client` | unset | Make the web page log what it does to the browser console. When not given, the environment variable `GRPC_WEBFORM_DEBUG` (any non-empty value) does the same. |

## Connecting to the server

| Flag | Default | Description |
|---|---|---|
| `-plaintext` | false | Use plain-text HTTP/2 (no TLS). Can't be combined with `-insecure`, `-cert` or `-key`. |
| `-insecure` | false | Use TLS but skip verifying the server's certificate. |
| `-cacert file` | | Root CAs to verify the server's certificate. Ignored with `-insecure`. |
| `-cert file`, `-key file` | | Client certificate and key, for mutual TLS. Give both or neither. |
| `-authority name` | | The `:authority` pseudo-header, also used as the TLS server name. |
| `-servername name` | | Deprecated: the TLS server name. Use `-authority`. An error if both are given with different values. |
| `-connect-timeout secs` | 10 | Seconds to wait for the connection. At start up, without `-require-server`, grpcui waits at most 3 seconds unless this is given. |
| `-connect-fail-fast` | true | End the first connection attempt at once on an error such as "connection refused". Set to false to keep trying until `-connect-timeout`. |
| `-require-server` | false | Exit if the server can't be reached at start up. Otherwise the web UI starts anyway (see [Starting before the server](#starting-before-the-server)). |
| `-poll-interval-down secs` | 2 | While the server is down, how often to check whether it has come up. 0 stops checking while it's down. |
| `-poll-interval-up secs` | 30 | While the server is up, how often to check that it still is. 0 stops checking once it's up. |
| `-keepalive-time secs` | off | Send keepalive pings after this many idle seconds, and fail the connection when one isn't answered in that time. |
| `-max-time secs` | off | Maximum time for each RPC. The web form's own timeout also applies. |
| `-max-msg-sz bytes` | 4 MB | Maximum size of a response message. |
| `-unix` | false | The address is a Unix socket path. Only on Unix-like systems, and only when building the whole `./cmd/grpcui` package. |
| `-emit-defaults` | true | Include fields with default values in response JSON. Note that this makes [flow](rpc-flows.md#then-go-branches) field branches on plain (non-`optional`, non-oneof) scalar fields always match; `optional` fields, oneof members and fields under an unset message still only match when set. |

The grpcurl tab repeats `-plaintext`, `-insecure`, `-cacert`, `-cert` and `-key` in the
command it shows.

## Headers

See [Request metadata](metadata.md) for how these combine with headers set in the UI.

| Flag | Description |
|---|---|
| `-H 'name: value'` (repeatable) | Sent with every RPC **and** reflection request. Not shown in the UI; replaces a header with the same name set there. |
| `-rpc-header 'name: value'` (repeatable) | Sent with every RPC only. Not shown; replaces UI headers with the same name. |
| `-reflect-header 'name: value'` (repeatable) | Sent with reflection requests only. |
| `-preserve-header name` (repeatable) | Copy this header from the browser's HTTP request into each RPC, for example a token added by an authenticating proxy. When the HTTP request has this header, its value replaces a header of the same name from `-H`, `-rpc-header` or the UI. When the HTTP request does not have it, those values are sent unchanged. Only sent with RPCs, not reflection requests. |
| `-default-header 'name: value'` (repeatable) | A default shown in the UI as *server defaults*; the user can change or switch it off at a higher scope. |
| `-expand-headers` | Replace `${NAME}` with environment variables in `-H`, `-rpc-header`, `-reflect-header` and `-default-header` values (not `-preserve-header`). Useful to keep secrets out of the command line. |

## Schema (descriptor sources)

| Flag | Description |
|---|---|
| `-protoset file` (repeatable) | Compiled `FileDescriptorSet` files. Can't be combined with `-proto`. |
| `-proto file` (repeatable) | `.proto` source files. |
| `-import-path dir` (repeatable) | Where `-proto` imports are looked up, in the order given. Only useful with `-proto`. |
| `-use-reflection` | Use server reflection. On by default, but off by default when `-proto` or `-protoset` is given. |
| `-service name` (repeatable) | Show only these fully-qualified services (plus any `-method`). |
| `-method name` (repeatable) | Show only these methods, written `pkg.Service.Method` or `pkg.Service/Method`. |

- With `-proto` or `-protoset`, reflection is not used unless you also pass
  `-use-reflection=true`. Then the services listed come **only** from reflection, and the
  files are used for messages and extensions reflection doesn't know.
- `-use-reflection=false` without files is an error.
- An unknown `-service` or `-method` is an error. The reflection services themselves are never
  shown.
- **Reload schema** in the UI runs the same loading again: it re-reads the files and asks the
  server again.

### Starting before the server

grpcui doesn't need the server to be up when it starts. If it can't connect, it prints a
warning and starts the web UI anyway, with no methods when the schema comes from reflection.
It then checks the server in the background: every `-poll-interval-down` seconds (2 by
default) while the server is down, and every `-poll-interval-up` seconds (30 by default)
while it is up. Each time the server comes up, grpcui loads the schema again, and the web UI
picks up the new methods without reloading the page. The dot next to the target address in
the top bar is green while the server is up and red while it is down; its tooltip says why.

Pass `-require-server` to exit instead when the server can't be reached at start up.

## The web server

| Flag | Default | Description |
|---|---|---|
| `-port n` | 0 | Port of the web UI. 0 picks a free port each run. Use a fixed port if you rely on browser storage, which is per port. |
| `-bind addr` | 127.0.0.1 | Address the web UI listens on. A non-loopback address (such as `0.0.0.0`) makes it reachable from other machines and turns off the default database. |
| `-allow-host name` (repeatable) | | Another host name to answer to, such as that of a reverse proxy (`-allow-host grpcui.local`). See [Host names](#host-names). A name only: no port, spaces or slashes. |
| `-upload-host host` (repeatable) | `*`, or `none` | Where flows may upload files to. See [Uploads](#uploads). |
| `-public-url url` | | The address at which you open the web UI, if that isn't the one it listens on: because of a reverse proxy, a port forward or a container's published port. It is used in messages, and its host name is allowed as if given with `-allow-host`. For example `http://localhost:9000/`. |
| `-base-path path` | / | Serve the UI under this path, such as `/debug/grpcui`. Must start with `/`. |
| `-open-browser` | true when stdin is a terminal | Open the UI in a browser at start. Pass `-open-browser=false` to stop it. |
| `-examples file` | | A JSON file of example requests, listed under Saved › Examples. See [format](history-saved-drafts.md#examples--examples). |
| `-db path` | see below | The SQLite database. `-db=""` never uses one. |
| `-extra-js file` (repeatable) | | A JavaScript file added to the page. |
| `-extra-css file` (repeatable) | | A CSS file added to the page, for example to restyle it. |
| `-also-serve path` (repeatable) | | A file or folder served with the page, for example images a custom CSS uses. |

Files from `-extra-js`, `-extra-css` and `-also-serve` are served under
`/s/<base name>` (and `/s/<folder>/...` for a folder) and are read from disk on every
request. Their base names must be unique.

At start grpcui prints `gRPC Web UI available at http://<bind>:<port><base path>/` (with a
trailing slash added if the base path has none; `<port>` is the port actually chosen when
`-port` is 0).

### Host names

A website could make its own host name point to your machine (DNS rebinding) and so get at the
web UI through your browser. That is why grpcui answers requests, also those to `/mcp`, only
when they are addressed to

- `localhost`;
- a loopback IP address or, when `-bind` isn't a loopback address, any IP address;
- the `-bind` address, the host of `-public-url`, or a name given with `-allow-host`.

Anything else gets 403 *grpcui doesn't answer to the host name …*. If you open the UI as
`http://myserver:8080`, or reach it as `http://grpcui:8080` from another container, start it
with `-allow-host myserver` or `-allow-host grpcui`.

### Uploads

Flows can [upload files](rpc-flows.md#choose-a-file-and-upload-steps) to an address that your
server returns. grpcui sends them, so they come from the machine it runs on. `-upload-host`
says to which hosts:

- `-upload-host storage.example.com`: any port of this host. Add `:9000` for one port only;
- `-upload-host '*.example.com'`: every host below `example.com`, not `example.com` itself;
- `-upload-host '*'`: every host. The default when the web UI is only for your computer: `-bind` is
  a loopback address, and `-public-url` and `-allow-host` give no other name;
- `-upload-host none`: no uploads. The default otherwise, since everybody who can open the page
  could make grpcui send requests in your network.

Repeat it for more hosts. Hosts that only `*` allows are asked about before the first upload;
those you name aren't. Link-local addresses such as `169.254.169.254` never work. If you
set `HTTPS_PROXY` or `HTTP_PROXY`, uploads use that proxy, and it decides about names that only it can
look up.

In a container, `localhost` is the container itself. A signed address usually doesn't work with
another host name, so the server has to give out one that the container can reach. `-max-time`
and `-connect-timeout` don't apply to uploads: one is stopped when nothing moves for 2 minutes.

### Stopping

On Ctrl+C or SIGTERM (which `docker stop` sends), grpcui stops listening, ends the
assistant's calls, including those waiting for your OK, and gives other requests 2 seconds
before it cancels them. Then it closes the database and exits with status 0. A second signal
ends it at once.

## AI assistants

| Flag | Default | Description |
|---|---|---|
| `-mcp` | false | Serve an MCP server at `/mcp` (below `-base-path`), so that an AI assistant can call methods. The web UI asks you before it does. Needs a database: grpcui doesn't start without one. |
| `-mcp-token-file file` | | A file with a token of at least 32 characters that MCP clients must send as `Authorization: Bearer`. Only protects `/mcp`, not the web UI. Required with `-mcp` when `-bind` isn't a loopback address. |
| `-mcp-approval-timeout n` | 120 | Seconds a call waits for you to allow it, from 5 to 3600. |
| `-mcp-allow-all` | false | Send every call from the assistant right away, without asking you, and let it see the values in the answers. Also for methods that change or delete data, so only for development and test servers. See [Allowing all calls](mcp.md#allowing-all-calls). |
| `-mcp-files folder` | | A folder with files the assistant may use in flows that upload one, without asking you about each. See [Files and uploads](mcp.md#files-and-uploads). |

See [AI assistants (MCP)](mcp.md), also for what this doesn't protect against.

## Database

By default grpcui keeps history, saved requests, drafts, variables, RPC flows, passkey flows
and passkeys in a SQLite database in your user configuration folder:

| System | Default `-db` |
|---|---|
| Linux | `$XDG_CONFIG_HOME/grpcui/grpcui.db`, or `~/.config/grpcui/grpcui.db` |
| macOS | `~/Library/Application Support/grpcui/grpcui.db` |
| Windows | `%AppData%\grpcui\grpcui.db` |

When there is no configuration folder, there is no default database.

Whether a database is used:

| `-bind` | `-db` | Database |
|---|---|---|
| loopback (default) | default or a path | yes |
| not loopback | not given | no, with a notice |
| not loopback | given explicitly | yes, with a warning that anyone who can reach the UI can read it |
| any | `-db=""` | no |

- The folder is created readable only by you (0700) and the database file, with its `-wal`
  and `-shm` files, is 0600.
- Several grpcui processes can use the same file at once.
- The schema is updated automatically. An older grpcui can't open a database made by a newer
  one.
- If the database can't be opened, grpcui prints a warning and the web UI keeps its data in
  the browser. With `-mcp`, it exits instead.
- Metadata scopes and the selected environment are kept in the database too; some UI settings
  are always kept in the browser. See
  [where things are kept](README.md#where-things-are-kept).

Without a database, passkey flows are not available and everything else is kept in the
browser's local storage, per grpcui address (including the port).

## Docker

Each release has an image for amd64 and arm64, `ghcr.io/jakin010/grpcui:<version>`. To pin
exactly one build, use its digest: `ghcr.io/jakin010/grpcui@sha256:…`. Or build it yourself:

```shell
docker build -t grpcui .
docker build -t grpcui --build-arg VERSION=v1.2.3 https://github.com/jakin010/grpcui.git#v1.2.3
```

`VERSION` is what `-version` prints; without it, that is "dev build". `make docker` fills it in.

The image's entry point is

```
/bin/grpcui -bind=0.0.0.0 -port=8080 -open-browser=false
```

and what you put after the image name is added to it, so every flag works. For example:

```shell
docker run --rm -p 127.0.0.1:8080:8080 grpcui -plaintext host.docker.internal:9019
```

Then open `http://localhost:8080`.

- `127.0.0.1:` keeps the UI off your network. Without it, anyone who can reach your machine
  can use it.
- `host.docker.internal` is your own machine in Docker Desktop. On Linux, add
  `--add-host=host.docker.internal:host-gateway`, and make the gRPC server listen on an
  address that containers can reach, not only on `127.0.0.1`.
- Files for flags such as `-proto`, `-protoset`, `-cacert` and `-examples` must be mounted
  with `-v`, and the flag needs their path in the container.
- If you publish another port, such as `-p 127.0.0.1:9000:8080`, add
  `-public-url http://localhost:9000` to get the right address in messages.
- The image has a health check, which uses [`-healthcheck`](#general). It also works with
  another `-port` or `-base-path`. A container is healthy when the web UI answers, also while
  the gRPC server is down.

### A database

The bind isn't loopback, so there is **no database** unless you add `-db`. To keep history,
variables, flows and passkeys, put it in a named volume at `/data`:

```shell
docker run --rm -p 127.0.0.1:8080:8080 -v grpcui-data:/data grpcui -db /data/grpcui.db -plaintext host.docker.internal:9019
```

### With an AI assistant

[`-mcp`](mcp.md) needs a database, and in a container also a token. Make one:

```shell
openssl rand -hex 32 > token.txt && chmod 600 token.txt
```

A `compose.yaml` next to it:

```yaml
services:
  grpcui:
    image: ghcr.io/jakin010/grpcui:latest
    user: "${GRPCUI_USER:-65532:65532}" # must be able to read token.txt
    command:
      - -mcp
      - -mcp-token-file=/run/token
      - -db=/data/grpcui.db
      - -public-url=http://localhost:8080
      - -plaintext
      - host.docker.internal:9019
    ports:
      - "127.0.0.1:8080:8080" # only this machine
    volumes:
      - grpcui-data:/data
      - ./token.txt:/run/token:ro
    extra_hosts:
      - host.docker.internal:host-gateway # for Linux
volumes:
  grpcui-data:
```

Start it and connect the assistant:

```shell
GRPCUI_USER="$(id -u):$(id -g)" docker compose up --wait
claude mcp add --transport http grpcui http://127.0.0.1:8080/mcp --header "Authorization: Bearer $(cat token.txt)"
```

Keep `http://localhost:8080` open: that is where calls ask for your OK. The token only
protects `/mcp`, not the page, so don't publish the port to your network.

### The user it runs as

The image runs as user 65532, not as root. That user must be able to read the token file and
write to `/data`.

- On Linux, a token file with mode 600 that you own can't be read by user 65532, and grpcui
  then doesn't start. Run it as yourself, with `--user "$(id -u):$(id -g)"` or `user:` as
  above. Docker Desktop doesn't have this problem.
- A named volume works with any user, but keep to one: the database file belongs to the user
  that made it.
- Your own folder mounted at `/data` must be writable for the user.

The token is read once, when grpcui starts. After changing it, restart the container and give
the assistant the new token.

## Running from source

```shell
go run ./cmd/grpcui -plaintext localhost:9019
```

Run the package (`./cmd/grpcui`), not the single file `./cmd/grpcui/grpcui.go`, or the
`-unix` flag is missing.

## The demo test server

`testing/cmd/testsvr` is a gRPC server for trying grpcui. It listens on 127.0.0.1 and supports
reflection.

```shell
go run ./testing/cmd/testsvr -port 9019
grpcui -plaintext 127.0.0.1:9019
```

| Flag | Default | Description |
|---|---|---|
| `-port n` | 0 | Port; 0 picks one and prints "Listening on …". |
| `-passkey-rp-id id` | `localhost` | Relying party ID of the passkey and library demo services. |
| `-passkey-origins list` | `https://localhost,http://localhost:*` | Comma-separated origins those services accept; `host:*` allows any port. |

Services:

- `test.KitchenSink`: `Ping`, `Exchange` (a request type with many kinds of fields, echoed back along with its metadata), `UploadMany` (client stream), `DownloadMany` (server stream) and more, to try the form.
- `passkeydemo.PasskeyDemo` and `passkeydemo.PasskeyDemoJSON`: passkey registration and
  sign-in, with separate fields or with JSON strings (see [Passkey flows](passkeys.md#demo-services)).
- `librarydemo.Library`: a lending library with passkeys, a pass that expires, a choice of
  copies and locker codes (see the [RPC flows example](rpc-flows.md#worked-example-the-demo-library)).

## Using grpcui as a library

The `standalone` package serves the whole web UI from one `http.Handler`:

```go
h := standalone.Handler(ch, target, methods, files, opts...)
// or, using server reflection (adds a schema reloader automatically):
h, err := standalone.HandlerViaReflection(ctx, cc, target, opts...)
mux.Handle("/grpcui/", http.StripPrefix("/grpcui", h))
```

The handler expects to be served at `/`; use `http.StripPrefix` for a sub-path. It serves the
page, the script and stylesheet, `/metadata`, `/examples`, `/invoke/<method>`, `/reload` (POST),
with server polling `/status` and `/schema`, and, with storage, `/api/...`. Calls that change something need the CSRF token (cookie
`_grpcui_csrf_token`, header `x-grpcui-csrf-token`), which the page sends.

Options:

| Option | Purpose |
|---|---|
| `WithIndexTemplate`, `WithCSS` | Replace the page template or the stylesheet. |
| `AddJS`, `AddJSFile`, `AddCSS`, `AddCSSFile` | Add scripts and stylesheets to the page (served under `/s/`). |
| `ServeAsset`, `ServeAssetFile`, `ServeAssetDirectory` | Serve other files under `/s/`. |
| `WithExamples`, `WithExampleData` | Example requests for the Saved menu. |
| `WithDefaultMetadata` | Default headers shown in the UI (like `-default-header`). |
| `WithMetadata` | Hidden headers added to every RPC (like `-H`/`-rpc-header`). |
| `PreserveHeaders` | Copy these HTTP request headers into RPCs (like `-preserve-header`). |
| `EmitDefaults`, `WithInvokeVerbosity`, `WithClientDebug` | Response JSON defaults, logging, page debugging. |
| `WithStorage(store.Handler())` | Mount the [storage API](storage-api.md) under `/api/`, enabling the database features. You close the store. Its `GET`s are not protected, so serve it to trusted users only. |
| `WithServerID(id)` | Tells apart servers that have the same target. Metadata scopes, the selected environment and an assistant's permissions are kept per id. The target by default. |
| `WithMCP(server)` | Serve an MCP server, made with the `mcpserver` package, at `/mcp`. Needs `WithStorage`. See [Using it from Go](mcp.md#using-it-from-go). |
| `WithSchemaReloader(loader)` | Add the Reload schema button and `POST /reload`. |
| `WithServerPolling(ctx, probe, whenUp, whenDown)` | Check whether the server is up (`standalone.ProbeConn(cc)` checks a `*grpc.ClientConn`), at a different interval while it is up and while it is down, and load the schema again with the reloader each time it comes up. The page shows the server's state and picks up the new schema. Needs `WithSchemaReloader`. |
| `WithGRPCOptions` | grpcurl flags shown in the grpcurl tab. |

The `grpcui` package has the lower-level building blocks (`WebFormContentsWithOptions`,
`WebFormScript`, `WebFormSampleCSS`, `RPCInvokeHandler`, `RPCMetadataHandler`, and functions
to list methods and files via reflection). The `storage` package is the SQLite store; see
[Storage API](storage-api.md).
