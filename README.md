# gRPC UI

`grpcui` is a command-line tool that lets you interact with gRPC servers via a browser.
It's sort of like [Postman](https://www.getpostman.com/), but for gRPC APIs instead of
REST.

In some ways, this is like an extension to [grpcurl](https://github.com/fullstorydev/grpcurl).
Whereas `grpcurl` is a command-line interface, `grpcui` provides a web/browser-based
GUI. This lets you interactively construct requests to send to a gRPC server.

This repository is a fork of [fullstorydev/grpcui](https://github.com/fullstorydev/grpcui).
It adds a redesigned web UI, a local database for history, saved requests and drafts,
variables and environments, multi-step RPC flows, passkey (WebAuthn) testing, import and
export, and schema reloading. Upstream releases (Homebrew, `go install …@latest`) don't have
these features; see [Installation](#installation).

**Documentation:** the [docs/](docs/README.md) folder has a guide for every feature:

- [Using the web form](docs/web-form.md)
- [Request metadata](docs/metadata.md)
- [History, saved requests and drafts](docs/history-saved-drafts.md)
- [Variables and environments](docs/variables.md)
- [Passkey flows](docs/passkeys.md)
- [RPC flows](docs/rpc-flows.md)
- [AI assistants (MCP)](docs/mcp.md)
- [Import and export](docs/import-export.md) (file formats in detail)
- [Storage API](docs/storage-api.md)
- [Command-line reference](docs/command-line.md)

With this tool you can also browse the schema for gRPC services, which is presented as a
list of available endpoints. This is enabled either by querying a server that supports
[server reflection](https://github.com/grpc/grpc/blob/master/src/proto/grpc/reflection/v1/reflection.proto),
by reading proto source files, or by loading in compiled "protoset" files (files that contain
encoded file [descriptor protos](https://github.com/google/protobuf/blob/master/src/google/protobuf/descriptor.proto)).
In fact, the way the tool transforms JSON request data into a binary encoded protobuf
is using that very same schema. So, if the server you interact with does not support
reflection, you will either need the proto source files that define the service or need
protoset files that `grpcui` can use.

This repo also provides three library packages:
1. `github.com/fullstorydev/grpcui`: the building blocks for embedding a gRPC web form into
   any Go HTTP server: the HTML form, the JavaScript code that powers it, a sample CSS file,
   and HTTP handlers for invoking RPCs and describing methods.
2. `github.com/fullstorydev/grpcui/standalone`: a single HTTP handler that provides the
   gRPC web UI the `grpcui` command serves, including the enclosing page, CSRF protection
   and examples, plus optional schema reloading (`WithSchemaReloader`) and storage
   (`WithStorage`). The command's Host-header check (DNS-rebinding protection),
   `-max-time` and `-base-path` are added in `cmd/grpcui` and are not part of the handler.
   The web form itself is plain JavaScript and CSS with no third-party dependencies.
3. `github.com/fullstorydev/grpcui/storage`: the SQLite store and its JSON API, which keep
   history, saved requests, drafts, variables, flows and passkeys.

See [Using grpcui as a library](docs/command-line.md#using-grpcui-as-a-library).

## Features

**Calling methods**
- All kinds of RPC methods, including streaming ones. Streaming calls are live: response
  messages show up as the server sends them, and for client and bidirectional streams you
  can keep sending messages, then finish sending or cancel.
- Plain-text and TLS servers, with options for TLS configuration and mutual TLS.
- Schema from server reflection, `.proto` source files or protoset files, and a **Reload
  schema** button that loads it again without restarting.

**The request**
- A searchable method tree (Cmd/Ctrl+K) grouped by package and service.
- A form built from the request type, with switches for field presence, oneofs, lists, maps,
  collapsible sections and rich inputs for well-known types (`Timestamp`, `Duration`, `Any`,
  `Struct`, wrappers, …).
- A **JSON** tab to edit or paste the whole request, and a **grpcurl** tab with the
  equivalent command.
- **Fake data**: fills the request with made-up values that fit each field's name.
- Request metadata at several scopes (global, package, service, method and request), with
  inheritance and per-request overrides.
- A timeout per call.

**The response**
- Status, duration, headers, trailers and syntax-highlighted JSON messages, with error
  details.
- For unary calls: badges for the `oneof` case that came back, field errors marked on the
  request form, and, when a call fails with `UNAUTHENTICATED`, a button to run a flow marked
  for that (for example one that gets a new token) and send the request again.
- Each method keeps its last response while the page is open. A streaming call still running
  stops when you switch to another method.

**Keeping your work**
- **History** of your calls per target server (the newest 100 are kept).
- **Saved requests** with names and descriptions, and **examples** from `-examples`.
- **Drafts**: what you type into a method's form survives switching methods and restarting.
- A local **SQLite database** (default on a loopback address), or the browser's storage.
- **Import and export** of saved requests, flows, passkey flows and variables, with headers
  and secrets left out by default.

**Automation**
- **AI assistants**: with `-mcp`, an assistant such as Claude Code can call methods and run flows over MCP.
  The web UI asks you first, and hides secrets and, unless you allow it, response values.
- **Variables and environments**: `{{name}}` in request fields and headers, Globals plus
  environments such as `dev` and `staging`, secret values, and built-in values such as
  `{{$uuid}}` and `{{$email}}`.
- **RPC flows**: multi-step flows that call RPCs, ask you for values (such as a code
  from a text message), upload a file to a presigned URL, save results into variables or headers, and branch on the result or
  status code.
- **Passkey flows**: test a server's WebAuthn registration and sign-in RPCs with a built-in
  virtual authenticator, or the device's own passkeys.

## Installation

### From this repository

The module path is still `github.com/fullstorydev/grpcui`, so `go install
github.com/fullstorydev/grpcui/cmd/grpcui@latest` and `brew install grpcui` install the
upstream release, without this fork's features. Build from a clone instead:

```shell
git clone https://github.com/jakin010/grpcui.git
cd grpcui
make install
```

`make install` installs `grpcui` (and the demo test server) into the `bin` sub-folder of
your `$GOPATH`. If that folder is in your `$PATH`, you're ready. `go install ./cmd/grpcui`
installs only `grpcui`.

If you encounter compile errors, you could have out-dated versions of `grpcui`'s
dependencies. You can update the dependencies by running `make updatedeps`.

### Running without install

```shell
go run ./cmd/grpcui -plaintext localhost:9019
```

Run the package, not the single file `./cmd/grpcui/grpcui.go`, or the `-unix` flag is
missing.

### Docker

Releases come with an image, `ghcr.io/jakin010/grpcui`, and `docker build -t grpcui .` builds
one. It serves the UI on port 8080 (`-bind=0.0.0.0 -port=8080
-open-browser=false`). Because it isn't bound to a loopback address, it uses no database
unless you pass `-db`. See [Docker](docs/command-line.md#docker).

## Usage

```shell
grpcui [flags] address
```

The usage doc explains the numerous options:
```shell
grpcui -help
```

Many flags control how `grpcui` connects to the gRPC server (TLS, headers, timeouts,
descriptor sources). Others control `grpcui` itself, for example:

- `-port`: the web UI's port. Without it, a free port is picked each run.
- `-bind`: the address the web UI listens on (default `127.0.0.1`).
- `-db`: the SQLite database, or `-db=""` for none.
- `-examples`: a file of example requests.
- `-mcp`: lets an AI assistant call methods, with your OK (see [AI assistants](docs/mcp.md)).
- `-base-path`, `-allow-host`, `-public-url`, `-open-browser`, `-extra-js`, `-extra-css`, `-also-serve`,
  `-default-header`, `-service`, `-method`, `-debug-client`.

The [command-line reference](docs/command-line.md) describes every flag.

### Trying it out

The repository has a demo server with services to try every feature, including passkey and
multi-step flows:

```shell
go run ./testing/cmd/testsvr -port 9019
grpcui -plaintext 127.0.0.1:9019
```

See [the demo test server](docs/command-line.md#the-demo-test-server).

### Web Form
When you run `grpcui`, it shows the URL of the web UI and, when run from a terminal, opens it
in your browser:

```
$ grpcui -plaintext localhost:12345
gRPC Web UI available at http://127.0.0.1:60551/
```

The page has a top bar (environment, timeout, the **Invoke** button and buttons for
variables, flows, passkeys (only with grpcui's database), reload schema, history, assistant (only with `-mcp`) and theme), a sidebar with the method tree, the
request on the left and the response on the right.

<p align="center">
  <img alt="web UI screenshot" width="888" src="doc-images/grpc-web-ui.png">
</p>

*The screenshots in this README show an earlier version of the form.*

### Request Form
The form is built from the request type. Each row is a field, with its name and type, a
switch that sets or unsets it, and its value. Fields start switched on with their default
values, except `optional` fields (in proto2 files, every field that isn't required or
repeated), oneofs and `Any` fields. Repeated fields have *Add item* and a remove button per
item; oneofs have a radio button per case and *None*; nested messages, lists and maps can be
collapsed.

<p align="center">
  <img alt="web UI message fields" width="408" align="top" src="doc-images/fields.png">
  <img alt="web UI message fields, with some values" width="420" align="top" src="doc-images/fields-filled-out.png">
</p>

For RPCs that accept a *stream* of requests, the request is a list of messages:

<p align="center">
  <img alt="web UI request stream" width="380" src="doc-images/streams-repeated.png">
</p>

Well-known types get special inputs: wrapper types such as `google.protobuf.StringValue` are
edited like their value, and `google.protobuf.Timestamp` has a date, a time and a *Now*
button:

<p align="center">
  <img alt="web UI timestamp" width="640" src="doc-images/timestamp.png">
</p>

See [The request form](docs/web-form.md#the-request-form) for every input type.

### JSON and grpcurl
The **JSON** tab shows the request in the standard
[JSON mapping for Protocol Buffers](https://protobuf.dev/programming-guides/json/). You can
edit it or paste a whole request; the form updates when you leave the editor. For streaming
requests, the JSON is an array of messages.

<p align="center">
  <img alt="web UI request JSON" width="600" src="doc-images/raw-json.png">
</p>

The **grpcurl** tab shows the call as a `grpcurl` command, with your variables replaced by
their values. Headers added with `-H`/`-rpc-header` are not included, and built-in values
such as `{{$uuid}}` are made up separately, so they won't match what Invoke sends.

### Responses
Click **Invoke** (or press Cmd/Ctrl+Enter). The response panel shows the status and duration
and has the tabs **Body** (the response messages as JSON, or the error and its details),
**Headers** and **Trailers**. Streaming calls show a live timeline of messages sent and
received. See [Invoking and responses](docs/web-form.md#invoking-and-responses).

<p align="center">
  <img alt="web UI response" width="500" src="doc-images/response.png">
</p>

### Metadata
Headers can be set globally, per package, service or method, or on one request; narrower
scopes override broader ones. Scopes are kept in the database, per server. Headers given with `-H` and
`-rpc-header` are added on the server and override the UI. See
[Request metadata](docs/metadata.md).

### History, Saved Requests and Drafts
Every call is added to the history (the clock button), which keeps the newest 100 per target server. Save a request with Saved › Save
current request (Cmd/Ctrl+S). What you type into a method's form is kept as a draft, shown by
an *Edited* badge. See [History, saved requests and drafts](docs/history-saved-drafts.md).

### Database
When the web UI is only reachable from your machine (the default `-bind` of 127.0.0.1, or
another loopback address), grpcui keeps history, saved requests, drafts, variables, flows,
passkey flows, passkeys, metadata scopes and the selected environment in a SQLite database in
your user configuration folder
(`~/.config/grpcui/grpcui.db` on Linux, `~/Library/Application Support/grpcui/grpcui.db` on
macOS, `%AppData%\grpcui\grpcui.db` on Windows). Every browser on the machine shares it. The
file is readable only by your user. Use `-db path` for another file, or `-db=""` for none.

Without a database, the web UI keeps its data in the browser's local storage (per address and
port, so use a fixed `-port`), and passkey flows are not available. Settings
such as the theme are always kept in the browser. If `-bind` makes the UI reachable from other
machines, grpcui uses no database unless you pass `-db` explicitly, since anyone who can
reach the UI could read it.

The web UI only answers requests addressed to `localhost` or an IP address (only a loopback one
when bound to a loopback address), which keeps other websites from reaching it through DNS
rebinding. If you open it under another host name, allow that name with `-allow-host`, for
example `-allow-host grpcui.local`. See [Host names](docs/command-line.md#host-names).

### Import and Export
Saved requests, passkey flows, RPC flows and variables can be exported to a JSON file and
imported elsewhere. Headers and secret variable values are left out unless you choose to
include them; passkeys are never exported. A file with only saved requests is a plain list
that also works with `grpcui -examples`; anything else is an envelope
`{"grpcui": 1, "exportedAt", "rpcFlows", "passkeyFlows", "environments", "saved"}`. Importing
skips what is already there and renames items whose name is taken. The
[Import and export guide](docs/import-export.md) documents every field, the duplicate rules,
how Globals merge and how passkey steps are relinked.

### Variables and Flows
Write `{{name}}` in a request field, a header or a flow step, and it is replaced with the
variable's value when the request is sent. Globals apply everywhere; a selected environment
overrides them. Built-in values such as `{{$uuid}}` and `{{$email}}` are made up each time.
See [Variables and environments](docs/variables.md).

A *flow* runs steps one after another: RPC calls, passkey flows, and steps that ask you for
a value. Steps can save values into variables (and headers such as
`authorization: Bearer {{accessToken}}`) and branch on a `oneof` case or a status code. See
[RPC flows](docs/rpc-flows.md), which includes a worked example.

### Passkey Flows
grpcui can test a server's passkey (WebAuthn) RPCs: a passkey flow maps a "begin" response to
passkey options and the passkey's result to a "finish" request. It uses a built-in virtual
authenticator that works for any relying party, or this device's passkeys. Passkey flows need
grpcui's database. See [Passkey flows](docs/passkeys.md).

## Descriptor Sources
The `grpcui` tool can operate on a variety of sources for descriptors. The descriptors
are required, in order for `grpcui` to understand the RPC schema, translate inputs
into the protobuf binary format as well as translate responses from the binary format
into text. The sections below document the supported sources and what command-line flags
are needed to use them.

### Server Reflection
Without any additional command-line flags, `grpcui` will try to use [server reflection](https://github.com/grpc/grpc/blob/master/src/proto/grpc/reflection/v1/reflection.proto).

Examples for how to set up server reflection can be found [here](https://github.com/grpc/grpc/blob/master/doc/server-reflection.md#known-implementations).

### Proto Source Files
To use `grpcui` on servers that do not support reflection, you can use `.proto` source
files.

In addition to using `-proto` flags to point `grpcui` at the relevant proto source file(s),
you may also need to supply `-import-path` flags to tell `grpcui` the folders from which
dependencies can be imported. They are searched in the order given.

Just like when compiling with `protoc`, you do *not* need to provide an import path for the
location of the standard protos included with `protoc` (which contain various "well-known
types" with a package definition of `google.protobuf`). These files are "known" by `grpcui`
as a snapshot of their descriptors is built into the `grpcui` binary.

### Protoset Files
You can also use compiled protoset files with `grpcui`. Protoset files contain binary
encoded `google.protobuf.FileDescriptorSet` protos. To create a protoset file, invoke
`protoc` with the `*.proto` files that define the service:

```shell
protoc --proto_path=. \
    --descriptor_set_out=myservice.protoset \
    --include_imports \
    my/custom/server/service.proto
```

The `--descriptor_set_out` argument is what tells `protoc` to produce a protoset,
and the `--include_imports` argument is necessary for the protoset to contain
everything that `grpcui` needs to process and understand the schema.

### Combining sources
- `-proto` and `-protoset` can't be used together.
- Giving either one turns reflection off, unless you also pass `-use-reflection=true`. Then
  the services listed come only from reflection, and the files fill in messages and
  extensions that reflection doesn't know.
- `-service` and `-method` limit which services and methods are shown.
- The **Reload schema** button re-reads the files and asks the server again.
