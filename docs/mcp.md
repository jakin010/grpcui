# AI assistants (MCP)

With `-mcp`, grpcui is also an [MCP](https://modelcontextprotocol.io) server. An AI assistant
such as Claude Code can then find your methods, call them with your headers and variables,
and read the answers. You are asked in the web UI before it calls a method, and it sees the
values in an answer only if you say so. To skip that, see
[Allowing all calls](#allowing-all-calls).

```shell
grpcui -mcp -port 8080 -plaintext localhost:9019
claude mcp add --transport http grpcui http://127.0.0.1:8080/mcp
```

Keep a grpcui page open: that is where calls ask for your OK. Use a fixed `-port`, or the
address changes with every run.

## What the approval does and doesn't protect

It controls what an assistant can do *through MCP*. **It is not a sandbox.** grpcui's page and
its `/api` have no login, so any program running as you can read the stored secrets, call
`/invoke` directly, or allow its own requests. If your assistant can run commands or control
your browser, treat the approval as protection against mistakes, not against a program that
sets out to get around it. On a non-loopback `-bind`, the token protects only `/mcp`.

Other websites can't get at grpcui through your browser: it checks where requests come from,
and [which host name](command-line.md#host-names) they are addressed to.

## Answering a call

When the assistant calls a method you haven't allowed, a card shows up in the bottom right
corner of every open grpcui page. It shows what will be sent: the method, the server, the
environment, the messages with variables filled in, and the headers. What you see is what is
sent, also if you change a variable or a header in the meantime.

- Secret variables are shown as `{{name}}`, and the card says which secrets go where.
- Headers of yours that may hold a credential are shown as *Hidden*.
- Characters that don't show, or that change the direction of text, are written as `\u202E`.

| Button | Effect |
|---|---|
| **Deny** | Nothing is sent. The assistant is told not to try again. |
| **Allow once** | This call only. |
| **Always allow in …** | This and later calls of the method, on this server and in this environment, whatever the request says. |

**Let the assistant see the values** decides about the answer. When it is off, the assistant
gets the status code, the duration, the number of messages, and the names of the fields and
headers that came back, but no values and no error message. With *Always allow*, the switch
also covers later calls, and your own calls of the method in history. The card warns when
fields of the response look like they hold a credential.

An allowed method asks again when the assistant does something new with it: puts a secret in
a field or header where you haven't allowed it, sets a header, or leaves out one of yours.

A call waits 120 seconds (see `-mcp-approval-timeout`). Then, or if the assistant gives up or
no page is open, nothing is sent. The card ignores clicks for the first moment after it shows
up, so that a click meant for something else doesn't answer it.

### Allowing all calls

```shell
grpcui -mcp -mcp-allow-all -port 8080 -plaintext localhost:9019
```

With `-mcp-allow-all`, every call is sent right away, without a card and without an open
grpcui page, and the assistant sees the values in the answers. **That includes methods that
change or delete data, and nobody checks a call first**, so only use it with a server for
development or testing. What it means:

- Limit what the assistant can call with `-service` and `-method`. That also limits the web UI.
- The assistant may put your secret variables in any field or header, and leave out your
  headers, without asking. It still [doesn't see their values](#what-is-hidden).
- **Pause the assistant** in the [Assistant sheet](#the-assistant-button) still stops it, and
  its calls are still in History.
- Your own calls in history stay hidden from the assistant, except for methods you *always
  allowed* with their values.
- Nothing is added to **Always allowed**, so without the flag, grpcui asks you again.

grpcui prints a warning when it starts, and the Assistant sheet shows one.

## The Assistant button

The robot button in the top bar has a dot while a call waits or the assistant is paused. It
opens a sheet with:

- the address and the command to connect Claude Code, and which clients are connected;
- **Pause the assistant**: denies waiting calls, stops running ones and refuses new ones,
  until you turn it off or restart grpcui;
- **Notify me on this computer when a call waits**, for when the page is hidden. The
  notification has the method's name but nothing of the request;
- **Always allowed**: the methods you allowed, per environment, with a switch for the values
  and a button to remove each.

The assistant's calls also show up in [History](history-saved-drafts.md#history), with an
*Assistant* badge. Open one to see what the assistant got back, and to share the values of
that answer afterwards. grpcui keeps the last 50 of these answers in memory, not in the
database, so they are gone after a restart.

## What the assistant can do

| Tool | What it does | Asks you |
|---|---|---|
| `list_methods` | Methods (whether each needs your OK), the selected environment, and the names of variables | no |
| `describe_method` | A method's messages with their comments, and the names of the headers you have set for it | no |
| `invoke_method` | Calls a method | unless allowed, or with `-mcp-allow-all` |
| `read_history` | Recent calls, the assistant's and yours. For your calls it sees which fields and headers were set, not their values, unless the method is allowed with values | no |

A call uses the server grpcui is connected to, the environment selected in the web UI, and
your global, package, service and method headers. The assistant can't pick the environment; it
can only say which one it expects, and the call fails if another is selected. It can use
`{{variables}}` without seeing the values of secret ones.

It is stricter than the form, so that the card shows what the server gets. Nothing is sent if
a variable isn't defined, a field is set twice, a field that takes one value gets a list, or a
header is one that gRPC sets itself (such as `user-agent`).

Limits:

| | Default | At most |
|---|---|---|
| Time, unary response | 30 s | 120 s |
| Time, streamed responses | 10 s | 60 s |
| Streamed messages | 20 | 200 |
| Size of the responses | 100 kB | 100 kB |
| Waiting calls | | 5 |
| Running calls (more wait up to 10 s) | | 8 |
| Places in one call where secrets or headers are used | | 100 |

With `-max-time`, calls can't take longer than that either. A stream that reaches a limit is
stopped, and the assistant gets the messages up to then. The server may still have done, or
may go on doing, what it was asked.

Errors the tools return:

| Code | Meaning |
|---|---|
| `denied`, `paused` | You denied the call, or paused the assistant. |
| `approval_timeout`, `no_page_open` | Nobody answered, or no grpcui page was open. |
| `busy` | Too many calls are waiting or running. |
| `environment_mismatch` | Another environment is selected than the assistant expects. |
| `unknown_method`, `unknown_variable`, `invalid_request`, `not_found` | Something in the request is wrong. |
| `no_schema`, `server_down` | grpcui has no methods yet, or can't reach the gRPC server. |
| `cancelled` | The assistant cancelled the call, or grpcui was stopped. |
| `internal` | Something else; see grpcui's log. |

With each of these, nothing was sent. A call that was sent and failed returns the gRPC status.

## What is hidden

In everything the tools return, grpcui replaces these with a label such as `{{accessToken}}`
or `[hidden]`:

- the values of secret variables, of every environment;
- the values of credential headers (such as `authorization` or `x-api-key`) from the scopes
  and from the command line, and the MCP token;
- those values in hex, base64 or URL encoding, inside longer text too, if they are at least 4
  characters long.

It can't recognise a secret that

- isn't marked as secret, or that grpcui has never seen, such as a new token in the answer to
  a login call. Leave the values hidden for such methods;
- the server changed (hashed, encrypted, reversed, in another case), split up or cut short;
- is shorter than 4 characters and part of a longer text.

An assistant can also check a guess of a secret with calls that are sent: with a method that
sends back what it was sent, or by trying whether the server accepts a request. While no
grpcui page is open, it isn't told whether a request with a secret in it is valid, unless you
use `-mcp-allow-all`.

What the assistant itself wrote is not hidden from it.

## Permissions and the server

*Always allow* belongs to a method, an environment and a **server**. The server is the
address given to grpcui, together with `-authority` and `-unix` when those are used. If you
use one address for different servers, for example `localhost:9000` for several SSH tunnels,
they share their permissions, headers and selected environment. Pass a different `-authority`,
or use another port for each.

Permissions are kept in the database until you remove them. Deleting or renaming an environment
removes its permissions.

## Flags

| Flag | Meaning |
|---|---|
| `-mcp` | Serve the MCP server, at `/mcp` below `-base-path`. Needs a [database](command-line.md#database). |
| `-mcp-token-file file` | A file with a token of at least 32 characters, which clients must send as `Authorization: Bearer …`. Required when `-bind` isn't a loopback address. |
| `-mcp-approval-timeout seconds` | How long a call waits for you: 5 to 3600, 120 by default. |
| `-mcp-allow-all` | Send every call without asking you. See [Allowing all calls](#allowing-all-calls). |

With a token:

```shell
openssl rand -hex 32 > token.txt && chmod 600 token.txt
grpcui -mcp -mcp-token-file token.txt -port 8080 -plaintext localhost:9019
claude mcp add --transport http grpcui http://127.0.0.1:8080/mcp --header "Authorization: Bearer $(cat token.txt)"
```

The token is read when grpcui starts, so a new one needs a restart. See
[Docker](command-line.md#with-an-ai-assistant) for running it in a container.

Use a token too when a reverse proxy on the same machine makes grpcui reachable from
elsewhere: its requests look like local ones. Set `-public-url` to the address you open, so
that the assistant can tell you where to go.

`-preserve-header` doesn't apply to the assistant's calls, since they don't come from your
browser. `-H` and `-rpc-header` do.

## Using it from Go

```go
mcpServer, err := mcpserver.New(store, mcpserver.Options{})
if err != nil {
    return err
}
defer mcpServer.Close()

h := standalone.Handler(ch, target, methods, files,
    standalone.WithStorage(store.Handler()),
    standalone.WithMCP(mcpServer))
```

`WithMCP` needs `WithStorage` with the same store. It serves `/mcp`, and `/assistant/` for the
page. Only requests to `/mcp` can carry the token (`Options.BearerToken`); put your own login in
front of the rest if others can reach it. `Options.AllowAll` is `-mcp-allow-all`.
