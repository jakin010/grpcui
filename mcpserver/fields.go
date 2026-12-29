package mcpserver

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"

	"github.com/golang/protobuf/protoc-gen-go/descriptor"
	"github.com/jhump/protoreflect/desc"
)

const (
	maxResponseFields   = 200
	maxCredentialFields = 20
	maxFieldDepth       = 100
)

// isOpaque reports whether the JSON of a message type doesn't have its fields.
func isOpaque(md *desc.MessageDescriptor) bool {
	switch strings.TrimPrefix(md.GetFullyQualifiedName(), "google.protobuf.") {
	case "Any", "Struct", "Value", "ListValue", "Timestamp", "Duration", "FieldMask",
		"DoubleValue", "FloatValue", "Int64Value", "UInt64Value", "Int32Value", "UInt32Value",
		"BoolValue", "StringValue", "BytesValue":
		return strings.HasPrefix(md.GetFullyQualifiedName(), "google.protobuf.")
	}
	return false
}

func findField(md *desc.MessageDescriptor, key string) *desc.FieldDescriptor {
	if fd := md.FindFieldByJSONName(key); fd != nil {
		return fd
	}
	return md.FindFieldByName(key)
}

// inOneof reports whether a field on the path is in a oneof.
func inOneof(md *desc.MessageDescriptor, path string) bool {
	for _, key := range strings.Split(strings.TrimSpace(path), ".") {
		if md == nil {
			return false
		}
		key, _, _ = strings.Cut(key, "[")
		fd := findField(md, key)
		if fd == nil {
			continue // such as an index
		}
		if fd.GetOneOf() != nil {
			return true
		}
		if md = fd.GetMessageType(); fd.IsMap() {
			md = fd.GetMapValueType().GetMessageType()
		}
	}
	return false
}

// hasField reports whether a message that the methods use, or one in it, has a
// field with this name.
func hasField(methods []*desc.MethodDescriptor, name string) bool {
	seen := map[string]bool{}
	var in func(md *desc.MessageDescriptor) bool
	in = func(md *desc.MessageDescriptor) bool {
		if md == nil || seen[md.GetFullyQualifiedName()] {
			return false
		}
		seen[md.GetFullyQualifiedName()] = true
		return findField(md, name) != nil || slices.ContainsFunc(md.GetFields(), func(fd *desc.FieldDescriptor) bool { return in(fd.GetMessageType()) })
	}
	return slices.ContainsFunc(methods, func(m *desc.MethodDescriptor) bool { return in(m.GetInputType()) || in(m.GetOutputType()) })
}

// fieldPaths returns the paths of the fields that are set in messages of a
// type. They are made of names in the schema only: map keys, the contents of
// types that hold any JSON, and the lengths of lists are data.
func fieldPaths(md *desc.MessageDescriptor, messages []json.RawMessage) []string {
	found := map[string]bool{}
	var message func(md *desc.MessageDescriptor, raw json.RawMessage, prefix string, depth int)
	value := func(fd *desc.FieldDescriptor, raw json.RawMessage, path string, depth int) {
		mt := fd.GetMessageType()
		var members map[string]json.RawMessage
		if mt == nil || isOpaque(mt) || json.Unmarshal(raw, &members) != nil || len(members) == 0 {
			found[path] = true
			return
		}
		message(mt, raw, path+".", depth+1)
	}
	message = func(md *desc.MessageDescriptor, raw json.RawMessage, prefix string, depth int) {
		var members map[string]json.RawMessage
		if depth > maxFieldDepth || isOpaque(md) || json.Unmarshal(raw, &members) != nil {
			return
		}
		for key, v := range members {
			fd := findField(md, key)
			if fd == nil {
				continue // an extension, or not from this schema
			}
			path := prefix + fd.GetName()
			switch {
			case fd.IsMap():
				var entries map[string]json.RawMessage
				if _ = json.Unmarshal(v, &entries); len(entries) == 0 {
					found[path+"{}"] = true
				}
				for _, e := range entries {
					value(fd.GetMapValueType(), e, path+"{}", depth)
				}
			case fd.IsRepeated():
				var elements []json.RawMessage
				if _ = json.Unmarshal(v, &elements); len(elements) == 0 {
					found[path+"[]"] = true
				}
				for _, e := range elements {
					value(fd, e, path+"[]", depth)
				}
			default:
				value(fd, v, path, depth)
			}
		}
	}
	for _, m := range messages {
		message(md, m, "", 0)
	}
	out := make([]string, 0, len(found))
	for p := range found {
		out = append(out, p)
	}
	slices.Sort(out)
	return out[:min(len(out), maxResponseFields)]
}

