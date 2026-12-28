# Storage API

When grpcui uses a database, the web UI keeps its data through a small JSON API served under
`/api/` (below `-base-path`). The authoritative reference is the
[`storage` package documentation](../storage/doc.go); this page summarises it.

## Access and security

- Requests other than `GET` and `HEAD` need a CSRF token: the header `x-grpcui-csrf-token`
  must equal the cookie `_grpcui_csrf_token`, which the page sets. Otherwise the answer is
  401 "incorrect CSRF token".
- **`GET` requests have no CSRF check and no authentication**, and return everything stored,
  including request headers, history with resolved secrets, and variable values. Anyone who
  can reach the web UI can read them. That is why grpcui only uses a database on a loopback
  `-bind` unless you pass `-db` explicitly.
- Bodies are limited to 16 MiB (413 above that).
- Errors have a non-2xx status and a short plain-text message. Unknown paths get 404 and
  unsupported methods 405.

## History

Per target (the address of the gRPC server). Newest first by `startTime`; the 100 newest
entries per target are kept, and as many made by an [AI assistant](mcp.md), which have
`"source": "assistant"` (a `source` sent to the API is dropped). An entry must have non-empty `service` and `method` strings and
a `startTime` string (normally RFC 3339). The store adds `id` when returning entries.

| Request | Body | Result |
|---|---|---|
| `GET /history?target=T` | | `{"items": [...]}` |
| `POST /history` | `{"target": T, "item": {...}}` | `{"id": N}` |
| `POST /history/import` | `{"target": T, "items": [...]}` | `{"imported": N}` |
| `DELETE /history/{id}` | | removes one entry |
| `DELETE /history?target=T` | | removes every entry of the target |

History import does not skip duplicates; importing a file twice adds its entries twice.
`imported` is the number of items sent; after the import only the 100 newest entries of the
target (by `startTime`) are kept, so some of them may be dropped straight away. Entries are
added in `startTime` order.

## Saved requests

Not per target. Same shape as an `-examples` entry plus `id`, `createdAt` and `updatedAt`:

```json
{"id": 1, "name": "...", "description": "...",
 "service": "pkg.Service", "method": "Method",
 "request": {"timeout_secs": 5, "metadata": [{"name": "...", "value": "..."}], "data": {}},
 "createdAt": "...", "updatedAt": "..."}
```

| Request | Body | Result |
|---|---|---|
| `GET /saved` | | `{"items": [...]}`, by service, method and name |
| `POST /saved` | a saved request | the stored saved request |
| `PUT /saved/{id}` | a saved request | the updated saved request |
| `DELETE /saved/{id}` | | |
| `POST /saved/import` | `{"items": [...]}` or an array | `{"imported", "skipped", "renamed"}` |

`POST` and `PUT` ignore `id`, `createdAt` and `updatedAt` in the body. Names are not forced
to be unique by the API (the web UI does that).

## Passkeys

| Request | Body | Result |
|---|---|---|
| `GET /passkeys` | | `{"items": [...]}`, by rpId and userName |
| `POST /passkeys/create` | `{"options": {...}, "origin": O}` | `{"passkey": {...}, "credential": {...}}` |
| `POST /passkeys/sign` | `{"options": {...}, "origin": O, "id": N}` | `{"passkey": {...}, "credential": {...}}` |
| `POST /passkeys` | a device passkey `{"rpId", "origin", "credentialId", ...}` | the passkey (409 if already recorded) |
| `POST /passkeys/{id}/confirm` | | the passkey, now confirmed |
| `DELETE /passkeys/{id}` | | |

`options` is `PublicKeyCredentialCreationOptionsJSON` (create) or
`PublicKeyCredentialRequestOptionsJSON` (sign); `credential` is what
`PublicKeyCredential.toJSON()` returns. Binary values are base64url. Sign with `id` 0 uses
the most recently used passkey the options allow. Options the authenticator can't use get
422 with the reason. Private keys are never returned. New passkeys are pending until
confirmed; only confirmed virtual passkeys sign.

## Passkey flows

