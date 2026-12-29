package standalone

import (
	"context"
	"net/http"

	"github.com/jhump/protoreflect/desc"
	"google.golang.org/grpc"

	"github.com/fullstorydev/grpcui"
)

// MCPHost is what an MCPServer needs from the handler it is part of.
type MCPHost struct {
	// Target is the target given to Handler, which history is kept under.
	Target string
	// ServerID is what permissions and request headers are kept under; see
	// WithServerID.
	ServerID string
	Channel  grpc.ClientConnInterface
	// Methods returns those of the current schema.
	Methods func() []*desc.MethodDescriptor
	// ServerState returns whether the gRPC server is "up", "down" or
	// "unknown", and if it is down, why.
	ServerState func() (state, err string)
	// Reload loads the schema again, like the button in the web UI. It is nil
	// if that isn't possible.
	Reload          func(ctx context.Context) error
	DefaultMetadata []string
	InvokeOptions   grpcui.InvokeOptions
	// UploadHosts are those that flows may upload files to; see WithUploads.
	UploadHosts []string
}

// MCPServer lets AI assistants call methods. The mcpserver package has one.
type MCPServer interface {
	// Attach is called once, by Handler. The first handler serves "/mcp".
	// The second one serves "/assistant/", with that prefix removed, for the
	// web UI only: Handler checks the CSRF token of every request to it.
	Attach(host MCPHost) (mcp, ui http.Handler)
}
