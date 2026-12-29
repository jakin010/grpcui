# AI assistants (MCP)

With `-mcp`, grpcui is also an [MCP](https://modelcontextprotocol.io) server. An AI assistant
such as Claude Code can then find your methods, call them with your headers and variables,
run your [flows](rpc-flows.md), and read the answers. You are asked in the web UI before it
calls a method or runs a flow, and it sees the values in an answer only if you say so. To skip that, see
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
- Secret variables from an [environment of the assistant](#environments-of-the-assistant) are
  listed with their values, since the assistant chose them. Open one to see it. The card calls
  them *its own secret*; allowing one never allows a secret of yours with the same name.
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
a field or header where you haven't allowed it, sets a header, or leaves out one of yours. A
header that its own environment adds, or that uses a variable from it, counts as set by it. The
same goes for one of its variables that holds a secret of yours, because a server sent it back,
and for a new value of one that names a field or header.

A call waits 120 seconds (see `-mcp-approval-timeout`). Then, or if the assistant gives up or
no page is open, nothing is sent. The card ignores clicks for the first moment after it shows
up, so that a click meant for something else doesn't answer it.

### Flows

When the assistant runs a [flow](rpc-flows.md) or a [passkey flow](passkeys.md), one card
covers the whole run. It lists every method the flow can call, its passkey flows, the
environment, what it asks the assistant for, where it uses secrets, and the variables it
saves; open *Definition* for everything. It also shows the values of variables that come from
an environment of the assistant. The flow runs as the card shows it: changes to the flow, your
variables or your headers after that count for the next run.

**Always allow in …** covers later runs of the flow in that environment, until the flow or a
passkey flow it runs changes. Then you are asked again, and the card says so. You are also
asked again when it would use a secret or header it didn't use before. It doesn't cover
calls outside the flow, and always allowing a method doesn't cover flows that call it.

**Let the assistant see the values** is for all answers in the run. When it is off, the
assistant sees the status of each step, and only the numbers of the options in a list, not
their texts.

### Imports and saved requests

Before the assistant adds flows or a saved request, a card shows each one with its definition.
If it wants to replace a flow of yours, the card says so and shows yours too. This can't be
always allowed.

### Files and uploads

A [flow that uploads a file](rpc-flows.md#choose-a-file-and-upload-steps) asks the assistant
which one. The assistant can suggest a file, by its path on the computer grpcui runs on, or
let you choose one. It never gets what is in the file, only its name, size and type, and the
checksums if it may see the values.

- **A card for each file** shows its full path and size, and where the flow sends it. Allow it,
  deny it, or choose another file in the page. This can't be always allowed. If there is no
  file at a path, the assistant is told so without asking you.
- **A card for each upload** shows the server, the address and the names of the headers before
  anything is sent. **Always allow in …** covers later uploads to that server from any flow.
  Servers you name with [`-upload-host`](command-line.md#uploads) don't ask.
- With `-mcp-files ~/test-uploads`, the assistant sees the names of the files in that folder and
  can use them, also in folders below it, without the first card. A link in it that leads
  elsewhere counts as a file outside it.
- The file has to stay as it was when it was chosen, or the upload fails.

### Allowing all calls

```shell
grpcui -mcp -mcp-allow-all -port 8080 -plaintext localhost:9019
```

With `-mcp-allow-all`, every call, flow and import goes ahead right away, without a card and
without an open grpcui page, and the assistant sees the values in the answers. **That includes methods that
change or delete data, and nobody checks a call first**, so only use it with a server for
development or testing. What it means:

- Limit what the assistant can call with `-service` and `-method`. That also limits the web UI.
- The assistant may put your secret variables in any field or header, and leave out your
  headers, without asking. It still [doesn't see their values](#what-is-hidden).
- **Pause the assistant** in the [Assistant sheet](#the-assistant-button) still stops it, and
  its calls are still in History.
- Your own calls in history stay hidden from the assistant, except for methods you *always
  allowed* with their values.
- It can replace your flows with others of the same name.
- It can't upload files, unless you give it a folder with `-mcp-files`. It can then send every file
  in that folder to any server that `-upload-host` allows, without a card.
- Nothing is added to **Always allowed**, so without the flag, grpcui asks you again.

grpcui prints a warning when it starts, and the Assistant sheet shows one.

## The Assistant button

The robot button in the top bar has a dot while a call waits or the assistant is paused. It
opens a sheet with:

- the address and the command to connect Claude Code, and which clients are connected;
- **Pause the assistant**: denies waiting calls, stops running ones and refuses new ones,
  until you turn it off or restart grpcui. It also stops runs of flows;
- **Notify me on this computer when it waits for me**, for when the page is hidden. The
  notification has the method's name but nothing of the request;
- **Always allowed**: the methods and flows you allowed, per environment, with a switch for the values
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
| `list_flows` | Your flows, or the steps of one | no |
| `run_flow` | Runs a flow or passkey flow until it ends or asks for something | unless allowed, or with `-mcp-allow-all` |
| `continue_flow` | Answers what a run asks for, or stops it | no; the run was allowed. But for [files and uploads](#files-and-uploads) |
| `import_flows` | Adds or replaces flows | yes, except with `-mcp-allow-all`; not to only check them |
| `export_flows` | Your flows as JSON, without the credentials in them | no |
| `list_passkeys` | The site and user name of the passkeys grpcui made, also when the server chose them; never the private key | no |
| `list_saved` | Your saved requests, without the credentials in them | no |
| `save_request` | Adds a saved request | yes, except with `-mcp-allow-all` |
| `set_variable`, `remove_variable` | Changes a variable in an [environment of its own](#environments-of-the-assistant) | no |
| `reload_schema` | Loads the methods again, like the button in the web UI. Not there if grpcui can't reload | no |

It can't change Globals, your environments, your headers or the selected environment, delete
flows, passkeys or history, or allow its own calls.

A call uses the server grpcui is connected to, the environment selected in the web UI, and
your global, package, service and method headers. The assistant can't pick another environment
of yours; it can only say which one it expects, and the call fails if another is selected. It
can use an [environment of its own](#environments-of-the-assistant) instead. It can use
`{{variables}}` without seeing the values of secret ones.

It is stricter than the form, so that the card shows what the server gets. Nothing is sent if
a variable isn't defined, a field is set twice, a field that takes one value gets a list, or a
header is one that gRPC sets itself (such as `user-agent`).

### Running flows

`run_flow` runs a flow in grpcui itself, so no page has to be open for it, except to allow it.
It returns when the flow ends, or when it needs something: a value for an *Ask the user*
step, a choice from a list, a file, or which passkey to use. The assistant then goes on with
`continue_flow`. A run that nobody answers for 30 minutes is stopped, and so is one whose
request the assistant cancels while calls are being made.

The answer has the status of the run (`waiting`, `success`, `outcome`, `fail` or `stopped`)
and of each step, the history ids of the calls, and the variables. Values of secret variables
and of *secret* inputs are never in it.

Passkey flows use the passkeys grpcui makes itself. A flow that uses
[your device's passkeys](passkeys.md) needs your browser, so the assistant can't run it.

Without an environment name, a run uses your selected environment and Globals, but what it
saves is gone when it ends; steps that save to Globals or Global metadata don't change them.
With a name, it uses and saves in that environment of the assistant.

### Environments of the assistant

The assistant can make environments of its own, by giving `run_flow`, `invoke_method` or
`set_variable` a name that you don't use. It can save values there: with `set_variable`, with a
flow, or with `save` in `invoke_method`, which takes a value from the answer. A token it saves
is a secret variable, and the assistant can use it in later calls without ever seeing it. So is
every value from an answer whose values you didn't let it see. A
flow step that also sends the variable as a header does so for the calls in that environment
only.

You find them under **Variables** with your own, where you can change or delete them. If you
select one, the assistant can't change it until you select another. Its headers are only sent
with the assistant's calls. The assistant can have at most 50.

Limits:

| | Default | At most |
|---|---|---|
| Time, unary response | 30 s | 120 s |
| Time, streamed responses | 10 s | 60 s |
| Streamed messages | 20 | 200 |
| Size of the responses | 100 kB | 100 kB |
| Waiting calls | | 5 |
| Running calls (more wait up to 10 s) | | 8 |
| Runs of flows, also those that wait for the assistant | | 10 |
| Flows in one import | | 50 |
| Places in one call where secrets or headers are used | | 100 |

With `-max-time`, calls can't take longer than that either. A stream that reaches a limit is
stopped, and the assistant gets the messages up to then. The server may still have done, or
may go on doing, what it was asked.

Errors the tools return:

| Code | Meaning |
|---|---|
| `denied`, `paused` | You denied the call, or paused the assistant. |
| `approval_timeout`, `no_page_open` | Nobody answered, or no grpcui page was open. |
| `busy` | Too many calls or flows are waiting or running. |
| `environment_mismatch` | Another environment is selected than the assistant expects. |
| `unknown_method`, `unknown_variable`, `invalid_request`, `not_found` | Something in the request is wrong. |
| `unknown_flow`, `ambiguous_flow`, `unknown_run`, `not_waiting` | There is no such flow or run, several flows have the name, or the run asks for nothing. |
| `needs_browser` | The flow uses the passkeys of your device. |
| `uploads_off`, `no_files` | The flow uploads a file, and `-upload-host` doesn't allow uploads, or `-mcp-allow-all` is on without `-mcp-files`. |
| `not_your_environment`, `environment_selected`, `unknown_environment`, `too_many_environments` | The environment is yours, or can't be used or made now. |
| `flows_changed`, `too_large`, `reload_failed` | Your flows changed while the import waited, the export is too large, or the server gave no schema. |
| `no_schema`, `server_down` | grpcui has no methods yet, or can't reach the gRPC server. |
| `cancelled` | The assistant cancelled the call, or grpcui was stopped. |
| `internal` | Something else; see grpcui's log. |

With each of these, nothing was sent, except that a run of a flow that is cancelled may have
made calls already; they are in History. A call that was sent and failed returns the gRPC status.

## What is hidden

In everything the tools return, grpcui replaces these with a label such as `{{accessToken}}`
or `[hidden]`:

- the values of secret variables, of every environment;
- the values of credential headers (such as `authorization` or `x-api-key`) from the scopes
  and from the command line, and the MCP token;
- in your saved requests and flows, also what is written in fields whose names suggest a
  credential, such as `password`;
- what is after the `?` in web addresses that have a signature, token or similar there, and in
  flows that upload a file, in all web addresses in answers;
- secret values in hex, base64 or URL encoding, inside longer text too, if they are at least 4
  characters long.

It can't recognise a secret that

- isn't marked as secret, or that grpcui has never seen, such as a new token in the answer to
  a login call. Leave the values hidden for such methods, or let the assistant save it;
- the server changed (hashed, encrypted, reversed, in another case), split up or cut short;
- is a key of a map in a saved answer, and is also the name of a field in the schema;
- is shorter than 4 characters and part of a longer text.

An assistant can also check a guess of a secret with calls that are sent: with a method that
sends back what it was sent, or by trying whether the server accepts a request. While no
grpcui page is open, it isn't told whether a request with a secret in it is valid, unless you
use `-mcp-allow-all`.

In a flow, a later call can send a value from an earlier answer. The card says so, but can't say
whether the server will put a secret of yours in that answer.

What the assistant itself wrote is not hidden from it. A secret variable that it set is only
replaced where it is a whole value, not inside longer text.

When it imports a flow or saves a request that you already have, and yours has a hidden
credential in it, you are asked first even though nothing would change. Otherwise the answer
would tell the assistant whether it guessed the credential. For the same reason, only checking
such an import gives the status `exists`.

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
| `-mcp-files folder` | A folder with files the assistant may upload without asking about each. See [Files and uploads](#files-and-uploads). |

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
front of the rest if others can reach it. `Options.AllowAll` is `-mcp-allow-all`,
and `Options.FilesDir` is `-mcp-files`. Flows can only upload files with `standalone.WithUploads`.
