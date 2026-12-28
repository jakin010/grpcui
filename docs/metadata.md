# Request metadata

Metadata (gRPC headers) can be set at several **scopes**. A header set at a broad scope,
such as Global, is sent with every call below it unless a narrower scope changes it.

## Scopes and precedence

From lowest to highest priority:

1. **Server defaults**: headers given with `-default-header` when grpcui started. They are
   read-only in the UI and marked "from server defaults".
2. **Global**: the *Global metadata* row at the top of the sidebar.
3. **Package**: each package level in turn, `a`, then `a.b`, then `a.b.c`.
4. **Service**.
5. **Method**.
6. **This request**: the request's own headers, in the Metadata card above the form.

Open a scope with the tag button next to a package, service or method in the tree, or with
the *Global metadata* row. The tag button shows how many header rows are set
there, switched-off ones included. For a compacted package row, it counts every package level
the row stands for.

## How scopes merge

- A header set at a higher scope replaces **every** value of that header from lower scopes.
- Several enabled rows with the same name at one scope send several values.
- Switching off all of a header's rows at a scope stops that header being inherited from
  above, for that scope and everything below it.
- Header names are compared ignoring case.
- `{{variables}}` work at every scope and are replaced when the call is sent; the scope
  keeps the `{{…}}` (see [Variables](variables.md)).

## The Metadata card

The request panel's Metadata card shows:

- a count of the headers the request will send;
- an **Inherited** list. Each row has a switch to leave that header out of this request
  only, its value or values, an *overridden* badge when this request sets the same name,
  and a *from …* badge that opens the scope it came from;
- a **This request** editor: rows with an on/off switch, name, value and remove button,
  and *Add header*.

The request's own headers and the per-request switches are part of the method's
[draft](history-saved-drafts.md#drafts). A saved request keeps only the request's own
headers that are switched on. The switches for inherited headers are not saved, and neither
are inherited headers.

When you load a history entry, every header that was sent comes back as the request's own
header, and inheritance is turned off so the call replays exactly. A notice says so and has
a **Turn on** button.

## The scope sheet

Opening a scope shows a sheet titled *Metadata · Global* (or *Package x*, *Service x*,
*Method x*) with:

- a **Set here** editor for that scope's headers;
- an **Inherited** list of headers coming from above, each with an **Override** button
  that copies the header to this scope with its first value;
- for a compacted package row such as `a.b.c`, a picker to choose which package level to
  edit.

## Where scopes are kept

When grpcui uses a [database](command-line.md#database), global, package, service and method
headers are kept there, per server: the target address, together with `-authority` and
`-unix` when those are used. Every page of that server shares them. Other open pages pick up a
change when you switch to them, or right away with [`-mcp`](mcp.md). Without a database, they are kept in the browser's
local storage, per grpcui address and target. The bottom of the scope sheet says which. They
are not part of exports.

A token typed as a header value is stored in the database as it is, and like everything there
it can be read through grpcui's [`/api`](storage-api.md#access-and-security). It is better to
put it in a secret [variable](variables.md#secrets) and write `{{name}}` in the header.

Headers that an older grpcui kept in the browser are moved to the database once, when the page
loads, to the server that is opened first. Scopes that already have headers in the database are
left as they are, and a message names those that differ.

If the headers can't be read from the database, calls are not sent, rather than sent without
them. The page says so and offers to try again.

An [RPC flow](rpc-flows.md) extract set to "send as a header" writes a Global metadata row
such as `authorization: Bearer {{accessToken}}`. That row stays after the flow ends. If
Global metadata already has a header with that name, its value is replaced and the row is
switched on; no new row is added.

## Headers set on the command line

| Flag | Shown in the form | Sent with RPCs | Sent with reflection | Notes |
|---|---|---|---|---|
| `-default-header 'name: value'` | Yes, as read-only server defaults | Yes, unless changed in the UI | No | Only a default; a higher scope can replace it or switch it off. |
| `-H 'name: value'` | No | Yes | Yes | Replaces a header with the same name set in the form. |
| `-rpc-header 'name: value'` | No | Yes | No | Replaces a header with the same name set in the form. |
| `-reflect-header 'name: value'` | No | No | Yes | |
| `-preserve-header name` | No | Yes | No | Copies that header from the browser's HTTP request into the RPC, for example a token added by an authenticating proxy. When the HTTP request has it, it replaces a header with the same name set in the form or with `-H`/`-rpc-header`; when it doesn't, those values are sent unchanged. |

All of them can be repeated. With `-expand-headers`, `${NAME}` in the values of `-H`,
`-rpc-header`, `-reflect-header` and `-default-header` is replaced with the environment
variable `NAME` (not in `-preserve-header`).

Headers from `-H`, `-rpc-header` and `-preserve-header` are added on the server, so they
don't appear in the grpcurl tab or in history.

An [AI assistant's](mcp.md) calls also get the headers of the scopes and those from `-H` and
`-rpc-header`, but not those from `-preserve-header`.
