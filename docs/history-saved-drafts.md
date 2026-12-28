# History, saved requests and drafts

## Where they are kept

When grpcui uses a database (see [`-db`](command-line.md#database)), history, saved
requests and drafts are kept there, shared by every browser on the machine. Otherwise the
web UI keeps them in the browser's local storage.

If the database can't be reached when the page loads, the page shows "Couldn't reach
grpcui's database" and keeps everything in the browser for that visit.

The first time a database is available, history and saved requests that were kept in the
browser are moved into it, once. Variables and RPC flows kept in the browser are not moved.

Browser storage belongs to one origin, including the port. Without a database, use a fixed
`-port`, or each run starts empty.

## History

Every call you make is added to the history: unary calls, streaming calls (with every
message sent), the calls made by flows, and those of an [AI assistant](mcp.md).

- History is kept **per target server**, newest first by start time.
- At most **100 entries per target** are kept (in the browser, also at most about 1 MB), and
  as many of an assistant's calls.
- Each entry records the request as it was **sent**: `{{variables}}` already replaced
  (secret values included) and every header sent, inherited ones included. It also keeps
  the duration and the response or failure.

Open the History sheet with the clock button. You can filter by method and, for each entry:

- **Load** it into the form. Every header sent comes back as the request's own header and
  inherited metadata is switched off for that request, so it replays exactly.
- **Save as a saved request**, which keeps only the headers that were the request's own
  (as written). The body is the one that was sent, so `{{variables}}` in a request saved
  from history are already replaced by their values, secrets included.
- **Delete** it.

An assistant's calls have an *Assistant* badge and show up while the sheet is open. They keep
secrets as `{{name}}`, and headers of yours that may hold a credential as *Hidden*. Load fills
those in from the headers you have set now, and tells you if one is no longer there. The entry
also shows what the assistant got back, until grpcui restarts.

The sheet also has **Clear history** (asks first) and **Export**.

### History export

**Export** writes `history.json`, an array in nearly the same shape as an `-examples` file:

```json
[
  {
    "name": "Example #1 @ 2026-11-12T09:30:00.000Z",
    "description": "",
    "service": "test.KitchenSink",
    "method": "Ping",
    "request": {
      "timeout_seconds": 5,
      "metadata": [{"name": "authorization", "value": "Bearer eyJhbGciOi..."}],
      "data": {"label": "hello"}
    }
  }
]
```

- The timeout is `timeout_seconds`, not `timeout_secs` as in saved requests. The web UI
  reads both names, including for entries in an `-examples` file, because that file is
  served to the page unchanged. Only the Go `standalone.Example` type ignores
  `timeout_seconds`, which matters only when examples are built in code with `WithExamples`.
- The file holds what was actually sent, including inherited headers and secret variable
  values. There is no switch to leave them out. Check the file before sharing it.

- In an assistant's entries, secrets are written as `{{name}}`, and hidden headers are left out.

There is no history import. Importing `history.json` with an Import button turns its entries
into saved requests.

## Saved requests

Save the current request with **Saved › Save current request…** or Cmd/Ctrl+S. A saved
request keeps:

- the name and an optional description;
- the request body, with `{{variables}}` as written;
- the timeout;
- the request's own headers (not inherited metadata).

Saving under a name that this method already has replaces that saved request (the button
then reads *Replace*).

Saved requests are **not** per target: they are shared by every server in the database, or
by every server at the same grpcui address in the browser.

The **Saved** menu lists:

- *Saved for <method>*: this method's saved requests;
- *Examples*: the entries of the `-examples` file, those for the current method first;
- *Save current request…* and *Manage saved requests…*.

*Manage saved requests…* opens a sheet where you can filter saved requests by name, service
or method, load them, rename them or change their description, delete them, select some,
and import or export them (see [Import and export](import-export.md)). To change the request
itself, load it, edit it and save it again under the same name.

## Examples (`-examples`)

`grpcui -examples file.json` reads a JSON array of example requests at start-up. They are
listed under *Examples* in the Saved menu and are read-only. They are held in memory and
never written to the database.

```json
[
  {
    "name": "Ping with a label",
    "description": "A short check that the server is up",
    "service": "test.KitchenSink",
    "method": "Ping",
    "request": {
      "timeout_secs": 5,
      "metadata": [{"name": "x-tenant", "value": "acme"}],
      "data": {"label": "hello"}
    }
  }
]
```

| Field | Required | Notes |
|---|---|---|
| `name` | no | Shown in the menu. A missing name is shown as "Example N". |
| `description` | no | |
| `service` | yes | Fully-qualified service name. |
| `method` | yes | Method name. |
| `request.timeout_secs` | no | Seconds. |
| `request.metadata` | no | `[{name, value}]`, the request's own headers. |
| `request.data` | no | The request JSON; an array of messages for client-streaming methods. When missing, the method's default request is loaded. |

A saved-requests-only export is in this format and works with `-examples`. A combined export
(the `{"grpcui": 1, …}` envelope) does not: grpcui fails to start with "failed to decode json
to examples". See [Import and export](import-export.md).

## Drafts

What you type into a method's form is kept as a **draft**: switch to another method and back,
or restart grpcui, and it is still there.

- A draft keeps the request body, the request's own headers (switched-off rows included),
  the switches for inherited headers, and whether inherited metadata is turned off, as after
  loading a history entry. It does **not** keep the timeout.
- Drafts are kept per target server and method: in the database (up to 500 per target), or
  in the browser.
- A draft is saved about 400 ms after your last change, and right away when you switch
  method or leave the page.
- A form that equals the defaults has no draft.
- `{{variables}}` are kept as written.
- Invoking does not clear a draft. Loading a history entry, saved request or example
  replaces the form, and that becomes the new draft.

A method with a draft shows an **Edited** badge on its method card. **Reset** asks for
confirmation, then puts the defaults back (body and the request's own headers). Saved
requests and history are kept.

If the schema changed and the draft's body no longer fits, the body starts from the defaults
(the draft's headers are still restored) and a toast says "Couldn't restore the draft of …".
