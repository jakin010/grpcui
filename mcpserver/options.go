// Package mcpserver lets AI assistants call gRPC methods through grpcui, with
// the Model Context Protocol (MCP). The user allows calls in the web UI, or all
// of them in advance with Options.AllowAll.
//
// Three rules keep this safe. A call is prepared once: what the user is shown
// is what is sent. The code of the MCP tools can only ask for permission;
// granting it is part of the handler for the web UI. And results are redacted
// right after a call, before anything else gets them.
package mcpserver

import (
	"context"
	"encoding/json"
	"time"

	"github.com/fullstorydev/grpcui/internal/webauthn"
	"github.com/fullstorydev/grpcui/storage"
)

// Options configure a Server.
type Options struct {
	// BearerToken is what MCP clients must send. Without one, /mcp only
	// answers connections that arrive on a loopback address and ask for a
	// loopback host. That can't recognize a reverse proxy on the same
	// machine, so set a token behind one.
	//
	// The token only protects /mcp. Whoever can open the web UI can allow
	// calls.
	BearerToken string
	// ApprovalTimeout is how long a call waits for the user. The default is
	// two minutes.
	ApprovalTimeout time.Duration
	// AllowAll sends every call right away, without asking the user, and lets
	// the assistant see the values in the answers. The user can still pause
	// the assistant. Secrets stay hidden.
	AllowAll bool
	// FilesDir is a folder whose files the assistant may use in flows that
	// upload one, without asking the user about each. The user is asked about
	// all others. With AllowAll nobody is asked, so then it can only use those.
	FilesDir string
	// MaxCallTime limits how long calls may take, if it isn't zero.
	MaxCallTime time.Duration
	// SecretHeaders are more "name: value" headers that hold credentials,
	// such as those used for server reflection. Results never show them.
	SecretHeaders []string
	// PageURL returns the address of the web UI, for messages. It may be nil.
	PageURL func() string
	// Version is reported to MCP clients.
	Version string
}

const defaultApprovalTimeout = 2 * time.Minute

// reader is the part of the store that tools use. It can't grant anything.
type reader interface {
	CallContext(ctx context.Context, serverID string) (*storage.CallContext, error)
	CallContextIn(ctx context.Context, serverID string, environmentID int64) (*storage.CallContext, error)
	History(ctx context.Context, target string, q storage.HistoryQuery) ([]json.RawMessage, error)
	Permissions(ctx context.Context, target string) ([]storage.Permission, error)
}

// permissionStore is the part of the store that changes permissions.
type permissionStore interface {
	Allow(ctx context.Context, p storage.Permission) (storage.Permission, error)
	SetShowValues(ctx context.Context, target string, id int64, show bool) (bool, error)
	RemovePermission(ctx context.Context, target string, id int64) (bool, error)
}

// recorder is the part of the store that keeps calls.
type recorder interface {
	AddAssistantCall(ctx context.Context, target string, item json.RawMessage) (int64, error)
}

// library is the part of the store with flows, saved requests, passkeys and
// the assistant's own environments.
type library interface {
	Flows(ctx context.Context) ([]storage.PasskeyFlow, []storage.RPCFlow, error)
	ImportFlows(ctx context.Context, in storage.FlowImport, dryRun bool, expect []storage.ImportedFlow) ([]storage.ImportedFlow, error)
	SavedRequests(ctx context.Context) ([]storage.SavedRequest, error)
	SaveRequest(ctx context.Context, raw json.RawMessage, dryRun bool) (stored, status string, err error)

	Passkeys(ctx context.Context) ([]storage.Passkey, error)
	CreatePasskey(ctx context.Context, opts webauthn.CreationOptions, origin string) (storage.Passkey, json.RawMessage, error)
	SignWithPasskey(ctx context.Context, opts webauthn.RequestOptions, origin string, id int64) (storage.Passkey, json.RawMessage, error)
	ConfirmPasskey(ctx context.Context, id int64) (bool, error)
	DiscardPasskey(ctx context.Context, id int64) error

	AssistantEnvironment(ctx context.Context, name string, create bool) (env storage.Environment, created bool, err error)
	CheckAssistantEnvironment(ctx context.Context, id int64) error
	RemoveUnusedEnvironment(ctx context.Context, id int64) error
	SetAssistantVariable(ctx context.Context, environmentID int64, name, value string, secret bool, origin string) error
	RemoveAssistantVariable(ctx context.Context, environmentID int64, name string, uses func(header string) bool) (bool, error)
	SetAssistantHeader(ctx context.Context, environmentID int64, name, value string) error
}
