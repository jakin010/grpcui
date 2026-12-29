# RPC flows

A *flow* runs steps one after another. A step calls an RPC, runs a
[passkey flow](passkeys.md), asks you for a value or a file, or uploads a file. Steps can save values from responses,
headers and trailers into [variables](variables.md) for later steps and later requests, and
can branch on what came back.

Typical uses: sign in and keep the access token in a variable sent as
`authorization: Bearer {{accessToken}}`; create fresh test data on every run; walk through a
multi-step order that needs a code from a text message.

Flows are kept in grpcui's database, or in the browser when there is no database.

## The Flows sheet

The flow button in the top bar opens the Flows sheet. Each flow shows its chain of steps and
has **Run**, **Edit**, **Duplicate** (makes "name (2)") and **Delete** (variables it saved
are kept). The footer has **Import**, **Export…** (flows and passkey flows ticked) and **New
flow**. A new flow starts with the current request as its first step when a method is
selected.

## The flow editor

- **Name**.
- **Generated for each run**: values made up when the flow starts (see below).
- The **steps**. Each step card has a number, a type badge (`rpc`, `passkey`, `ask`, `file`, `upload`), an
  optional name, buttons to move it up or down, and remove.
- **Add a step**: *RPC call*, *Passkey flow*, *Ask the user*, *Choose a file* or *Upload*.
- **Offer this flow when a request fails with UNAUTHENTICATED**.

### RPC steps

- The method (a method the server no longer has is shown as "(missing)").
- The request JSON, with an **Insert…** menu for built-in values, **Fill from earlier steps**
  and **Use the current request**.
- **Headers for this step**. The method's inherited metadata (global, package, service and
  method scopes) is sent too.
- **Keep going if this step fails** (`onError: "continue"`).
- **Then save** rows and **Then go** branches (below).

**Use the current request** replaces the step's method, body and headers with the request in
the form. Its name, extracts and branches are kept.

**Fill from earlier steps** sets request fields to `"{{var}}"` when a variable from an
earlier step has the same name, ignoring case, `_` and `-` (so `hold_id` takes
`{{holdId}}`). It looks at generated values and at the variables saved or asked for by
steps **above** this one (by position, not by which branch reaches it). It skips repeated
and map fields, and fields already set. It runs by itself when you choose a method. It fills
at most one case of a oneof: the first matching case, or none when the request already sets
another case. With variables `loanId` and `barcode`, only `loan_id` is filled into
`ReturnBookRequest` of the [demo library](#worked-example-the-demo-library).

### Passkey steps

Choose a passkey flow ("name (Create passkey)" or "name (Sign in)"). The step runs the whole
passkey flow: begin, create or sign, finish and, for a new passkey, keep it. Needs a database.

- On success, extracts and branches see the **finish** response.
- Only when the begin response can't be turned into passkey options (for example it
  returned another oneof case, such as `invalid`) do the step's field branches see
  the **begin** response: the step fails, and a field branch on `invalid` catches
  it. Extracts don't run on a failed step. If creating, signing or finish fails, there is no
  response message, so only *if it fails* / *if it fails with status* branches can match.
- The error code comes from begin or finish. `CANCELLED` means the browser's passkey prompt
  was dismissed, or grpcui's *Which passkey should sign in?* dialog was closed.

### Ask the user steps

These pause the flow for a value only you have, such as a code from a text message.

- **Ask for**: the label. `{{variables}}` work, for example "The code sent to {{phone}}".
  Without one it reads "Value for {{var}}".
- **Save it as**: the variable and where to save it (default: this run only).
- **Hide what I type**: a password-style input; the step shows `••••` instead of the value.
- **Choose from a list instead of typing**: *List* is a variable holding a JSON array (or
  `{{var}}`), with an optional path into it; *Show* is the path of each item's label;
  *Save* is the path of the value to save (empty saves the whole item). The first item is
  preselected. It is an error when the variable isn't defined, isn't JSON, isn't a list, or
  is empty.
- **Then also save**: extracts that read other fields of the chosen item (for example its
  `name`). For a typed value, the only field is `value`.
- **Stop the flow** ends the run as stopped. Closing the run dialog does the same.

The value is saved before branches are checked.

### Choose a file and upload steps

