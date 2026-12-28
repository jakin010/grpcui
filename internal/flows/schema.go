package flows

import (
	"encoding/json"
	"regexp"
	"strings"

	"github.com/golang/protobuf/protoc-gen-go/descriptor"
	"github.com/jhump/protoreflect/desc"
)

// leaf is a field of a message type, with the fields of nested messages
// flattened into dotted paths.
type leaf struct {
	bytes, list bool
}

// opaque are the message types whose JSON is one value.
var opaque = map[string]bool{
	"Struct": true, "Value": true, "ListValue": true, "Any": true, "Timestamp": true, "Duration": true, "FieldMask": true,
	"StringValue": true, "BytesValue": true, "BoolValue": true, "Int32Value": true, "Int64Value": true, "UInt32Value": true,
	"UInt64Value": true, "DoubleValue": true, "FloatValue": true,
}

func isOpaque(name string) bool {
	short, ok := strings.CutPrefix(name, "google.protobuf.")
	return ok && opaque[short]
}

// leaves returns the fields of md by path. Responses have proto names, and
// requests JSON names.
func leaves(md *desc.MessageDescriptor, protoNames bool) map[string]leaf {
	out := map[string]leaf{}
	if md == nil {
		return out
	}
	var walk func(md *desc.MessageDescriptor, prefix string, depth int, seen map[string]bool)
	walk = func(md *desc.MessageDescriptor, prefix string, depth int, seen map[string]bool) {
		for _, fd := range md.GetFields() {
			path := prefix + fd.GetJSONName()
			if protoNames {
				path = prefix + fd.GetName()
			}
			mt := fd.GetMessageType()
			if fd.IsMap() {
				continue
			}
			if mt != nil && !fd.IsRepeated() && depth < 4 {
				if name := mt.GetFullyQualifiedName(); !isOpaque(name) && !seen[name] {
					inner := map[string]bool{name: true}
					for n := range seen {
						inner[n] = true
					}
					walk(mt, path+".", depth+1, inner)
					continue
				}
			}
			isBytes := fd.GetType() == descriptor.FieldDescriptorProto_TYPE_BYTES ||
				mt != nil && mt.GetFullyQualifiedName() == "google.protobuf.BytesValue"
			out[path] = leaf{bytes: isBytes, list: fd.IsRepeated()}
		}
	}
	walk(md, "", 0, map[string]bool{md.GetFullyQualifiedName(): true})
	return out
}

// oneofCases returns the fields of oneofs that are set in a message.
func oneofCases(md *desc.MessageDescriptor, msg json.RawMessage) []string {
	var out []string
	if md == nil || !isObject(msg) {
		return nil
	}
	var set map[string]json.RawMessage
	if json.Unmarshal(msg, &set) != nil {
		return nil
	}
	for _, o := range md.GetOneOfs() {
		for _, fd := range o.GetChoices() {
			v, ok := set[fd.GetName()]
			if !ok {
				v = set[fd.GetJSONName()]
			}
			if notNull(v) != nil {
				out = append(out, fd.GetName())
				break
			}
		}
	}
	return out
}

// inOtherCase reports whether a response path starts with a case of a oneof
// other than the one that is set: the value is missing because another case
// came back.
func inOtherCase(md *desc.MessageDescriptor, msg json.RawMessage, ex Extract) bool {
	if ex.From != "" && ex.From != "response" || ex.Path == "" || md == nil || !isObject(msg) {
		return false
	}
	parts := pathParts(ex.Path)
	if len(parts) == 0 {
		return false
	}
	first := parts[0].name
	for _, o := range md.GetOneOfs() {
		for _, fd := range o.GetChoices() {
			if fd.GetName() == first || fd.GetJSONName() == first {
				var set map[string]json.RawMessage
				_ = json.Unmarshal(msg, &set)
				return notNull(set[first]) == nil
			}
		}
	}
	return false
}

// Violation is what a server says is wrong with a field.
type Violation struct {
	Field   string          `json:"field"`
	Reason  string          `json:"reason,omitempty"`
	Message string          `json:"message,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
}

var errorKeyRE = regexp.MustCompile(`(?i)error|violation|invalid|validation`)

// violations finds lists of field errors. In a response only those under a
// key that sounds like errors count; in the details of an error all do.
func violations(raw json.RawMessage, inError bool) []Violation {
	var out []Violation
	var walk func(raw json.RawMessage, depth int, inError bool)
	walk = func(raw json.RawMessage, depth int, inError bool) {
		if depth > 8 {
			return
		}
		if isObject(raw) {
			for _, m := range members(raw) {
				walk(m.value, depth+1, inError || errorKeyRE.MatchString(m.key))
			}
			return
		}
		if !isList(raw) {
			return
		}
		for _, it := range elements(raw) {
			var v map[string]json.RawMessage
			if inError && isObject(it) && json.Unmarshal(it, &v) == nil {
				field, ok := asString(v["field"])
				has := func(k string) bool { _, ok := v[k]; return ok }
				if ok && (has("reason") || has("description") || has("message") || has("code")) {
					x := Violation{Field: field}
					if has("reason") {
						x.Reason = text(v["reason"])
					} else if has("code") {
						x.Reason = text(v["code"])
					}
					if s, _ := asString(v["description"]); s != "" {
						x.Message = s
					} else if s, _ := asString(v["message"]); s != "" {
						x.Message = s
					}
					if p := v["params"]; isObject(p) {
						x.Params = p
					}
					out = append(out, x)
					continue
				}
			}
			walk(it, depth+1, inError)
		}
	}
	walk(raw, 0, inError)
	return out
}
