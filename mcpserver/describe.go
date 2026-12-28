package mcpserver

import (
	"context"
	"slices"
	"strings"

	"github.com/jhump/protoreflect/desc"
	"github.com/jhump/protoreflect/desc/protoprint"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// maxDescription is how many bytes of proto source describe_method returns.
const maxDescription = 60_000

var protoPrinter = protoprint.Printer{Compact: true, Indent: "  "}

type describeArgs struct {
	Method string   `json:"method"`
	Types  []string `json:"types"`
}

func (t *tools) describeMethod(ctx context.Context, _ *mcp.CallToolRequest, args describeArgs) (any, error) {
	md, err := t.prepare.findMethod(args.Method)
	if err != nil {
		return nil, err
	}
	s, err := t.prepare.snapshot(ctx)
	if err != nil {
		return nil, err
	}
	service, method := splitMethod(md)
	definition, err := protoPrinter.PrintProtoToString(md)
	if err != nil {
		return nil, err
	}
	all := typesOf(md)
	wanted := all
	if len(args.Types) > 0 {
		wanted = nil
		for _, name := range args.Types {
			name = strings.TrimPrefix(name, ".")
			i := slices.IndexFunc(all, func(d desc.Descriptor) bool { return d.GetFullyQualifiedName() == name })
			if i < 0 {
				return nil, toolErrorf("invalid_request", "%s/%s doesn't use a type %q.", service, method, name)
			}
			wanted = append(wanted, all[i])
		}
	}

	types := map[string]string{}
	omitted := []string{}
	size := 0
	for _, d := range wanted {
		if len(args.Types) == 0 && inside(d, types) {
			continue // it is part of the type around it
		}
		name := d.GetFullyQualifiedName()
		src, err := protoPrinter.PrintProtoToString(d)
		if err != nil {
			return nil, err
		}
		// always return at least one, or it couldn't be read at all
		if size+len(src) > maxDescription && size > 0 {
			omitted = append(omitted, name)
			continue
		}
		size += len(src)
		types[name] = strings.TrimSpace(src)
	}
	return map[string]any{
		"method":            service + "/" + method,
		"streaming":         streaming(md),
		"definition":        strings.TrimSpace(definition),
		"types":             types,
		"omitted_types":     omitted,
		"inherited_headers": s.describeInherited(t.prepare, md),
	}, nil
}

func inside(d desc.Descriptor, types map[string]string) bool {
	for p := d.GetParent(); p != nil; p = p.GetParent() {
		if _, ok := types[p.GetFullyQualifiedName()]; ok {
			return true
		}
	}
	return false
}

// typesOf returns the messages and enums that a method uses, those of the
// request first and the nearest ones first.
func typesOf(md *desc.MethodDescriptor) []desc.Descriptor {
	var out []desc.Descriptor
	seen := map[string]bool{}
	add := func(d desc.Descriptor) {
		if name := d.GetFullyQualifiedName(); !seen[name] {
			seen[name] = true
			out = append(out, d)
		}
	}
	next := 0
	for _, root := range []*desc.MessageDescriptor{md.GetInputType(), md.GetOutputType()} {
		add(root)
		for ; next < len(out); next++ {
			m, ok := out[next].(*desc.MessageDescriptor)
			if !ok || isOpaque(m) {
				continue
			}
			for _, fd := range m.GetFields() {
				if fd.IsMap() {
					fd = fd.GetMapValueType()
				}
				if mt := fd.GetMessageType(); mt != nil {
					add(mt)
				} else if et := fd.GetEnumType(); et != nil {
					add(et)
				}
			}
		}
	}
	return out
}
