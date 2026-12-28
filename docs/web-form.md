# Using the web form

When you start `grpcui`, it prints the address of the web UI:

```
$ grpcui -plaintext localhost:12345
gRPC Web UI available at http://127.0.0.1:60551/
```

When stdin is a terminal, grpcui also opens that address in your browser (pass
`-open-browser=false` to stop it).

## Page layout

**Top bar**, left to right:

- the sidebar toggle, the "gRPC UI" name and the target server address, with a dot that is
  green while the server is up and red while grpcui can't reach it (the `grpcui` command
  checks in the background; see [Starting before the server](command-line.md#starting-before-the-server));
- a breadcrumb for the selected method (package › service › method);
- the **Environment** select, which picks the variables requests use (see [Variables](variables.md));
- the **Timeout** box, in seconds;
- the **Invoke** button (Cmd+Enter on macOS, Ctrl+Enter elsewhere);
- buttons for **Variables** (braces), **Flows**, **Passkeys** (key, only shown when a
  database is in use), **Reload schema** (circular arrows, only shown when the server
  side supports it, which the `grpcui` command always does), **History** (clock),
  **Assistant** (robot, only shown with [`-mcp`](mcp.md)) and **Theme**.

**Sidebar**: a *Search methods* box (Cmd/Ctrl+K), a *Global metadata* row with a count of
the headers set there, and the method tree.

**Request panel**: the tabs **Form**, **JSON** and **grpcurl**, the **Fake data** button
(wand) and the **Saved** menu, a card describing the method, the **Metadata** card, and the
request itself.

**Response panel**: next to the request, with the call's status, a **Copy** button and the
response.

## Choosing a method

The method tree groups methods by package and service. A chain of packages that each hold
only one child is shown as one row, such as `a.b.c`. Packages and services are sorted by
name.

- Method rows show a `client`, `server` or `bidi` badge for streaming methods.
- Hovering a service shows its proto definition.
- Package, service and method rows have a tag button that opens that scope's metadata;
  the button shows how many headers are set there (see [Request metadata](metadata.md)).
- A package starts expanded when it holds the selected service, or when there are 12 or
  fewer services in total. The open and closed state is remembered in the browser.

**Search** matches, ignoring case, any part of a package name, a full service name or
`service.method`. When a package or service matches, all of its children are shown. In
the search box, ArrowDown moves to the first result, Enter selects the first matching
method and Escape clears the search.

**Keyboard in the tree**:

| Key | Action |
|---|---|
| ArrowUp / ArrowDown | Move between rows (ArrowUp on the first row goes back to the search box) |
| Home / End | First / last row |
| ArrowRight | Expand, or move into the row |
| ArrowLeft | Collapse, or move to the parent |
| Enter / Space | Select a method, or open or close a package or service |

On wide screens the sidebar can be collapsed, and that is remembered. On narrow screens it
is a drawer that closes once you pick a method.

The selected method is written into the address as `?serviceName=…&methodName=…`, so you
can link to it, and it is remembered in the browser. At start-up grpcui picks the method
from the address, then the remembered one, then the first method of the first service.

The **method card** shows the method name, a stream badge, its service and, when you have
changed the request, an *Edited · Reset* badge (see
[drafts](history-saved-drafts.md#drafts)). Its collapsible *Definition* shows the method's
proto source with comments.

## The request form

The form is built from the request message type. Each row is one field, with:

- the field name and type (`repeated T`, `map<K, V>`), and an info icon whose tooltip
  shows the field's proto definition and comments;
- a **switch** that sets or unsets the field (proto2 required fields show `*` instead);
- the value. An unset field shows its default, greyed out; an unset message shows "unset".

Turning a switch on fills in the field's starting value, opens the row and focuses the
first input.

**Starting values.** Every field starts switched on with its default value, except:

- fields declared `optional` in proto3, and in proto2 files every field that is neither
  required nor repeated;
- oneofs, which start at *None*;
- `google.protobuf.Any` fields, which start unset;
- a message field whose type is already being filled higher up, so recursive types end.

For a client-streaming method the request is a list that starts with one message.

**Oneofs** are a nested table with a radio button for each case and a *None* row. Choosing
a case clears the previous one and fills in the new case's starting value.

**Repeated fields** have one row per item, each with an **x** to remove it, and an
**Add item** button. Items that are messages can be collapsed on their own.

**Maps** are a list of key and value entries. Keys must be unique. 32-bit integer and bool
keys keep their JSON type; 64-bit integer keys are strings.

**Value inputs**:

| Type | Input |
|---|---|
| Enums | A select of value names. Numbers are accepted when a request is loaded. |
| Integers | Whole numbers, checked against the type's range. 64-bit integers are strings in JSON. |
| `float`, `double` | Numbers, plus `inf`, `+inf`, `-inf`, `infinity`, `infinite` and `nan`. |
| `bool` | A true/false toggle. |
| `string` | A text box. |
| `bytes` | Base64 (standard or URL-safe, not mixed), plus a **File** button that loads a file as base64. |
| Wrapper types (`Int32Value`, `StringValue`, …) | Edited like the scalar they wrap. |
| `Timestamp` | A date, a time (`HH:MM:SSZ`; am/pm and offsets are accepted) and a **Now** button. |
| `Duration` | A number and a unit (ns, µs, ms, s, min, h, days, weeks). |
| `Value`, `Struct` | JSON text. A `Struct` must be a JSON object. |
| `ListValue` | A list of `Value`. |
| `Any` | An `@type` box that suggests every message type in the schema (default `google.protobuf.StringValue`), then the message. A type not in the schema is edited as JSON. |

**Checking values.** Each input is checked when you leave it, and an error is shown under
it. Invoke, Fake data and switching tabs check the whole form first: they open the rows
around the first bad field, focus it, and show "Fix the highlighted field first". Field
errors the server reported (see [below](#annotations-on-unary-responses)) are only shown:
they don't block, and Invoke clears them before it sends.

**Collapsing.** Message, list, map, oneof, `Any` and `ListValue` fields have a chevron.
A collapsed row shows a summary instead of its value, such as "2 of 5 set", "3 items",
"2 entries", "x set" or the `Any` type name. Clicking the summary opens the row.
Alt-click a chevron to open or close everything inside it. *Expand all* and *Collapse all*
are in the toolbar above the form. Collapsed rows are remembered per method while the page
is open.

## The JSON tab

The JSON tab shows the request in the standard
[JSON mapping for Protocol Buffers](https://protobuf.dev/programming-guides/json/). You can
edit it or paste a whole request.

- The form is rebuilt from the JSON when you leave the editor.
- Both JSON names (`pageSize`) and proto names (`page_size`) are accepted. Unknown fields
  are an error.
- For a client-streaming method the JSON is an array, one element per message.
- **Format** pretty-prints the JSON; **Copy** copies it.
- The toolbar has an **Insert…** menu for the built-in `{{$…}}` values (see
  [Variables](variables.md#built-in-values)).
- While the JSON is invalid you can't switch to another tab.

`{{variable}}` placeholders in number, bool or enum fields must be written here as quoted
strings, because the form's inputs for those types only accept real values.

## The grpcurl tab

The grpcurl tab shows the same call as a [grpcurl](https://github.com/fullstorydev/grpcurl)
command, with a **Copy** button. The command includes:

- the grpcurl-relevant TLS flags grpcui was started with (`-plaintext`, `-insecure`,
  `-cacert`, `-cert`, `-key`);
- `-max-time` when a timeout is set;
- one `-H 'name: value'` for each header the request will send, after the metadata scopes
  are merged;
- `-d` with the request JSON, the target address and `service/method`.

`{{variables}}` are replaced with their values so the command works when pasted. That
includes secret values, so be careful where you paste it. Built-in `{{$…}}` values are made
up again each time the command is refreshed, so they differ from what a call sent. Headers
added on the server by `-H`, `-rpc-header` or `-preserve-header` are not shown.

## Fake data

The **Fake data** button (wand) fills the request with made-up values. It needs a valid
form.

- Strings are guessed from the field name: emails, phone numbers, names, user names,
  passwords, tokens, UUIDs and IDs, URLs and image URLs, domains, IP and MAC addresses,
  street, city, state, country, zip code, time zone, locale, currency, colour, company,
  job title, slug, file name, path, MIME type, version, status, hash, SKU and more.
- Numbers are guessed too: latitude and longitude, age, year, month, day, port,
  page size and limit, page, offset, percentages, rates, scores, prices, counts and
  durations.
- Time fields get recent times; names that suggest expiry get future times and birth
  dates get past ones.
- Enum values that look like placeholders (`…_UNSPECIFIED`, `UNKNOWN`, `INVALID`, `UNSET`,
  `NONE`, `DEFAULT`) are avoided.
- Optional fields are filled only when they are already switched on. A oneof keeps its
  chosen case; with none chosen, a random case is picked (not for proto3 `optional`
  fields). `Any` fields are left alone. Lists and maps keep their length and keys. An
  empty list gets one to three items, and an empty map gets one or two entries.
- For a client stream, every message in the list is filled.

## Timeout

The **Timeout** box in the top bar is in seconds; decimals are allowed. Empty means no
timeout; otherwise it must be greater than 0. The server applies it to the call.

The timeout is shared by all methods. It is not part of a draft and is not kept when the
page reloads. Loading a history entry, saved request or example sets it.

## Invoking and responses

Click **Invoke** or press Cmd/Ctrl+Enter. Each call is added to the
[history](history-saved-drafts.md#history).

The response panel shows:

- a **status badge**: *OK*, or the gRPC status code name (hover it for the number), then
  the duration and the number of messages;
- the tabs **Body**, **Headers** and **Trailers**, with counts. The last tab you chose is
  kept for later responses;
- in **Body**, each response message as syntax-highlighted JSON. Several messages are shown
  as "Message N" cards. A message that couldn't be decoded shows "Couldn't decode message N";
- for an error, the status name and code, the message, and the error **Details** as JSON;
- "Only X of Y request messages were accepted" when a client stream was cut short.

**Copy** copies the response body as JSON: an object when the method has no server stream and one message came back, otherwise an array.

`-emit-defaults` (on by default) makes response JSON include fields that have their
default value.

### Annotations on unary responses

For unary calls (not streaming ones), grpcui adds:

- **oneof badges**: for a single response message, each top-level oneof that is set shows
  a badge such as `oneof: choose_copy`.
- **field errors**: lists of items shaped like
  `{field: "post_to.postcode", reason: …, params: {…}}` (or with `description`,
  `message` or `code` instead of `reason`) are listed above the response and marked on the
  matching request fields. In an error's details any such list counts; in a successful
  response only lists under a key containing `error`, `violation`, `invalid` or
  `validation` (such as `invalid.problems` or `field_violations`), so a list of
  changes with a `field` isn't taken for errors. Paths may use proto or JSON names and
  `[i]` indexes, and reach fields inside oneofs and `optional` messages. Collapsed rows
  are opened. An error on a whole message (not a field with its own input) is only listed.
  A mark goes away when you edit that field, or on the next Invoke.
- **"Not signed in, or the token expired."**: when the call fails with `UNAUTHENTICATED`
  and some [RPC flows](rpc-flows.md#unauthenticated-offer) are marked for it, up to three
  buttons run such a flow and send the request again.
- **"This response has a passkey challenge."**: see [Passkey flows](passkeys.md#making-a-flow-from-a-response).

### Each method keeps its last response

When you switch to another method, the response panel of the current one is kept and shown
again when you come back. A unary response that arrives after you switched away goes to
its own method. This lasts until the page is reloaded. Loading a request from history,
saved requests or examples clears that method's response, and so does selecting the method
that is already shown again.

## Streaming calls

Any client-, server- or bidirectional-streaming method runs as a **live call**: response
messages show up as the server sends them.

- A live bar shows a pulsing dot and the buttons **Send**, **Finish sending** and
  **Cancel**. Send and Finish sending are shown only for client and bidi streams, until
  sending is finished.
- The status goes from *Opening* to *Live* to the result, with "N sent · M received" and
  the duration at the end.
- The tabs are **Messages**, **Headers** and **Trailers**. Messages is a timeline of
  "Sent N" and "Received N" cards with the time since the call started (`+1.2s`).
  Trailers arrive when the call ends.
- While the call can still send, the top-bar **Invoke** button becomes **Send**: it sends
  every message currently in the form again. Edit the form and press Send to send more.
  For server streams, or after Finish sending, it shows "Receiving…".
- **Finish sending** half-closes the call; **Cancel** cancels it.
- Switching to another method cancels the running call; its view is not kept.
- The history entry records every message sent.

Field-error, oneof, passkey and UNAUTHENTICATED annotations are not made for streaming
calls.

## Reload schema

The **Reload schema** button loads the schema again without restarting grpcui. It asks the
server again when using reflection, and re-reads `-proto` and `-protoset` files from disk.

- A toast says how many methods were added and removed.
- If the selected method still exists, it keeps its request when the request still fits;
  otherwise the form is reset and the toast says so.
- If the selected method is gone, its live call is stopped and the first method is
  selected.
- A live call on a method that still exists keeps running.
- If loading fails, the toast says "Couldn't reload the schema" and the old schema stays.

Library users get this button by passing `standalone.WithSchemaReloader`
(`standalone.HandlerViaReflection` adds one automatically).

The schema is also loaded again on its own each time the server comes up after being down
(including when grpcui started before the server). The page then shows the new methods
without being reloaded; a toast says what changed, and nothing is said when nothing did.
While the server is down and there are no methods, the page says it's waiting for the
server.

## Theme

The theme button opens **Light**, **Dark** and **System**. System follows the operating
system. The choice is kept in the browser.

## Keyboard shortcuts

Cmd on macOS, Ctrl elsewhere. These do nothing while a dialog is open.

| Shortcut | Action |
|---|---|
| Cmd/Ctrl+Enter | Invoke, or Send during a live call |
| Cmd/Ctrl+S | Save the current request |
| Cmd/Ctrl+K | Focus the method search (opens a collapsed sidebar) |

Also: the search box and tree keys above, ArrowLeft/ArrowRight and Home/End on tab lists,
ArrowUp/ArrowDown and Escape in menus, Escape to hide a tooltip, and Alt-click on a chevron.

## Debugging the page

Start grpcui with `-debug-client`, or set the environment variable `GRPC_WEBFORM_DEBUG` to
any non-empty value when `-debug-client` isn't given, and the page logs what it does to the
browser console.
