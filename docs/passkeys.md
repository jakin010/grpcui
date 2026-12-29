# Passkey flows

grpcui can test a server's passkey (WebAuthn) RPCs. A passkey ceremony is usually two calls:
a **begin** RPC returns a challenge, and a **finish** RPC takes what the passkey returned. A
*passkey flow* says how the begin response becomes the options a passkey needs, and how the
passkey's result becomes the finish request.

## Requirements

Passkey flows and passkeys need grpcui's database (see [`-db`](command-line.md#database)).
The key button in the top bar appears only when the page has a database. Without one, opening
passkeys shows "Passkey flows need grpcui's database" ("Start grpcui with -db, or on a
loopback address."), and importing passkey flows skips them.

Library users get this by mounting a store with `standalone.WithStorage`.

## Two kinds of passkey

Each flow chooses its authenticator in the editor's *Passkey* select.

### grpcui's passkey (virtual, the default)

A built-in virtual authenticator makes and uses the passkey.

- It works for **any** relying party ID and origin, so you can test staging or
  production-like servers. The origin is the one you set on the flow.
- Private keys are kept in grpcui's database (the API never returns them). Treat them as
  test credentials.
- It supports **ES256 only**. A server whose `pubKeyCredParams` doesn't include `-7` fails.
- Attestation is `none` with an all-zero AAGUID. The user-present and user-verified flags are
  set. `user.id` must be at most 64 bytes, and `user.name` is required.
- If `excludeCredentials` lists a passkey grpcui already holds (confirmed) for that relying
  party, creation fails.
- The sign count goes up by one each time it signs.
- The credential has exactly the shape of `PublicKeyCredential.toJSON()`, with binary values
  in base64url, so it can be sent as is to servers built on WebAuthn libraries.

### This device's passkey (Touch ID, a security key)

The browser makes or uses the passkey.

- The origin is always the page's own origin; the flow's Origin field is hidden.
- Browsers refuse passkeys on an IP address. grpcui prints and opens
  `http://127.0.0.1:PORT` by default, so open `http://localhost:PORT` instead.
- The relying party ID must be the page's host or a parent domain of it. In practice that
  means a server whose RP ID is `localhost`.
- The private key stays on the device; grpcui only records the passkey. When signing in, the
  browser picks the credential.
- Dismissing the browser prompt gives the error code `CANCELLED`.

## Flow kinds

| Kind | UI label | Begin returns | Finish takes |
|---|---|---|---|
| `register` | Create passkey | creation options | the new credential (attestation) |
| `login` | Sign in | request options | the signed assertion |

## Making a flow from a response

When a **unary** call succeeds, returns exactly one message, and that message looks like
passkey options (a field whose name contains "challenge", or a JSON string containing
`"challenge":`), the response panel shows **"This response has a passkey challenge."** with:

- **Run "<flow>"** for up to two existing flows whose begin method is this method;
- **Make a passkey flow**.

*Make a passkey flow* opens the editor with:

- a name such as "Create passkey · Registration" or "Sign in · Login";
- the kind guessed from the method name (`regist`, `enrol`, `signup`, `create`, `attest`
  mean register; `login`, `signin`, `logon`, `auth`, `assert` mean sign-in) or, failing
  that, from the response's fields;
- grpcui's passkey with origin `https://localhost`;
- this method and its request as the begin step;
- a finish method guessed from the begin method's name: the `Begin`/`Start`/`Init`/`Request`/…
  prefix is replaced by `Finish`/`Complete`/`Verify`/`Confirm`/…, then a looser match, then
  any method containing "finish". **Check this guess**: a server can name its two methods
  in a way grpcui doesn't recognise;
- mappings guessed from field names.

The **New flow** button on the Passkeys sheet starts from the method open in the form.

## The flow editor

The editor has three sections.

### 1. Begin

The begin method and its request body. The body and headers can use `{{variables}}`.

### 2. Passkey options

How the begin response becomes WebAuthn options. A live preview shows *Options the passkey
will get, from the last begin response*; **Call Begin for a preview** calls begin to get one.

Each option can come from:

- a **begin response field** (proto field names; nested fields as dotted paths, such as
  `prompt.public_key`);
- a **fixed value**;
- nothing, to use the default.

**Whole options (JSON)** (`$whole`) is for servers that send all the options as one field: a
non-repeated `string` (holding JSON) or `google.protobuf.Struct`. A `{"publicKey": {...}}`
wrapper is unwrapped. Fields mapped below it override it.

| Kind | Options |
|---|---|
| register | `challenge`*, `rp.id`, `rp.name`, `user.id`*, `user.name`*, `user.displayName`, `excludeCredentials` |
| login | `challenge`*, `rpId`, `allowCredentials` |

\* required, unless they come from the whole options.

Binary options (`challenge`, `user.id`, credential lists) have an encoding: **Auto** (a proto
`bytes` field is base64; a string that looks like base64 is read as base64, otherwise its
UTF-8 text is used), **Base64**, **Text** or **Hex**. Credential lists accept a JSON array
string, an array or one value, of ids or `{id}` objects.

Defaults grpcui fills in when an option isn't mapped:

| Option | Default |
|---|---|
| `rp.id` / `rpId` | The origin's host |
| `rp.name` | `rp.id` |
| `user.displayName` | `user.name` |
| `pubKeyCredParams` | ES256 (-7) and RS256 (-257) |
| `authenticatorSelection` | `{residentKey: "required", userVerification: "preferred"}` |
| `attestation` | `none` |
| `userVerification` (login) | `preferred` |

### 3. Finish

The finish method, a request body (JSON), and which finish fields to fill. Mapped fields
replace values in the body. Each field can come from:

- a **passkey result part**: `id` (credential ID), `response.clientDataJSON`,
  `response.attestationObject`, `response.authenticatorData`, `response.transports`,
  `response.publicKey`, `response.publicKeyAlgorithm` (register); `id`,
  `response.clientDataJSON`, `response.authenticatorData`, `response.signature`,
  `response.userHandle` (login);
- **whole credential (JSON)** (`$json`): the whole `PublicKeyCredential.toJSON()` as one JSON
  string, for servers that take the credential as one field;
- a **begin response field**, such as `session_id`, carried over. Finish
  fields named like a begin response field are mapped this way automatically;
- a **fixed value**.

Binary parts going into a proto `bytes` field are converted from base64url to standard
base64. One value going into a repeated field is wrapped in a list.

### Origin

For grpcui's passkey, **Origin** (default `https://localhost`) is written into
`clientDataJSON`; the server must accept it. `rp.id` and `rpId` default to its host. It must
look like `https://example.com` (scheme and host, no path).

A new flow is saved with **Save and run**; an existing one with **Save**.

## Running a flow

**Run** shows the steps:

1. **Begin**: calls the begin RPC.
2. **Create passkey** or **Sign the challenge**.
3. **Finish**: calls the finish RPC.
4. **Keep passkey** (register only).

Each step can expand to show its JSON: the response, the options sent to the passkey, the
credential and the request.

- Begin and finish send the method's inherited metadata plus the flow's own headers, with
  `{{variables}}` replaced, and are added to history. Only the first response message is used.
- A **new** passkey is *pending* until finish succeeds; then it is confirmed and the step says
  "Saved NAME for RP". If finish fails, the pending passkey is removed.
- To **sign in**, grpcui uses its confirmed passkeys for the same relying party that are in
  `allowCredentials`, or any of them when that list is empty (discoverable sign-in), most
  recently used first. With several candidates it asks *Which passkey should sign in?*;
  closing that dialog gives `CANCELLED`.
- The result says *Passkey created*, *Signed in* or *The flow stopped* with the error, and has
  **Run again** and **Edit flow**.

Inside an [RPC flow](rpc-flows.md#passkey-steps), a passkey step runs the whole passkey flow.

An [AI assistant](mcp.md#running-flows) can run flows that use grpcui's passkey, with your OK.

## The Passkeys sheet

The key button opens the Passkeys sheet.

- **Flows**: each with its kind, `begin → finish · origin` (or "device passkey"), and **Run**,
  **Edit** and **Delete**. Deleting a flow keeps the passkeys it made.
- **Passkeys**, grouped by relying party: user name, a *grpcui* or *device* badge, *pending*
  when the server hasn't accepted it yet, the credential ID (with a copy button), the sign
  count (grpcui's passkeys) and when it was used or made.
  - Deleting one of grpcui's passkeys forgets its private key. The server still lists it.
    This can't be undone.
  - Deleting a device passkey only forgets grpcui's record of it.
- Footer: **Import**, **Export…** (with passkey flows ticked) and **New flow**.

Passkeys and private keys are never exported. Only flows are. See
[Import and export](import-export.md#passkeyflowexport).

## Stored flow format

```json
{
  "name": "Sign in · Login",
  "kind": "login",
  "flow": {
    "authenticator": "virtual",
    "origin": "https://localhost",
    "begin": {
      "service": "passkeydemo.PasskeyDemo",
      "method": "BeginLogin",
      "request": {"data": {"userName": "{{user}}"}, "metadata": [{"name": "x-tenant", "value": "acme"}]}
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
```

| Field | Notes |
|---|---|
| `authenticator` | `"virtual"` (grpcui's passkey) or `"device"`. |
| `origin` | Virtual flows only. |
| `begin`, `finish` | `{service, method, request: {data, metadata?}}`. |
| `map` | Option key (see above, or `$whole`) → source. |
| `result` | Finish request field path (JSON names, like the form) → source. |

Sources:

| Source | Shape |
|---|---|
| Begin response field | `{"from": "response", "path": "a.b", "enc": "auto"\|"base64"\|"text"\|"hex"}` (`enc` only for binary options) |
| Fixed value | `{"from": "value", "value": "..."}` |
| Passkey result part | `{"from": "credential", "key": "id"\|"response.clientDataJSON"\|…\|"$json"}` (in `result` only) |

The store checks only the name, that `kind` is `register` or `login`, and that `flow` is an
object.

## Demo services

The test server in `testing/cmd/testsvr` has passkey demo services. Run it and point grpcui at
it:

```shell
go run ./testing/cmd/testsvr -port 9019
grpcui -plaintext 127.0.0.1:9019
```

Its flags `-passkey-rp-id` (default `localhost`) and `-passkey-origins` (default
`https://localhost,http://localhost:*`, where `host:*` allows any port) set the relying party
and accepted origins. With the defaults, both a grpcui-passkey flow (origin
`https://localhost`) and a device flow at `http://localhost:PORT` work. To try another relying
party, for example `-passkey-rp-id example.com -passkey-origins https://example.com`, set the
flow's origin to `https://example.com`.

- `passkeydemo.PasskeyDemo` sends each value as its own field: `BeginRegistration` returns
  `challenge`, `rp_id`, `rp_name`, `user_id`, `user_name`, `display_name`,
  `existing_credential_ids` and `session_id`;
  `FinishRegistration` takes `session_id`, `credential_id`, `client_data_json`,
  `attestation_object` and `transports`. `BeginLogin` (empty `user_name` for discoverable
  sign-in) and `FinishLogin` work the same way.
- `passkeydemo.PasskeyDemoJSON` sends the whole options as a JSON string (`options`) and takes
  the whole credential as one (`credential`), to try **whole options** and **whole
  credential**.
- `librarydemo.Library` is a lending library where readers use a passkey to get a pass. It
  sends the whole options as a `google.protobuf.Struct`, and is used in the
  [RPC flows example](rpc-flows.md#worked-example-the-demo-library).

Users, readers and passkeys are kept in memory until the server stops.
