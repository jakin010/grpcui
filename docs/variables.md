# Variables and environments

Write `{{name}}` in a request field, a header (at any metadata scope) or a flow step, and it
is replaced with the variable's value when the request is sent. The form, drafts and saved
requests keep the `{{name}}` as written.

## Globals and environments

Variables live in **environments**:

- **Globals** always exists and applies everywhere. It can't be deleted or renamed.
- Named environments, such as `dev`, `staging` or `prod`. Pick one with the **Environment**
  select in the top bar. A selected environment's variables replace Globals with the same
  name.

While an [RPC flow](rpc-flows.md) runs, the values it saved or generated replace both, for
that run only. The full order, lowest priority first, is:

**Globals < selected environment < values of the running flow**

Only enabled variables count. An enabled variable with an empty value is used and sends an
empty string.

Environments are kept in the database, or in the browser when there is no database. They are
not per target server. The **selected** environment is: with a database it is kept there per
server, so all pages of a server use the same one, and an [AI assistant](mcp.md) does too.
Without a database, it is remembered in the browser, per grpcui address.

## The Variables sheet

Open it with the braces button in the top bar, or *Manage variables…* in the Environment
select.

- There is a tab per environment, Globals first. The selected environment has a dot.
  **+ Environment** creates one; if no environment is selected yet, the new one is selected.
- Each tab other than Globals has **Use this environment** (or *Selected*), **Rename** and
  **Delete** (asks first; its variables are deleted too).
- Each variable row has an on/off switch (an off row is ignored), a name, a value, a
  **Secret** toggle (key icon) and a remove button. *Add variable* adds a row.
- Changes are saved about half a second after you stop typing, and when you switch tabs or
  close the sheet.
- A collapsible list, *Built-in values, made up each time they're used*, shows every
  `{{$…}}` value with a sample.
- **Export…** opens the export dialog with environments ticked.

### Variable names

- A name can't contain `{` or `}`, and can't be used twice in one environment. Rows with an
  empty name are dropped.
- A name with spaces can be saved but never matches, since `{{…}}` names can't contain
  whitespace. Use names like `accessToken` or `user_id`.
- Names are case-sensitive.

### Secrets

A secret variable's value is hidden (shown only while its field has focus) and is left out
of exports unless you include it (see [Import and export](import-export.md#metadata-and-secret-values)).
When a flow saves a new variable whose name contains `token`, `secret`, `password`, `key` or
`auth` (any case), it is marked secret automatically.

An [AI assistant](mcp.md) that is connected to grpcui can use a secret variable in a call, but
sees only its name.

Secret values are still sent, so they appear in [history](history-saved-drafts.md#history)
(which stores what was sent) and in the [grpcurl tab](web-form.md#the-grpcurl-tab).

## How substitution works

The syntax is `{{name}}`. Spaces inside the braces are allowed (`{{ token }}`); the name
itself can't contain whitespace or braces.

Substitution applies to the request body (string values, and object keys such as map keys)
and to header names and values at every metadata scope. Numbers and booleans in the JSON are
left alone.

- **Part of a string**: `"Bearer {{token}}"` replaces each `{{…}}` with its value.
- **A whole string**: when a string is exactly `"{{name}}"`, and the variable's value is a
  JSON object or array (it starts with `{` or `[` and parses), the parsed value replaces the
  string. This is how to fill a message, repeated or map field from one variable. Header
  values are always text. Any other
  value is sent as a string: a variable holding `5` sends `"5"`. That works for integer
  fields, since the proto JSON mapping accepts quoted numbers, but not for `bool` fields.
- **Undefined names** are sent exactly as written (`{{x}}`). On **Invoke** and **Send**, an
  error toast titled "N variables not defined" says they were sent as written; the call is
  still sent. Elsewhere the rules differ: in an RPC flow's generated values ("Generated value
  {{x}} uses {{y}}, which isn't defined.") or an input step's choice list, an undefined name
  stops the run with an error. The grpcurl tab and passkey flows keep the text without any
  warning.

The form's number, bool and enum inputs don't accept `{{…}}`. Use the JSON tab for those,
writing the placeholder as a quoted string.

Values are not substituted again: a variable whose value is `{{$uuid}}` sends that text.

## Built-in values

Built-in values start with `$` and are made up again **each time** they are used, so two
`{{$uuid}}` in one request get different values. They are used only when no variable has the
same name. Every value is a string.

| Name | Example | Notes |
|---|---|---|
| `{{$uuid}}` | `3f1c2a9e-7b4d-4c1a-9e2f-0a1b2c3d4e5f` | Random version-4 style UUID (not cryptographically random). |
| `{{$email}}` | `ada.lovelace.3f9a@example.com` | First and last name plus 4 hex digits. |
| `{{$username}}` | `ada_lovelace_3f9a` | |
| `{{$firstName}}` | `Grace` | |
| `{{$lastName}}` | `Hopper` | |
| `{{$fullName}}` | `Alan Turing` | |
| `{{$phone}}` | `+15551234567` | `+1555` and 7 digits. |
| `{{$password}}` | `Cedar-orbit-482!` | |
| `{{$randomInt}}` | `48213` | 1 to 1,000,000. |
| `{{$randomString}}` | `9f3a0c7e12bd` | 12 lowercase hex characters. |
| `{{$word}}` | `zephyr` | |
| `{{$timestamp}}` | `1794469800` | Unix seconds. |
| `{{$timestampMs}}` | `1794469800123` | Unix milliseconds. |
| `{{$isoTimestamp}}` | `2026-11-12T09:30:00Z` | UTC, no milliseconds. |
| `{{$date}}` | `2026-11-12` | UTC date, which may differ from your local date. |

The **Insert…** menus put a built-in at the cursor. They are in the JSON tab's toolbar, in a
flow's *Generated for each run* rows, and above an RPC flow step's request. To make a value
once and reuse it in several steps, use a flow's
[generated values](rpc-flows.md#generated-values).

The **Fake data** button is a separate feature that fills the form directly; it doesn't use
`{{…}}`.

## Where substitution happens

| Place | Substituted |
|---|---|
| Invoke (unary and streaming, including later Send) | Body and every header |
| Calls of an [AI assistant](mcp.md) | Body and headers; an undefined name is an error, and nothing is sent. In a flow it runs, it is sent as written |
| RPC flow and passkey flow steps | Body and headers (inherited and the step's own); undefined names are noted on RPC steps only. In passkey flows, and in passkey steps of an RPC flow, they are sent as written with no warning |
| Flow generated values, input labels and choice lists | Yes |
| The grpcurl tab | Headers always; the body only when at least one variable is defined (otherwise built-ins such as `{{$uuid}}` stay as placeholders). Built-in values are made up separately, so they won't match what Invoke sends |
| History | Stores the substituted values |
| The form, drafts, saved requests, exports | No, `{{name}}` is kept |
