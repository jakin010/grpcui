# grpcui documentation

These guides describe the web UI and the command-line tool as they work in this fork.
Start with the [top-level README](../README.md) for installation and a short overview.

| Guide | What it covers |
|---|---|
| [Using the web form](web-form.md) | Page layout, the method tree and search, the request form, the JSON and grpcurl tabs, Fake data, timeout, invoking, responses, streaming, Reload schema, theme and keyboard shortcuts |
| [Request metadata](metadata.md) | Metadata scopes (global, package, service, method, request), how they merge, and the `-H`, `-rpc-header`, `-preserve-header` and `-default-header` flags |
| [History, saved requests and drafts](history-saved-drafts.md) | What is kept, where (database or browser), limits, and the `-examples` flag |
| [Variables and environments](variables.md) | `{{name}}` substitution, Globals and environments, secrets, and the built-in `{{$…}}` values |
| [Passkey flows](passkeys.md) | Testing a server's WebAuthn (passkey) RPCs with grpcui's virtual authenticator or the device's passkeys |
| [RPC flows](rpc-flows.md) | Multi-step flows: generated values, extracts, branches, input steps, passkey steps, the full flow JSON reference and a worked example |
| [AI assistants (MCP)](mcp.md) | Letting an AI assistant call methods with `-mcp`: approving calls, what it can see, limits, and what this doesn't protect against |
| [Import and export](import-export.md) | The export file formats, what is and isn't exported, and how importing handles duplicates, renames, Globals and passkey-flow links |
| [Storage API](storage-api.md) | The `/api` JSON endpoints served when a database is in use |
| [Command-line reference](command-line.md) | Every `grpcui` flag, the database location, Docker, and the demo test server |

## Where things are kept

grpcui keeps your work in a SQLite database when one is in use (by default, when the web
UI is bound to a loopback address), and in the browser's local storage otherwise. The
table below summarises it; the individual guides have the details.

| Data | With a database | Without a database |
|---|---|---|
| History | Database, per target | Browser, per target |
| Saved requests | Database | Browser |
| Drafts | Database, per target | Browser, per target |
| Variables and environments | Database | Browser |
| RPC flows | Database | Browser |
| Passkey flows and passkeys | Database | Not available |
| Metadata scopes (global, package, service, method) | Database, per server | Browser, per target |
| Selected environment | Database, per server | Browser |
| What an assistant may call ([MCP](mcp.md)) | Database, per server | Not available |
| Last method, theme, tree and sidebar state | Browser only | Browser only |
| Each method's last response | Memory only (lost on reload) | Memory only |
| Timeout | Not kept | Not kept |

"Per server" is per target, and also per `-authority` and `-unix` when those are used.

Browser storage belongs to one origin, which includes the port. Without a fixed `-port`,
grpcui picks a new port each run, so anything kept in the browser starts empty on the
next run. Use `-port` if you work without a database.