// credentialFields returns the paths of fields in a type whose names suggest
// that they hold a credential.
func credentialFields(md *desc.MessageDescriptor) []string {
	out := []string{}
	open := map[string]bool{}
	var walk func(md *desc.MessageDescriptor, prefix string)
	visited := 0
	walk = func(md *desc.MessageDescriptor, prefix string) {
		name := md.GetFullyQualifiedName()
		if open[name] || isOpaque(md) {
			return
		}
		open[name] = true
		defer delete(open, name)
		for _, fd := range md.GetFields() {
			if visited++; visited > 5000 || len(out) >= maxCredentialFields {
				return
			}
			path := prefix + fd.GetName()
			mt := fd.GetMessageType()
			switch {
			case fd.IsMap():
				path += "{}"
				mt = fd.GetMapValueType().GetMessageType()
			case fd.IsRepeated():
				path += "[]"
			}
			if mt != nil && !isOpaque(mt) {
				walk(mt, path+".")
			} else if sensitive(fd.GetName()) {
				out = append(out, path)
			}
		}
	}
	walk(md, "")
	return out
}

var listIndexRE = regexp.MustCompile(`\[\d+\]`)

// invalidFields returns the fields that google.rpc.BadRequest details complain
// about, if they are fields of md. Anything else could be data.
func invalidFields(md *desc.MessageDescriptor, details []json.RawMessage) []string {
	var out []string
	for _, d := range details {
		var bad struct {
			Type       string `json:"@type"`
			Violations []struct {
				Field string `json:"field"`
			} `json:"field_violations"`
		}
		if json.Unmarshal(d, &bad) != nil || !strings.HasSuffix(bad.Type, "/google.rpc.BadRequest") {
			continue
		}
		for _, v := range bad.Violations {
			// an index is data too
			path := listIndexRE.ReplaceAllString(v.Field, "[]")
			if isFieldPath(md, path) && !slices.Contains(out, path) && len(out) < maxResponseFields {
				out = append(out, path)
			}
		}
	}
	return out
}

func isFieldPath(md *desc.MessageDescriptor, path string) bool {
	for part := range strings.SplitSeq(path, ".") {
		if md == nil || isOpaque(md) {
			return false
		}
		name, list := strings.CutSuffix(part, "[]")
		fd := findField(md, name)
		if fd == nil || fd.IsMap() || list && !fd.IsRepeated() {
			return false
		}
		md = fd.GetMessageType()
	}
	return true
}

var integerRE = regexp.MustCompile(`^-?\d+$`)

// quoteLongs writes the integers in 64-bit fields as strings, like protobuf
// does, so that JavaScript doesn't round them.
func quoteLongs(md *desc.MessageDescriptor, raw json.RawMessage) json.RawMessage {
	out, err := rewriteLongs(md, nil, raw, 0)
	if err != nil {
		return raw
	}
	return out
}

func rewriteLongs(md *desc.MessageDescriptor, fd *desc.FieldDescriptor, raw json.RawMessage, depth int) (json.RawMessage, error) {
	if depth > maxFieldDepth {
		return raw, nil
	}
	long := false
	if fd != nil {
		switch fd.GetType() {
		case descriptor.FieldDescriptorProto_TYPE_INT64, descriptor.FieldDescriptorProto_TYPE_UINT64,
			descriptor.FieldDescriptorProto_TYPE_SINT64, descriptor.FieldDescriptorProto_TYPE_FIXED64,
			descriptor.FieldDescriptorProto_TYPE_SFIXED64:
			long = true
		}
	}
	if md != nil {
		switch md.GetFullyQualifiedName() {
		case "google.protobuf.Int64Value", "google.protobuf.UInt64Value":
			long, md = true, nil
		default:
			if isOpaque(md) {
				return raw, nil
			}
		}
	}
	if md == nil {
		if long && integerRE.Match(raw) {
			return json.RawMessage(`"` + string(raw) + `"`), nil
		}
		return raw, nil
	}
	return mapMembers(raw, func(key string, v json.RawMessage) (json.RawMessage, error) {
		fd := findField(md, key)
		if fd == nil {
			return v, nil
		}
		switch {
		case fd.IsMap():
			vt := fd.GetMapValueType()
			return mapMembers(v, func(_ string, e json.RawMessage) (json.RawMessage, error) {
				return rewriteLongs(vt.GetMessageType(), vt, e, depth+1)
			})
		case fd.IsRepeated():
			var elements []json.RawMessage
			if json.Unmarshal(v, &elements) != nil || elements == nil {
				return v, nil
			}
			for i, e := range elements {
				e, err := rewriteLongs(fd.GetMessageType(), fd, e, depth+1)
				if err != nil {
					return nil, err
				}
				elements[i] = e
			}
			return marshal(elements)
		default:
			return rewriteLongs(fd.GetMessageType(), fd, v, depth+1)
		}
	})
}
