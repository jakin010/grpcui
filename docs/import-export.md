# Import and export

grpcui can export saved requests, passkey flows, RPC flows and variables to a JSON file that
other people (or another grpcui) can import. This page describes the file formats exactly,
what is and isn't exported, and how importing handles things that are already there.

## Where the buttons are

| Place | Import | Export… | Ticked when the dialog opens |
|---|---|---|---|
| Saved › Manage saved requests… | yes | yes | Saved requests |
| Passkeys sheet (key button; database only) | yes | yes | Passkey flows |
| Flows sheet (flow button) | yes | yes | Flows, Passkey flows |
| Variables sheet (braces button) | no | yes | Variables and environments |
| History sheet | no | *Export*, a separate format ([below](#history-export)) | n/a |

Every **Import** button reads any file grpcui exports, whatever is in it. To import
environments, use the Import button of the Saved, Passkeys or Flows sheet.

## The export dialog

The dialog has four sections. A section with nothing in it is disabled.

| Section | What is exported |
|---|---|
| Saved requests (N) | All saved requests; when the Saved sheet is open and rows are selected there, only those ("Only the ones selected in the list."). |
| Passkey flows (N) | All passkey flows. Needs a database. Passkeys and their keys are never exported. |
| Flows (N) | All RPC flows. The passkey flows their passkey steps run are added too, even when *Passkey flows* is not ticked. |
| Variables and environments (N) | Every environment. Globals is left out when it has no variables. |

Ticking nothing gives "Choose something to export."

### Metadata and secret values

One switch, **Include metadata and secret values**, off by default, controls everything that
can hold credentials:

| Off (default) | On |
|---|---|
| Saved requests have no `request.metadata`. | Their own headers are included. |
| Passkey flows have no `begin.request.metadata` or `finish.request.metadata`. | Included. |
| RPC flow steps have no `request.metadata`. | Included. |
| Secret variables are written with `"value": ""` (and `"secret": true`). | Their values are included. |

Everything else is always exported: request bodies (with `{{variables}}` as written), fixed
values in passkey mappings, origins, and the values of variables that aren't secret. Leave
the switch off unless everyone you share the file with should have those values.

### File names

| Exported | File | Format |
|---|---|---|
| Only *Saved requests* ticked | `grpcui-saved-requests-YYYY-MM-DD.json` | A bare array ([saved-requests file](#saved-requests-file-and--examples)) |
| Anything else | `grpcui-export-YYYY-MM-DD.json` | The [envelope](#the-envelope) |

## The envelope

```json
{
  "grpcui": 1,
  "exportedAt": "2026-11-12T09:30:00.000Z",
  "rpcFlows": [],
  "passkeyFlows": [],
  "environments": [],
  "saved": []
}
```

| Field | Type | Notes |
|---|---|---|
| `grpcui` | number | Format marker, `1`. Import treats any JSON object with a truthy `grpcui` as an envelope; the number is not checked. |
| `exportedAt` | string | ISO 8601 time of the export. Ignored on import. |
| `rpcFlows` | array of [RpcFlowExport](#rpcflowexport) | Present only when exported. |
| `passkeyFlows` | array of [PasskeyFlowExport](#passkeyflowexport) | Present only when exported (or needed by `rpcFlows`). |
| `environments` | array of [EnvironmentExport](#environmentexport) | Present only when exported. |
| `saved` | array of [SavedRequestExport](#savedrequestexport) | Present only when exported. |

The file is pretty-printed with two spaces. Items never carry `id`, `createdAt` or
`updatedAt`; ids are made new on import.

### SavedRequestExport

The same shape as an entry of an `-examples` file.

| Field | Type | Required | Notes |
|---|---|---|---|
| `name` | string | yes | |
| `description` | string | no | Written only when not empty. |
| `service` | string | yes | Fully qualified, such as `test.KitchenSink`. |
| `method` | string | yes | Such as `Ping`. |
| `request` | object | yes | |
| `request.timeout_secs` | number | no | Seconds. Written only when set. |
| `request.metadata` | `[{"name", "value"}]` | no | The request's own headers (not inherited metadata). Only with the switch on, and only when there are some. |
| `request.data` | any JSON | yes | The request body; for client-streaming methods an array of messages. Must not be `null`. |

```json
{
  "name": "Ping with a label",
  "description": "Smoke test",
  "service": "test.KitchenSink",
  "method": "Ping",
  "request": {
    "timeout_secs": 5,
    "metadata": [{"name": "x-tenant", "value": "acme"}],
    "data": {"label": "{{user}}"}
  }
}
```

### PasskeyFlowExport

| Field | Type | Notes |
|---|---|---|
| `name` | string | Required. |
| `kind` | `"register"` \| `"login"` | Required. |
| `flow` | object | The flow definition, as stored. |
| `flow.authenticator` | `"virtual"` \| `"device"` | grpcui's passkey or this device's. |
| `flow.origin` | string | Virtual flows only, such as `"https://localhost"`. |
| `flow.begin` | `{service, method, request: {data, metadata?}}` | The RPC that returns the challenge. |
| `flow.finish` | `{service, method, request: {data, metadata?}}` | The RPC that takes the credential. |
| `flow.map` | object | WebAuthn option → source. Keys: register `challenge`, `rp.id`, `rp.name`, `user.id`, `user.name`, `user.displayName`, `excludeCredentials`; login `challenge`, `rpId`, `allowCredentials`; both `$whole` (the whole options). |
| `flow.result` | object | Finish request field path → source. |

Sources:

| Source | Shape |
|---|---|
| A begin response field | `{"from": "response", "path": "prompt.public_key", "enc": "auto"}`; `enc` is `"auto"`, `"base64"`, `"text"` or `"hex"`, used for binary options |
| A fixed value | `{"from": "value", "value": "example.com"}` |
| A passkey result part (in `result` only) | `{"from": "credential", "key": "id"}`; keys `id`, `response.clientDataJSON`, `response.attestationObject`, `response.authenticatorData`, `response.transports`, `response.publicKey`, `response.publicKeyAlgorithm`, `response.signature`, `response.userHandle`, or `$json` (the whole credential as one JSON string) |

See [Passkey flows](passkeys.md) for what each one means.

### RpcFlowExport

| Field | Type | Notes |
|---|---|---|
| `name` | string | Required. |
| `flow` | object | `{steps, generate?, offerOnUnauthenticated?}`, as described in the [flow JSON reference](rpc-flows.md#flow-json-reference). |

Two differences from the stored flow:

- A passkey step refers to its passkey flow **by name**, `"passkeyFlow": "Library: use key"`,
  instead of by id (`passkeyFlowId`), since ids differ between databases. The passkey flow
  itself is in `passkeyFlows` of the same file.
- Steps have no `request.metadata` unless the switch is on. Without it, the headers of upload steps
  that may hold a credential have no value.

Flows with `file` or `upload` steps can't be imported into versions before 1.4.0: their `type`
is refused, with all RPC flows of the file.

### EnvironmentExport

| Field | Type | Notes |
|---|---|---|
| `name` | string | The global environment is always `"Globals"`. |
| `global` | `true` | Only on the global environment. |
| `vars` | array | |
| `vars[].name` | string | Not empty, no `{` or `}`, unique in the environment. |
| `vars[].value` | string | `""` for secrets when the switch is off. |
| `vars[].enabled` | boolean | Always written. Defaults to `true` when missing from a hand-written file. |
| `vars[].secret` | `true` | Only on secret variables. |

### A complete example

An export with one item of each kind, made with the switch **off**:

```json
{
  "grpcui": 1,
  "exportedAt": "2026-11-12T09:30:00.000Z",
  "rpcFlows": [
    {
      "name": "Sign in",
      "flow": {
        "offerOnUnauthenticated": true,
        "steps": [
          {
            "id": "s1",
            "type": "passkey",
            "passkeyFlow": "Sign in · Login",
            "extract": [
              {"var": "sessionUser", "from": "response", "path": "user_name", "saveTo": "env"}
            ],
            "branches": [
              {"when": {"code": "CANCELLED"}, "then": {"end": "outcome", "label": "Prompt dismissed"}}
            ]
          },
          {
            "id": "s2",
            "type": "rpc",
            "service": "test.KitchenSink",
            "method": "Ping",
            "request": {"data": {"label": "{{sessionUser}}"}},
            "extract": [],
            "onError": "continue"
          }
        ]
      }
    }
  ],
  "passkeyFlows": [
    {
      "name": "Sign in · Login",
      "kind": "login",
      "flow": {
        "authenticator": "virtual",
        "origin": "https://localhost",
        "begin": {
          "service": "passkeydemo.PasskeyDemo",
          "method": "BeginLogin",
          "request": {"data": {"userName": "{{user}}"}}
        },
        "finish": {
          "service": "passkeydemo.PasskeyDemo",
          "method": "FinishLogin",
          "request": {"data": {}}
        },
        "map": {
          "challenge": {"from": "response", "path": "challenge", "enc": "auto"},
          "rpId": {"from": "response", "path": "rp_id", "enc": "auto"},
          "allowCredentials": {"from": "response", "path": "credential_ids", "enc": "auto"}
        },
        "result": {
          "sessionId": {"from": "response", "path": "session_id"},
          "credentialId": {"from": "credential", "key": "id"},
          "clientDataJson": {"from": "credential", "key": "response.clientDataJSON"},
          "authenticatorData": {"from": "credential", "key": "response.authenticatorData"},
          "signature": {"from": "credential", "key": "response.signature"},
          "userHandle": {"from": "credential", "key": "response.userHandle"}
        }
      }
    }
  ],
  "environments": [
    {
      "name": "Globals",
      "global": true,
      "vars": [{"name": "user", "value": "alice", "enabled": true}]
    },
    {
      "name": "dev",
      "vars": [
        {"name": "user", "value": "bob", "enabled": true},
        {"name": "apiKey", "value": "", "enabled": true, "secret": true}
      ]
    }
  ],
  "saved": [
    {
      "name": "Ping with a label",
      "description": "Smoke test",
      "service": "test.KitchenSink",
      "method": "Ping",
      "request": {"timeout_secs": 5, "data": {"label": "{{user}}"}}
    }
  ]
}
```

## Saved-requests file and `-examples`

When only saved requests are exported, the file is a bare array of
[SavedRequestExport](#savedrequestexport), here with the switch **on**:

```json
[
  {
    "name": "Ping with a label",
    "service": "test.KitchenSink",
    "method": "Ping",
    "request": {
      "timeout_secs": 5,
      "metadata": [{"name": "x-tenant", "value": "acme"}],
      "data": {"label": "bob"}
    }
  }
]
```

This is also the format of `grpcui -examples file.json` (see
[Examples](history-saved-drafts.md#examples--examples)), so such a file can be passed to
`-examples` as is. An **envelope** file can't: grpcui fails to start with "failed to decode
json to examples". To turn part of an envelope into an examples file, take its `saved`
array.

## What is never exported

- **Passkeys** and their private keys (only passkey flows are exported).
- **History** (it has its own export, below).
- **Drafts**.
- **Responses**, including the last response kept per method.
- **Metadata scopes** (global, package, service and method headers), including headers a
  flow's *send as header* added.
- The selected environment, theme and other settings, and what an
  [AI assistant](mcp.md) may call.
- `-examples` entries, unless you saved them as saved requests.
- Ids and created/updated times.

## History export

The History sheet's **Export** writes `history.json`, an array in nearly the `-examples`
shape:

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
      "data": {"label": "alice"}
    }
  }
]
```

- The timeout field is **`timeout_seconds`**, a different name from `timeout_secs`. The web
  UI's import accepts both. `grpcui -examples` also accepts a history.json: the file is passed
  to the page as it is, and the form reads `timeout_seconds` when it loads an example. Only
  programs that decode the file into `standalone.Example` lose the field.
- It holds what was **actually sent**: `{{variables}}` already replaced (secret values
  included) and every header sent, inherited ones included. There is no switch to leave them
  out. Check the file before sharing it.
- The calls of an [AI assistant](mcp.md) are in it too. In those, secrets are written as
  `{{name}}`, and headers that may hold a credential are left out.
- There is no history import. Importing this file with an Import button turns each entry
  into a saved request.

## Importing

An [AI assistant](mcp.md) can import and export flows in the same format. It asks you before an
import, imports nothing if one flow is invalid, and can replace a flow that has the same name.

### What a file may contain

| File content | Imported as |
|---|---|
| A JSON object with a truthy `grpcui` key | An envelope: each section in turn |
| A JSON array | Saved requests (an `-examples` file, a saved-requests export, `history.json`) |
| `{"items": [...]}` | Saved requests (for example the output of `GET /api/saved`) |
| Anything else | Error: "That file doesn't hold anything grpcui can import" |
| Not JSON | Error: "That file isn't valid JSON" |

Saved requests are read leniently:

- the timeout comes from `timeout_secs`, else `timeout_seconds`, else `timeout`, and is kept
  only when it is a number above 0;
- `name`, `description`, `service` and `method` are trimmed;
- metadata rows with a blank name are dropped and values become strings (other fields such
  as `enabled` are dropped);
- `id`, `createdAt`, `startTime`, `ownMetadata` and similar fields are ignored.

Before sending anything, the page checks every saved request and stops at the first bad one
("Item 1: it needs a service and a method.", "… it needs a name.", "… it has no request
data.", counting from 1).

### Order and partial failures

An envelope is imported section by section, in this order:

1. `environments`
2. `passkeyFlows`
3. `rpcFlows`
4. `saved`

Each section is imported in one go: if **any** item in it is invalid, nothing in that section
is imported. Sections are not imported together, though: if a section fails, the sections
before it stay imported, the ones after it are not tried, and the toast says "Couldn't import
all of <file>: Imported X, Y before this failed: <reason>".

On success the toast says what was imported ("Imported 2 environments, 1 passkey flow,
1 flow, 3 saved requests") with notes for anything skipped or renamed.

### Duplicates: skip or rename

The same rules apply to every kind:

- **Skip**: an item is skipped when a stored item has the **same content** and the same name,
  or a numbered name made from it (`"<name> (2)"`, `"<name> (3)"`, …). Items imported earlier
  in the same import count as stored.
- **Rename**: otherwise, when the name is taken by **different content**, the item is
  imported under the first free name `"<name> (2)"`, `"<name> (3)"`, and so on.
- Importing the same file twice therefore adds nothing the second time.

What "same name" and "same content" mean for each kind:

| Kind | Names compared among | Content compared |
|---|---|---|
| Saved request | Saved requests of the same service and method | The request (`timeout_secs`, `metadata`, `data`), with keys sorted. The description is **not** compared. |
| Passkey flow | All passkey flows | The kind and the flow. Same name with another kind is renamed. |
| RPC flow | All RPC flows | The flow, **after** its passkey steps were relinked to local ids. |
| Environment | All environments, including Globals | The variables, in order (`name`, `value`, `enabled`, `secret`). An item named "Globals" without `"global": true` is imported as "Globals (2)" when its variables differ from your Globals. With a database, an item whose variables are exactly the same is skipped instead; without a database the browser always renames it. |

**Re-importing your own export made without metadata and secrets usually doesn't skip.**
Leaving out headers or blanking secret values changes the content, so you get copies such as
"dev (2)" or "Sign in (2)". Delete the copies, or export with the switch on for a backup.

### How Globals merges

An environment with `"global": true` is never added as a new environment, and its name is
ignored. Instead:

- each of its variables is added to your Globals **only if Globals has no variable with that
  name**;
- existing variables keep their value, on/off state and secret flag, so a blank secret in the
  file never overwrites a real value;
- if nothing was added, it counts as skipped.

When any imported secret variable has an empty value, the toast notes "Secret values weren't
in the file: fill them in under Variables."

### Relinking passkey steps by name

Passkey flows are imported before RPC flows so that RPC-flow passkey steps can be linked:

1. Importing `passkeyFlows` returns, for each item, the id of the passkey flow it now is:
   the new one, the renamed one, or the existing one it matched when skipped.
2. For each RPC-flow passkey step with `"passkeyFlow": "<name>"`, grpcui looks up that name
   among the passkey flows just imported, then among existing passkey flows with exactly
   that name.
3. When found, the step gets `passkeyFlowId` and loses `passkeyFlow`.
4. When not found, the step keeps `"passkeyFlow": "<name>"`, and the toast says "N passkey
   steps name a passkey flow that isn't here. Edit those flows to choose one." Such a step
   starts working once a passkey flow with that name exists.

Without a database, passkey flows are not imported ("Passkey flows need grpcui's database,
so they weren't imported.") and their steps stay unlinked.

**Pitfall:** if a passkey flow was deleted, its RPC-flow steps point at nothing. They are then
exported without `passkeyFlow` or `passkeyFlowId`, and importing that file fails the whole
`rpcFlows` section with `item N: step M: passkeyFlowId or passkeyFlow is required` (and
`saved` is not tried). Fix those steps before exporting.

### Validation errors

With a database, the store checks every item and rejects the section with a message naming
the item (counting from 0):

| Kind | Errors |
|---|---|
| Saved requests | `name must not be empty`, `service must not be empty`, `method must not be empty`, `request is required`, `request.data is required and must not be null`, `request.timeout_secs must not be negative` |
| Passkey flows | `name must not be empty`, `kind must be "register" or "login"`, `flow must be a JSON object` |
| RPC flows | `name must not be empty`, `flow must be a JSON object with a steps array`, and the step, branch, extract and generated-value rules in the [flow reference](rpc-flows.md#validation) |
| Environments | `name must not be empty` (unless global), `vars[i]: name must not be empty`, `vars[i]: name must not contain { or }`, `vars[i]: "x" is defined twice` |

Without a database the browser applies the same skip, rename and Globals rules, but only
saved requests are checked.

## Import API

The web UI imports through the [storage API](storage-api.md). Each endpoint takes
`{"items": [...]}` or a bare array, needs the CSRF header, and imports nothing if any item is
invalid (400 `item N: …`).

| Endpoint | Body items | Result |
|---|---|---|
| `POST /api/saved/import` | SavedRequestExport | `{"imported": N, "skipped": M, "renamed": R}` |
| `POST /api/flows/import` | PasskeyFlowExport | `{"imported", "skipped", "renamed", "items": [{"id", "name", "added"}]}` |
| `POST /api/rpcflows/import` | RpcFlowExport, with passkey steps already relinked to `passkeyFlowId` (or left as `passkeyFlow`) | same as `/flows/import` |
| `POST /api/environments/import` | EnvironmentExport | same as `/flows/import` |

`imported` counts renamed items too. `items` has one entry per input item, in order: the id
and name of the stored row it now is, and `added: false` when it was skipped (or, for
Globals, when no variable was added).

```json
{
  "imported": 2,
  "skipped": 1,
  "renamed": 1,
  "items": [
    {"id": 3, "name": "Sign in", "added": false},
    {"id": 7, "name": "Sign in (2)", "added": true},
    {"id": 8, "name": "Sign up", "added": true}
  ]
}
```

`POST /api/history/import` (`{"target": T, "items": [...]}` → `{"imported": N}`) exists too;
the web UI uses it only to move browser history into a new database.