| Request | Body | Result |
|---|---|---|
| `GET /flows` | | `{"items": [...]}`, by name |
| `POST /flows` | `{"name", "kind": "register"\|"login", "flow": {...}}` | the stored flow |
| `PUT /flows/{id}` | the same | the updated flow |
| `DELETE /flows/{id}` | | |
| `POST /flows/import` | `{"items": [...]}` or an array | an [import result](#import-results) |

The store keeps `flow` as an opaque JSON object.

## Drafts

Per target and method; the 500 most recently changed drafts per target are kept.

| Request | Body | Result |
|---|---|---|
| `GET /drafts?target=T` | | `{"items": [{"service", "method", "draft", "updatedAt"}]}` |
| `PUT /drafts` | `{"target": T, "service": S, "method": M, "draft": {...}}` | 204 |
| `DELETE /drafts?target=T&service=S&method=M` | | |

## Environments

```json
{"id": 1, "name": "dev", "global": false,
 "vars": [{"name": "token", "value": "...", "enabled": true, "secret": true}],
 "createdAt": "...", "updatedAt": "..."}
```

There is always one global environment named "Globals"; it can be updated (keeping its name)
but not deleted. Other names are unique (409 on a clash).

| Request | Body | Result |
|---|---|---|
| `GET /environments` | | `{"items": [...]}`, Globals first |
| `POST /environments` | `{"name", "vars": [...]}` | the stored environment |
| `PUT /environments/{id}` | the same | the updated environment |
| `DELETE /environments/{id}` | | |
| `POST /environments/import` | `{"items": [...]}` or an array | an [import result](#import-results) |

Importing an item with `"global": true` adds its variables to Globals, except names already
defined there.

## Settings

The headers of each [metadata scope](metadata.md) and the selected environment (0 for none).
Here `target` is the server: the address, together with `-authority` and `-unix` when those
are used (`serverID` in the page). A scope is `global`, or `pkg:`, `svc:` or `mtd:` and a full
name.

```json
{"scopes": {"global": [{"name": "authorization", "value": "Bearer {{token}}", "enabled": true}],
            "svc:pkg.Service": []},
 "environmentId": 3}
```

| Request | Body | Result |
|---|---|---|
| `GET /settings?target=T` | | the settings |
| `PUT /settings/scope` | `{"target": T, "scope": "global", "headers": [...]}` | 204; replaces the whole scope |
| `PUT /settings/environment` | `{"target": T, "environmentId": 3}` | 204 |
| `POST /settings/import` | `{"target": T, "scopes": {...}, "environmentId": 3}` | `{"imported": [...], "skipped": [...], "settings": {...}}` |

An import only adds scopes that were never stored. `skipped` names those whose headers differ
from the stored ones. It selects the environment only if none was ever selected.

What an assistant may call is also kept in the database, but not available through this API.

## RPC flows

| Request | Body | Result |
|---|---|---|
| `GET /rpcflows` | | `{"items": [...]}`, by name |
| `POST /rpcflows` | `{"name", "flow": {"steps": [...]}}` | the stored flow |
| `PUT /rpcflows/{id}` | the same | the updated flow |
| `DELETE /rpcflows/{id}` | | |
| `POST /rpcflows/import` | `{"items": [...]}` or an array | an [import result](#import-results) |

The flow format and the checks made on it are in the
[flow JSON reference](rpc-flows.md#flow-json-reference).

## Import results

```json
{"imported": N, "skipped": M, "renamed": R,
 "items": [{"id": 1, "name": "...", "added": true}]}
```

An item stored with the same name (or a numbered name an import gave it) and the same content
is skipped; a name clash with different content gets `"<name> (2)"` and so on; nothing is
imported if any item is invalid. `items` lists, for each input item in order, the stored row
it now is. See [Import and export](import-export.md#duplicates-skip-or-rename) for details.

## Using the store from Go

```go
store, err := storage.Open("/path/to/grpcui.db")
if err != nil {
    return err
}
defer store.Close()

h := standalone.Handler(ch, target, methods, files,
    standalone.WithStorage(store.Handler()))
```

`standalone.WithStorage` mounts the API under `/api/` with the CSRF check. When using the
`grpcui` package directly instead, mount `store.Handler()` yourself with `http.StripPrefix`,
wrap it in your own CSRF protection, and set `WebFormOptions.StorageURI`.

`storage.Open` creates the folder (0700) and the file (0600), tightens a database, `-wal` or
`-shm` file that others can read, uses SQLite's WAL journal so several grpcui processes can
share one file, and migrates the schema. A database made by a newer grpcui can't be opened by
an older one.
