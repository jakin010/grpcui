// Package storage keeps the gRPC web UI's request history, saved requests,
// drafts, variables, passkeys, passkey flows and RPC flows in a SQLite database, and serves them to the web form over a small JSON API.
//
// Open the database with Open and mount the handler returned by
// Store.Handler. The handler's paths are relative, so mount it under a prefix
// with http.StripPrefix:
//
//	store, err := storage.Open("/path/to/grpcui.db")
//	if err != nil {
//		return err
//	}
//	defer store.Close()
//	mux.Handle("/api/", http.StripPrefix("/api", store.Handler()))
//
// Then tell the web form where the API is, with the StorageURI field of
// grpcui.WebFormOptions (the standalone package does all of this for you when
// given standalone.WithStorage(store.Handler())). The handler does no CSRF checks
// of its own: wrap it with one, as the standalone package does.
//
// Several processes can share one database file: the store uses SQLite's WAL
// journal and waits for locks held by other connections.
//
// # History
//
// The history is the list of RPCs sent from the web form, kept per target
// (the address of the gRPC server the UI sends RPCs to). An entry is a JSON
// object made by the web form, stored as is; it must have non-empty "service"
// and "method" strings and a "startTime" string, normally an RFC 3339 time.
// The store adds an "id" number when returning it.
//
// Entries are ordered by "startTime", newest first, whatever order they were
// added in; entries with the same start time are listed newest added first.
// The store keeps the 100 newest entries of each target, by that order, and
// as many made by an AI assistant (see the mcpserver package), which have
// "source":"assistant". A "source" sent to the API is dropped. An
// entry whose "startTime" is not an RFC 3339 time is sorted as if it started
// when it was added.
//
//	GET    /history?target=T   {"items":[...]}, newest first
//	POST   /history            {"target":T,"item":{...}} -> {"id":N}
//	POST   /history/import     {"target":T,"items":[...]} -> {"imported":N}
//	DELETE /history/{id}       removes one entry
//	DELETE /history?target=T   removes every entry of target T
//
// Imported entries are added (and get ids) in the order of their "startTime"
// values.
//
// # Saved requests
//
// A saved request is a named request body for one gRPC method, meant to be
// exported and shared. It has the same form as an entry of grpcui's -examples
// file, plus "id", "createdAt" and "updatedAt" (RFC 3339 times):
//
//	{"id":1, "name":"...", "description":"...",
//	 "service":"pkg.Service", "method":"Method",
//	 "request":{"timeout_secs":5, "metadata":[{"name":"...","value":"..."}],
//	            "data":{...}},
//	 "createdAt":"...", "updatedAt":"..."}
//
// The name, service and method must not be blank, and request.data must be
// present and not null. The other request fields may be omitted.
//
//	GET    /saved              {"items":[...]}, by service, method and name
//	POST   /saved              a saved request -> the stored saved request
//	PUT    /saved/{id}         a saved request -> the updated saved request
//	DELETE /saved/{id}         removes one saved request
//	POST   /saved/import       {"items":[...]} -> {"imported":N,"skipped":M,"renamed":R}
//
// POST and PUT ignore any "id", "createdAt" and "updatedAt" in the body.
// An import skips items that are already stored, or that appear earlier in
// the same import, with the same service, method, name and request (also
// when stored under a name the import gave it, see below). An item with the
// same service, method and name as a stored or earlier item but a different
// request is imported under the first free name of the form "<name> (2)",
// "<name> (3)" and so on; "imported" counts these items too, and "renamed"
// says how many there were. An import imports nothing if any item is invalid. The import body may also be a bare
// JSON array of items, such as the contents of an -examples file.
//
// # Passkeys
//
// Passkeys are made and used by passkey flows in the web form. A "virtual"
// passkey is made by grpcui's own authenticator, which keeps its private key
// in this database (the API never returns it) and can sign for any relying
// party ID. A "device" passkey lives on a real authenticator such as Touch ID
// or a security key; the database only records it. A passkey is "pending"
// until the server accepts it, then "confirmed". Only confirmed virtual
// passkeys sign. Binary values are base64url.
//
//	GET    /passkeys               {"items":[...]}, by rpId and userName
//	POST   /passkeys/create        {"options":{...},"origin":O} -> {"passkey":{...},"credential":{...}}
//	POST   /passkeys/sign          {"options":{...},"origin":O,"id":N} -> {"passkey":{...},"credential":{...}}
//	POST   /passkeys               a device passkey {"rpId","origin","credentialId",...} -> the passkey
//	POST   /passkeys/{id}/confirm  marks it accepted -> the passkey
//	DELETE /passkeys/{id}          removes one passkey
//
// The options are PublicKeyCredentialCreationOptionsJSON for create and
// PublicKeyCredentialRequestOptionsJSON for sign, and the credential is what
// PublicKeyCredential.toJSON() returns, so it can be sent as is to servers
// built on WebAuthn libraries. The origin is the one written into the
// client data, such as "https://example.com"; when the options have no
// relying party ID, it is the origin's host. Sign uses the passkey with the
// given id, or (when id is 0) the most recently used one the options allow,
// and increases its sign count. Options the authenticator can't use, such as
// a challenge that isn't base64, get status 422 with a message saying why.
//
// # Passkey flows
//
// A flow names the RPCs that begin and finish a passkey ceremony and how
// their fields map to and from the passkey. The web form defines and runs
// flows; the store keeps "flow" as an opaque JSON object.
//
//	GET    /flows                  {"items":[...]}, by name
//	POST   /flows                  {"name":"...","kind":"register"|"login","flow":{...}} -> the stored flow
//	PUT    /flows/{id}             the same -> the updated flow
//	DELETE /flows/{id}             removes one flow
//	POST   /flows/import           {"items":[...]} -> an import result (see below)
//
// Passkeys themselves are never exported or imported, only flows.
//
// # Drafts
//
// A draft is the unsent state of one method's request form, kept per target
// so that typed values survive switching methods and restarting grpcui.
// The web form defines "draft"; the store keeps it as an opaque JSON object.
// The store keeps the 500 most recently changed drafts of each target.
//
//	GET    /drafts?target=T        {"items":[{"service","method","draft":{...},"updatedAt"}]}
//	PUT    /drafts                 {"target":T,"service":S,"method":M,"draft":{...}} -> 204
//	DELETE /drafts?target=T&service=S&method=M   removes one draft
//
// # Environments
//
// An environment is a named list of variables, which the web form
// substitutes for "{{name}}" in requests and metadata:
//
//	{"id":1, "name":"dev", "global":false,
//	 "vars":[{"name":"token","value":"...","enabled":true,"secret":true}],
//	 "createdAt":"...", "updatedAt":"..."}
//
// There is always one global environment, named "Globals", which can be
// updated (keeping its name) but not deleted. Other names are unique;
// adding or renaming to a taken name gets 409.
//
//	GET    /environments           {"items":[...]}, the globals first
//	POST   /environments           {"name":"...","vars":[...]} -> the stored environment
//	PUT    /environments/{id}      the same -> the updated environment
//	DELETE /environments/{id}      removes one environment
//	POST   /environments/import    {"items":[...]} -> an import result
//
// Importing an item with "global":true adds its variables to the globals,
// except those already defined there.
//
// # Settings
//
// The settings are the request headers of each scope and the selected
// environment (0 for none), kept per target. Here the target is the server
// id (see standalone.WithServerID): the address, unless the same address can
// lead to several servers. A scope is "global", or "pkg:", "svc:" or "mtd:"
// and a full name:
//
//	{"scopes":{"global":[{"name":"authorization","value":"Bearer {{token}}","enabled":true}],
//	           "svc:pkg.Service":[]},
//	 "environmentId":3}
//
//	GET    /settings?target=T      the settings
//	PUT    /settings/scope         {"target":T,"scope":"global","headers":[...]} -> 204
//	PUT    /settings/environment   {"target":T,"environmentId":3} -> 204
//	POST   /settings/import        {"target":T,"scopes":{...},"environmentId":3}
//	                               -> {"imported":[...],"skipped":[...],"settings":{...}}
//
// A PUT replaces the whole scope. An import only adds scopes that were never
// stored, not even as an empty list, and names in "skipped" those whose
// headers differ from the stored ones. It selects the environment only if
// none was ever selected (or deselected) for the target.
//
// What an assistant may call without asking is also kept in the database,
// but this API doesn't give access to it.
//
// # RPC flows
//
// An RPC flow is a list of steps, each calling an RPC, running a passkey
// flow or asking the user for a value, whose results can be saved into
// variables for later steps. The web form defines and runs flows (see
// docs/rpc-flows.md); the store checks the outline below and keeps "flow"
// as an opaque JSON object, so other fields are kept as they are:
//
//	{
//	  "generate": [{"var", "value", "saveTo"}],  // made up at the start of a run
//	  "offerOnUnauthenticated": true,            // offered to refresh a token
//	  "steps": [{
//	    "id": "...",                 // unique in the flow; branches name it
//	    "name": "...",
//	    "type": "rpc" | "passkey" | "input",
//	    // rpc:     "service", "method", "request": {"data", "metadata", "timeout_secs"}
//	    // passkey: "passkeyFlowId", or "passkeyFlow" (its name, in exported files)
//	    // input:   "var", "label", "secret", "saveTo",
//	    //          "choices": {"from", "path", "labelPath", "valuePath"}
//	    "extract": [{"var", "from": "response"|"header"|"trailer", "path",
//	                 "saveTo": "flow"|"env"|"global", "header", "prefix"}],
//	    "branches": [{"when": {"field": "path"} | {"code": "ALREADY_EXISTS"} | {"error": true},
//	                  "then": {"goto": "<step id>"} | {"end": "success"|"outcome"|"fail",
//	                                                   "label", "detailPath"}}],
//	    "onError": "continue"
//	  }]
//	}
//
// The store rejects a flow whose steps have an unknown type, an rpc step
// without service and method, a passkey step without passkeyFlowId or
// passkeyFlow, an input step without a var (or with choices without from),
// duplicate step ids, a branch whose when has not exactly one of field,
// code and error, or whose then has neither or both of goto and end, a goto
// to an unknown step id, an extract without var, and unknown "from" or
// "saveTo" values. A generated value needs a var (no spaces or braces, not
// generated twice) and a value (a template such as
// "qa+{{$timestamp}}@example.com").
//
//	GET    /rpcflows               {"items":[...]}, by name
//	POST   /rpcflows               {"name":"...","flow":{"steps":[...]}} -> the stored flow
//	PUT    /rpcflows/{id}          the same -> the updated flow
//	DELETE /rpcflows/{id}          removes one flow
//	POST   /rpcflows/import        {"items":[...]} -> an import result
//
// # Importing flows and environments
//
// These imports work like the saved requests import: an item already stored
// with the same name (or a numbered name an import gave it) and content is
// skipped, a name clash gets a numbered name, and nothing is imported if any
// item is invalid. The result also says, for each item in order, which
// stored row it now is, so references to it can be relinked:
//
//	{"imported":N, "skipped":M, "renamed":R,
//	 "items":[{"id":1,"name":"...","added":true}, ...]}
//
// # Errors
//
// Errors have a non-2xx status and a short plain-text message. Unknown paths
// get 404 and unsupported methods 405. Request bodies are limited to 16 MiB.
package storage