These are for servers that don't take a file in a message, but return an address to send it
to, such as a presigned URL of S3-compatible storage. Such a flow has four steps: choose the
file, call the RPC that starts the upload, send the file, call the RPC that finishes it. See
the [example](#5-uploading-a-photo).

**Choose a file** pauses the flow until you choose one. *Then save* reads what later steps need
to know about it. A new step saves the first three:

| File detail | |
|---|---|
| `name` | The file name, without folders |
| `size` | In bytes |
| `type` | The MIME type, by the extension of the name |
| `sha256`, `md5` | Checksums, in hex |
| `sha256_base64`, `md5_base64` | Checksums, in base64, as `x-amz-checksum-sha256` and `Content-MD5` want them |

**Upload** sends the file:

- **File**: the step that chooses it.
- **Send to**: `PUT` or `POST`, and the address, such as `{{uploadUrl}}`. The file is the whole
  body. Forms (`multipart/form-data`) and uploads in parts aren't supported.
- **Headers from**: a variable that holds the headers the server says must be sent: a map such
  as `{"content-type": "video/mp4"}`, or a list of objects with `name` (or `key`) and `value`.
- **Headers for the upload**: your own. One of them replaces those of the same name from the
  server.
- **Keep going if this step fails**.

*Then save* can read a header such as `ETag`, the `status`, and the `body` (`body.key` if it is
JSON; at most 100 kB). In *Then go*, *if it fails with status* takes the HTTP status, such as
`403` or `412`. Every status that isn't 2xx is a failure, also a redirect: those aren't
followed. If a variable in the address or a header isn't defined, nothing is sent.

grpcui sends the file, not the browser, because storage servers rarely let pages of other
sites use them. The file isn't kept or changed on the way, and its exact size is sent as
`Content-Length`. Nothing is added but `User-Agent`, never your metadata such as
`authorization`.

- **You are asked first** when a file would go to a server for the first time, and can tick
  *Don't ask again for this server*, which this browser then remembers.
- [`-upload-host`](command-line.md#uploads) limits where files can go. Uploads are off when
  others may be able to open grpcui, unless you use it.
- **The address is a credential**: whoever has it can use it. In a run of a flow that uploads,
  what is after the `?` in web addresses is shown as `…`, and it is left out of history. A
  variable that holds such an address is marked secret when it is saved.

### Then save (extracts)

Each row saves one value into a variable:

| Setting | Choices |
|---|---|
| Variable | A name without spaces or braces. Picking a response field with an empty name fills it in camelCase from the last part of the path: `pass.desk_token` gives `deskToken`. |
| From | a response field (path), a response header, or a trailer (by name, ignoring case) |
| Path | Proto field names (`snake_case`), dots for nested fields and `[i]` for list items: `choose_copy.copies[0].copy_id`. Empty takes the whole message. Suggestions list the response's fields. |
| Save to | this run only / selected environment / globals |
| Also send as | not sent / `authorization: Bearer …` / a header named … |

- **Save to**: *selected environment* saves into Globals when no environment is selected. A
  value is always available to later steps of the run, whichever target you choose. New rows
  default to *selected environment*; a row with no target (in a file written by hand) is
  *this run only*.
- A new variable whose name contains `token`, `secret`, `password`, `key` or `auth` is
  marked secret.
- Values that aren't strings are saved as JSON text. Used as exactly `"{{var}}"`, a JSON
  object or array fills a message or list field again.
- **Also send as** writes (or overwrites) a **Global metadata** row
  `<header>: <prefix>{{var}}`, such as `authorization: Bearer {{accessToken}}`. Every later
  call sends it. The row stays after the flow ends. Combine it with *selected environment*
  or *globals*: with *this run only*, the header row outlives the variable, and later
  requests send an undefined `{{var}}`.

Extracts run only when the step succeeded. A value that isn't there is skipped quietly
when a branch matched, or when its path starts with a oneof case other than the one that
came back. Otherwise (including a missing header or trailer) it fails the step: "Couldn't
save variables: nothing at <path> for {{var}}".

### Then go (branches)

Branches are checked in order after the step runs; the **first** match wins.

| When | Matches |
|---|---|
| if the response has *field* | The field is present and not null in the response (or chosen item). |
| if it fails with status *CODE* | The step failed with that gRPC status name, such as `ALREADY_EXISTS`. |
| if it fails | The step failed in any way. |

| Then | Effect |
|---|---|
| Go to step N | Continues at that step. Earlier steps and the same step are allowed, for example to ask again after a wrong code. |
| end with an outcome | Ends the run with a label (and optionally a response field shown with it), as a valid end state such as "Access denied", not as an error. |
| end: done | Ends the run successfully. |
| end: failed | Ends the run as failed. |

Things to know:

- **Field branches are reliable for oneof cases and message fields.** grpcui's responses
  include default values (`-emit-defaults` is on by default), so a plain scalar field such
  as a `string` is always present, and a branch on it always matches.
- There is **no unconditional jump or end**. After the last step the run is done; otherwise
  it goes on to the next step. If other steps follow the main path (for example steps that
  pay a fine and try again), end the main path with a field branch on a field that is
  always there on that path, such as `pass` → end: done.
- A step **fails** when its call failed or an extract was missing, and either no branch
  matched or the matching branch is *end: failed*. A branch that matches an error and goes
  somewhere else (or ends otherwise) means the run carries on.
- With no matching branch, a failed step ends the run, unless **Keep going if this step
  fails** is ticked: then it goes on, and the run ends "Finished, with N failed steps".
- A run stops after **100** steps: "The flow ran 100 steps without finishing. Check its
  branches for a loop."

## Generated values

*Generated for each run* rows make values up once, when the flow starts, and keep them for
the whole run. Each row has a name, a template, a save target and a sample.

- The template can mix text, variables and built-ins: `qa+{{$timestamp}}@example.com`,
  `{{$username}}`. New rows start with `{{$uuid}}`.
- Rows are made in order, so a later one can use an earlier one.
- An undefined `{{variable}}` in a template stops the run before any step: "Generated value
  {{x}} uses {{y}}, which isn't defined."
- *this run only* (default), *selected environment* or *globals* says whether the value is
  also kept after the run.

For example, `user = {{$username}}` lets a sign-up flow use `{{user}}` in both its register
and login steps, and every run signs up a new user.

## Running a flow

**Run** opens the run dialog. It shows:

- a row per step, starting as pending. A step visited again (after a goto) gets another row,
  "(again)". Steps never reached show "Not run";
- which environment the run saves into ("Environment: X", or "No environment selected:
  variables come from Globals");
- notes on each row: the oneof case that came back, the error code, "Not defined: {{x}}"
  (the request was still sent, with the text as written), "Saved {{…}}" (names only),
  "Because …, going to step N", and any field errors in the response;
- *Generated for this run* and *Variables saved* (each value longer than 12 characters is
  shortened to its first 6 and last 4 characters, whether or not it is secret);
- **Edit flow**, **Close** and, when the run has finished, **Run again**.

Every RPC a flow makes is added to history; uploads aren't. For a streaming method only the first response
message is used.

The run ends as:

| End | Shown as |
|---|---|
| Done | "Finished", or "Finished, with N failed steps" |
| Outcome | "Outcome: <label>" with the detail, as information |
| Failed | "The flow stopped" with the reason, as an error |
| Stopped | You chose *Stop the flow* in an Ask or file step ("Stopped by you at step N."), or closed the dialog ("The run was closed.") |

While a flow runs, its values override Globals and the selected environment. They are
dropped when the run ends, except those saved to an environment or Globals.

An [AI assistant](mcp.md#running-flows) can run flows too, with your OK. It then answers the
*Ask the user* steps, and saves values only for the run or in an environment of its own.

## UNAUTHENTICATED offer

Tick **Offer this flow when a request fails with UNAUTHENTICATED** on a flow that gets a new
token. When a unary call then fails with `UNAUTHENTICATED`, the response says "Not signed
in, or the token expired." with up to three buttons, "Run "<flow>" and send again". The
request is sent again only when the flow ends as **done** (not with an outcome) and the
same method is still selected.

## Flow JSON reference

Flows are stored, exported and imported as `{"name": ..., "flow": {...}}`.

In an export file, flows are items of the `rpcFlows` array of
`{"grpcui": 1, "exportedAt": ..., "rpcFlows": [...], "passkeyFlows": [...]}` (the passkey
flows the steps run are included). Each step's `request.metadata` is left out unless
*Include metadata and secret values* is on. Passkey steps carry `passkeyFlow` (name) instead
of `passkeyFlowId`. See [Import and export](import-export.md).

```json
{
  "name": "Borrow a book",
  "flow": {
    "generate": [
      {"var": "requestId", "value": "test-{{$uuid}}", "saveTo": "flow"}
    ],
    "offerOnUnauthenticated": true,
    "steps": [
      {
        "id": "hold",
        "type": "rpc",
        "name": "Place the hold",
        "service": "librarydemo.Library",
        "method": "PlaceHold",
        "request": {
          "data": {"book_id": "tide"},
          "metadata": [{"name": "x-request-id", "value": "{{requestId}}", "enabled": true}]
        },
        "extract": [
          {"var": "copies", "from": "response", "path": "choose_copy.copies", "saveTo": "flow"}
        ],
        "branches": [
          {"when": {"field": "choose_copy"}, "then": {"goto": "pick"}},
          {"when": {"field": "waiting"},
           "then": {"end": "outcome", "label": "On the waiting list", "detailPath": "waiting.readers_before_you"}}
        ],
        "onError": "continue"
      },
      {"id": "pk", "type": "passkey", "passkeyFlowId": 3, "extract": []},
      {
        "id": "pick",
        "type": "input",
        "var": "copyId",
        "saveTo": "flow",
        "label": "Which copy?",
        "secret": true,
        "choices": {"from": "{{copies}}", "path": "", "labelPath": "branch", "valuePath": "copy_id"},
        "extract": []
      }
    ]
  }
}
```

### Top level

| Field | Type | Required | Notes |
|---|---|---|---|
| `name` | string | yes | Not blank (stored trimmed). Saving doesn't require unique names, but an import skips a flow identical to one already stored and renames a clashing one to "Name (2)". |
| `flow.steps` | array | yes | May be empty. |
| `flow.generate` | array | no | Generated values. |
| `flow.offerOnUnauthenticated` | `true` | no | Written only when ticked. |

### `generate[]`

| Field | Type | Notes |
|---|---|---|
| `var` | string | Required; no spaces, tabs, newlines or braces; unique in the flow. |
| `value` | string | Required template. |
| `saveTo` | `"flow"` \| `"env"` \| `"global"` | `"flow"` (this run only) when empty. |

### Fields of every step

| Field | Type | Notes |
|---|---|---|
| `id` | string | Unique in the flow. Branches refer to it. The editor makes one for every step. |
| `type` | `"rpc"` \| `"passkey"` \| `"input"` \| `"file"` \| `"upload"` | Required. Versions before 1.4.0 refuse flows with the last two. |
| `name` | string | Optional label. |
| `extract` | array | Then save rows. The editor always writes it, possibly empty. |
| `branches` | array | Then go rows. |
| `onError` | `"continue"` | Keep going if this step fails. The editor offers it on RPC and upload steps. |

### By step type

| Type | Fields |
|---|---|
| `rpc` | `service`, `method` (both required); `request: {data, metadata?: [{name, value, enabled}], timeout_secs?}`. The editor writes `data`, `metadata` only when there are rows, and keeps a `timeout_secs` it can't edit. Exports leave `metadata` out unless metadata is included. |
| `passkey` | `passkeyFlowId` (number, stored) or `passkeyFlow` (name, in exported files). One of them is required. |
| `input` | `var` (required; no spaces or braces), `saveTo` (default `"flow"`), `label`, `secret: true`, `choices: {from (required), path, labelPath, valuePath}`. |
| `file` | `label`. The step needs an `id`. |
| `upload` | `file` (the `id` of a `file` step) and `url` (both required), `method` (`"PUT"`, the default, or `"POST"`), `headers: [{name, value, enabled}]`, `headersFrom` (a variable). |

### `extract[]`

| Field | Type | Notes |
|---|---|---|
| `var` | string | Required. |
| `from` | `"response"` \| `"header"` \| `"trailer"` | Default `"response"`. |
| `path` | string | Response path, or the header or trailer name. |
| `saveTo` | `"flow"` \| `"env"` \| `"global"` | Empty means this run only (`"flow"`). |
| `header` | string | Also send as this header (Global metadata). |
| `prefix` | string | Put before the value in that header, such as `"Bearer "`. |

### `branches[]`

| Field | Shape | Notes |
|---|---|---|
| `when` | `{"field": "a.b"}` \| `{"code": "NOT_FOUND"}` \| `{"error": true}` | Exactly one. `code` is a gRPC status name, or for `upload` steps an HTTP status (not checked by the store). |
| `then` | `{"goto": "<step id>"}` \| `{"end": "success" \| "outcome" \| "fail"}` | Not both. `goto` must name a step of this flow. |
| `then.label` | string | For `end: "outcome"`: the outcome text (default "Ended at step N"). |
| `then.detailPath` | string | For `end: "outcome"`: a path in the step's response shown with it. |

### Validation

With a database, the store checks every flow saved or imported and answers 400 with the
first problem, such as `step 2, branch 1: goto names no step`. In an import, any invalid flow
rejects all the flows in the import (`item N: …`, counting items of the file's `rpcFlows`
array from 0). Environments and passkey flows from the same export file have already been
imported by then, in separate requests, and stay imported. Without a database these checks are
not run, but the editor makes similar ones when you save.

Not checked by the store: addresses, paths, header names, prefixes, labels, `onError`, `request`,
`secret`, the `choices` paths, `offerOnUnauthenticated`, and whether a passkey flow with that
id or name exists.

## Worked example: the demo library

The test server includes `librarydemo.Library`, an invented lending library with lockers you
open yourself. You order a card, add a passkey to it, and tap in at the desk with that
passkey to get a pass that works for 90 seconds. With a pass you can borrow a book.

```shell
go run ./testing/cmd/testsvr -port 9019 -upload-port 9020
grpcui -plaintext 127.0.0.1:9019
```

Demo rules (everything is in memory):

- `OrderCard` makes a card, or lists what is wrong with the request under `invalid`, with
  paths such as `post_to.postcode` and `favourites[1].genre`. A nickname that is in use gives
  `ALREADY_EXISTS`.
- `FinishTapIn` gives a `pass`, or `fine_due` when there is a fine on the card. A nickname
  that starts with `late` gets a fine; `PayFine` pays it.
- `PlaceHold`, `OpenLocker`, `ReturnBook` and `MyShelf` need
  `authorization: Bearer <desk_token>`, otherwise they fail with `UNAUTHENTICATED`. A new pass
  replaces the reader's old one.
- `PlaceHold`: book `moss` has one copy, which is held at once (`hold`). `tide` has three, so
  you choose one (`choose_copy`) and call it again with its `copy_id`. `owl` has none
  (`waiting`). A book you have already gives `ALREADY_EXISTS`, a third book at once
  `RESOURCE_EXHAUSTED`, and a copy someone else just took `FAILED_PRECONDITION`.
- The locker code is logged by the server, and also returned in the response trailer
  `x-demo-locker-code`, so a flow can read it. The third wrong code cancels the hold
  (`ABORTED`). A hold lasts 20 minutes.
- A passkey attempt works once, for 3 minutes.

### 1. Two passkey flows

Passkey steps need passkey flows first. `StartAddKey` returns `prompt.attempt` and
`prompt.public_key` (the whole WebAuthn options, as a `google.protobuf.Struct`), or `invalid`.
`StartTapIn` returns `attempt` and `public_key`.

Create them in the Passkeys sheet with **New flow** (or call the begin method once and use
*Make a passkey flow*).

**"Library: add key"** (kind register):

```json
{
  "name": "Library: add key",
  "kind": "register",
  "flow": {
    "authenticator": "virtual",
    "origin": "https://localhost",
    "begin": {
      "service": "librarydemo.Library",
      "method": "StartAddKey",
      "request": {"data": {"card_number": "{{cardNumber}}", "label": "grpcui"}}
    },
    "finish": {"service": "librarydemo.Library", "method": "FinishAddKey", "request": {"data": {}}},
    "map": {"$whole": {"from": "response", "path": "prompt.public_key"}},
    "result": {
      "attempt": {"from": "response", "path": "prompt.attempt"},
      "credential": {"from": "credential", "key": "$json"}
    }
  }
}
```

**"Library: use key"** (kind login):

```json
{
  "name": "Library: use key",
  "kind": "login",
  "flow": {
    "authenticator": "virtual",
    "origin": "https://localhost",
    "begin": {
      "service": "librarydemo.Library",
      "method": "StartTapIn",
      "request": {"data": {"card_number": "{{cardNumber}}"}}
    },
    "finish": {"service": "librarydemo.Library", "method": "FinishTapIn", "request": {"data": {}}},
    "map": {"$whole": {"from": "response", "path": "public_key"}},
    "result": {
      "attempt": {"from": "response", "path": "attempt"},
      "credential": {"from": "credential", "key": "$json"}
    }
  }
}
```

The begin requests use `{{cardNumber}}`, which the next flow saves. Without a card number,
`StartTapIn` lets the passkey say whose card it is.

### 2. Getting a card

Flow **"Library: get a card"**. Generated values: `nickname = reader-{{$timestamp}}` and
`fullName = {{$fullName}}`.

| # | Step | Request | Then save | Then go |
|---|---|---|---|---|
| 1 `card` | RPC `OrderCard` | `{"nickname": "{{nickname}}", "full_name": "{{fullName}}", "collect_at": "Hill"}` | `cardNumber` ← `card.card_number` (env) | has `invalid` → failed; `ALREADY_EXISTS` → outcome "That nickname is in use" |
| 2 `key` | Passkey "Library: add key" | | | has `invalid` → failed; `CANCELLED` → outcome "Passkey prompt dismissed" |

```json
{
  "name": "Library: get a card",
  "flow": {
    "generate": [
      {"var": "nickname", "value": "reader-{{$timestamp}}", "saveTo": "flow"},
      {"var": "fullName", "value": "{{$fullName}}", "saveTo": "flow"}
    ],
    "steps": [
      {"id": "card", "type": "rpc", "service": "librarydemo.Library", "method": "OrderCard",
       "request": {"data": {"nickname": "{{nickname}}", "full_name": "{{fullName}}", "collect_at": "Hill"}},
       "extract": [{"var": "cardNumber", "from": "response", "path": "card.card_number", "saveTo": "env"}],
       "branches": [
         {"when": {"field": "invalid"}, "then": {"end": "fail"}},
         {"when": {"code": "ALREADY_EXISTS"}, "then": {"end": "outcome", "label": "That nickname is in use"}}
       ]},
      {"id": "key", "type": "passkey", "passkeyFlow": "Library: add key", "extract": [],
       "branches": [
         {"when": {"field": "invalid"}, "then": {"end": "fail"}},
         {"when": {"code": "CANCELLED"}, "then": {"end": "outcome", "label": "Passkey prompt dismissed"}}
       ]}
    ]
  }
}
```

- The nickname is new on every run, so `ALREADY_EXISTS` never happens. Generate a fixed one,
  such as `robin`, and run the flow twice to see it.
- A nickname such as `a b` ends the run as failed, with the field errors listed.
- If `StartAddKey` rejects the label (clear it in the passkey flow to try this), there are no
  passkey options, so the step fails and its branches see the begin response: `invalid`.
- `CANCELLED` only happens with a `device` authenticator; the `virtual` one never prompts.

These examples name passkey flows as an exported file does. To load them, put all the flows
into one file, `{"grpcui": 1, "passkeyFlows": [...], "rpcFlows": [...]}`, and use **Import**.
In the database a step has the flow's id instead, such as `"passkeyFlowId": 1`.

### 3. A new pass on UNAUTHENTICATED

Flow **"Library: tap in"**, with **Offer this flow when a request fails with
UNAUTHENTICATED** ticked:

| # | Step | Request | Then save | Then go |
|---|---|---|---|---|
| 1 `tap` | Passkey "Library: use key" | | `deskToken` ← `pass.desk_token` (env, send as Bearer); `fine` ← `fine_due.note` | has `pass` → done; has `fine_due` → step `ask`; `CANCELLED` → outcome "No passkey chosen" |
| 2 `ask` | Ask "{{fine}} Type yes to pay it" → `answer` | | | |
| 3 `pay` | RPC `PayFine` | `{"card_number": "{{cardNumber}}"}` | | has `receipt` → step `tap` |

```json
{
  "name": "Library: tap in",
  "flow": {
    "offerOnUnauthenticated": true,
    "steps": [
      {"id": "tap", "type": "passkey", "passkeyFlow": "Library: use key",
       "extract": [
         {"var": "deskToken", "from": "response", "path": "pass.desk_token", "saveTo": "env",
          "header": "authorization", "prefix": "Bearer "},
         {"var": "fine", "from": "response", "path": "fine_due.note", "saveTo": "flow"}
       ],
       "branches": [
         {"when": {"field": "pass"}, "then": {"end": "success"}},
         {"when": {"field": "fine_due"}, "then": {"goto": "ask"}},
         {"when": {"code": "CANCELLED"}, "then": {"end": "outcome", "label": "No passkey chosen"}}
       ]},
      {"id": "ask", "type": "input", "var": "answer", "saveTo": "flow",
       "label": "{{fine}} Type yes to pay it", "extract": []},
      {"id": "pay", "type": "rpc", "service": "librarydemo.Library", "method": "PayFine",
       "request": {"data": {"card_number": "{{cardNumber}}"}}, "extract": [],
       "branches": [{"when": {"field": "receipt"}, "then": {"goto": "tap"}}]}
    ]
  }
}
```

- Because step 1 saves `deskToken` with *send as Bearer*, Global metadata now sends
  `authorization: Bearer {{deskToken}}`, and `MyShelf` works from the form.
- Only one of the two values in step 1 comes back. The other is skipped quietly, because it is
  in another case of the `outcome` oneof.
- The `pass` branch stops the run before the steps that pay a fine. To see those, order a card
  with a nickname such as `late-lark`. The Ask step doesn't check the answer: *Stop the flow*
  is how you say no.

Call `MyShelf` before tapping in, or more than 90 seconds after, and it fails with
`UNAUTHENTICATED`. The response offers **Run "Library: tap in" and send again**: the flow gets
a new pass, the Global `authorization` header uses the new `{{deskToken}}`, and `MyShelf` is
sent again.

### 4. Borrowing a book

Run "Library: tap in" first. Then flow **"Library: borrow a book"**:

| # | Step | Request | Then save | Then go |
|---|---|---|---|---|
| 1 `hold` | RPC `PlaceHold` | `{"book_id": "tide"}` | `holdId` ← `hold.hold_id`; `lockerCode` ← trailer `x-demo-locker-code`; `copies` ← `choose_copy.copies` | has `hold` → step `code`; has `choose_copy` → step `pick`; has `waiting` → outcome "On the waiting list" (detail `waiting.readers_before_you`); `ALREADY_EXISTS` → outcome "You have this book already"; `UNAUTHENTICATED` → outcome "Tap in first" |
| 2 `pick` | Ask "Which copy?" → `copyId`, list from `copies`, show `branch`, save `copy_id`; also save `branch` ← `branch` | | | |
| 3 `choose` | RPC `PlaceHold` | `{"book_id": "tide", "copy_id": "{{copyId}}"}` | `holdId`, `lockerCode` as in step 1 | `FAILED_PRECONDITION` → step `hold` |
| 4 `code` | Ask "The code for your locker (demo: {{lockerCode}})" → `code` | | | |
| 5 `open` | RPC `OpenLocker` | `{"hold_id": "{{holdId}}", "locker_code": "{{code}}"}` | `loanId` ← `loan.loan_id` (env) | has `wrong_code` → step `code`; `ABORTED` → step `hold` |
| 6 `shelf` | RPC `MyShelf` | `{}` | | |

```json
{
  "name": "Library: borrow a book",
  "flow": {
    "steps": [
      {"id": "hold", "type": "rpc", "service": "librarydemo.Library", "method": "PlaceHold",
       "request": {"data": {"book_id": "tide"}},
       "extract": [
         {"var": "holdId", "from": "response", "path": "hold.hold_id", "saveTo": "flow"},
         {"var": "lockerCode", "from": "trailer", "path": "x-demo-locker-code", "saveTo": "flow"},
         {"var": "copies", "from": "response", "path": "choose_copy.copies", "saveTo": "flow"}
       ],
       "branches": [
         {"when": {"field": "hold"}, "then": {"goto": "code"}},
         {"when": {"field": "choose_copy"}, "then": {"goto": "pick"}},
         {"when": {"field": "waiting"}, "then": {"end": "outcome", "label": "On the waiting list", "detailPath": "waiting.readers_before_you"}},
         {"when": {"code": "ALREADY_EXISTS"}, "then": {"end": "outcome", "label": "You have this book already"}},
         {"when": {"code": "UNAUTHENTICATED"}, "then": {"end": "outcome", "label": "Tap in first"}}
       ]},
      {"id": "pick", "type": "input", "var": "copyId", "saveTo": "flow", "label": "Which copy?",
       "choices": {"from": "copies", "labelPath": "branch", "valuePath": "copy_id"},
       "extract": [{"var": "branch", "from": "response", "path": "branch", "saveTo": "flow"}]},
      {"id": "choose", "type": "rpc", "service": "librarydemo.Library", "method": "PlaceHold",
       "request": {"data": {"book_id": "tide", "copy_id": "{{copyId}}"}},
       "extract": [
         {"var": "holdId", "from": "response", "path": "hold.hold_id", "saveTo": "flow"},
         {"var": "lockerCode", "from": "trailer", "path": "x-demo-locker-code", "saveTo": "flow"}
       ],
       "branches": [{"when": {"code": "FAILED_PRECONDITION"}, "then": {"goto": "hold"}}]},
      {"id": "code", "type": "input", "var": "code", "saveTo": "flow",
       "label": "The code for your locker (demo: {{lockerCode}})", "extract": []},
      {"id": "open", "type": "rpc", "service": "librarydemo.Library", "method": "OpenLocker",
       "request": {"data": {"hold_id": "{{holdId}}", "locker_code": "{{code}}"}},
       "extract": [{"var": "loanId", "from": "response", "path": "loan.loan_id", "saveTo": "env"}],
       "branches": [
         {"when": {"field": "wrong_code"}, "then": {"goto": "code"}},
         {"when": {"code": "ABORTED"}, "then": {"goto": "hold"}}
       ]},
      {"id": "shelf", "type": "rpc", "service": "librarydemo.Library", "method": "MyShelf",
       "request": {"data": {}}, "extract": []}
    ]
  }
}
```

- `copies` is saved as a JSON array, which the Ask step turns into a list.
- The trailer is only there when a hold was placed. In step 1 a missing one is skipped
  quietly, because a branch matched.
- A wrong code comes back as `wrong_code` (not an error), so step 5 goes back to step 4. After
  the third one the call fails with `ABORTED`, and the run starts over with a new hold.
- If you take longer than 90 seconds, the pass expires and the next call fails with
  `UNAUTHENTICATED`, which ends the run. Tap in and run it again.
- To run it again after borrowing the book, call `ReturnBook` with
  `{"loan_id": "{{loanId}}"}` first. Change `tide` to `moss` or `owl` to try the other
  outcomes of step 1.

### 5. Uploading a photo

`StartPhoto` returns a signed address for a photo on the library's noticeboard, and the headers
to send. It needs no pass, but the test server needs `-upload-port`. The file must be an image,
a text file or an MP4 video.

| # | Step | Request | Then save | Then go |
|---|---|---|---|---|
| 1 `file` | Choose a file | | `fileName` ← `name`; `fileSize` ← `size`; `fileType` ← `type` | |
| 2 `start` | RPC `StartPhoto` | `{"file_name": "{{fileName}}", "content_type": "{{fileType}}", "size_bytes": "{{fileSize}}"}` | `photoId` ← `upload.photo_id`; `uploadUrl` ← `upload.upload_url`; `uploadHeaders` ← `upload.headers` | has `invalid` → failed |
| 3 `put` | Upload to `{{uploadUrl}}`, headers from `uploadHeaders` | | `etag` ← header `ETag` | `403` → step `start` |
| 4 `finish` | RPC `FinishPhoto` | `{"photo_id": "{{photoId}}", "etag": "{{etag}}"}` | | |

```json
{
  "name": "Upload a photo",
  "flow": {
    "steps": [
      {"id": "file", "type": "file", "label": "A photo for the noticeboard", "extract": [
        {"var": "fileName", "path": "name"},
        {"var": "fileSize", "path": "size"},
        {"var": "fileType", "path": "type"}
      ]},
      {"id": "start", "type": "rpc", "service": "librarydemo.Library", "method": "StartPhoto",
        "request": {"data": {"file_name": "{{fileName}}", "content_type": "{{fileType}}", "size_bytes": "{{fileSize}}"}},
        "extract": [
          {"var": "photoId", "path": "upload.photo_id"},
          {"var": "uploadUrl", "path": "upload.upload_url"},
          {"var": "uploadHeaders", "path": "upload.headers"}
        ],
        "branches": [{"when": {"field": "invalid"}, "then": {"end": "fail"}}]},
      {"id": "put", "type": "upload", "file": "file", "url": "{{uploadUrl}}", "headersFrom": "{{uploadHeaders}}",
        "extract": [{"var": "etag", "from": "header", "path": "ETag"}],
        "branches": [{"when": {"code": "403"}, "then": {"goto": "start"}}]},
      {"id": "finish", "type": "rpc", "service": "librarydemo.Library", "method": "FinishPhoto",
        "request": {"data": {"photo_id": "{{photoId}}", "etag": "{{etag}}"}}, "extract": []}
    ]
  }
}
```

An address works once and for 5 minutes. The second upload to it fails with `412`; another size
or type than you announced fails with `403`.
