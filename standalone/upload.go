package standalone

import (
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"

	"github.com/fullstorydev/grpcui/internal/flows"
	"github.com/fullstorydev/grpcui/internal/upload"
)

// uploadSpec is what the web UI sends about an upload. Its variables are
// filled in.
type uploadSpec struct {
	Method      string         `json:"method"`
	URL         string         `json:"url"`
	Headers     []flows.Header `json:"headers"`
	HeadersFrom string         `json:"headersFrom"`
	Size        int64          `json:"size"`
}

func (s uploadSpec) prepare(hosts upload.Hosts) (*upload.Request, *flows.Error) {
	return upload.Prepare(flows.Upload{Method: s.Method, URL: s.URL, Headers: s.Headers, HeadersFrom: s.HeadersFrom}, s.Size, hosts)
}

// uploadHandler serves the uploads of flows that run in the web UI. The file
// passes through: it isn't kept here, neither in memory nor on disk.
func uploadHandler(hosts upload.Hosts) http.Handler {
	const maxSpec = 1 << 20
	var mux http.ServeMux
	failed := func(w http.ResponseWriter, e *flows.Error) { writeUpload(w, map[string]any{"error": e.Text}) }

	// where an upload would go, for the page to ask the user about
	mux.HandleFunc("POST /upload/check", func(w http.ResponseWriter, r *http.Request) {
		var spec uploadSpec
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxSpec)).Decode(&spec); err != nil {
			http.Error(w, "invalid JSON", http.StatusBadRequest)
			return
		}
		req, e := spec.prepare(hosts)
		if e != nil {
			failed(w, e)
			return
		}
		writeUpload(w, map[string]any{"origin": req.Origin(), "host": req.URL().Host, "target": req.Target(), "headers": req.HeaderNames(), "listed": hosts.Listed(req.URL())})
	})

	mux.HandleFunc("POST /upload/sums", func(w http.ResponseWriter, r *http.Request) {
		r = upload.Moving(w, r)
		sha, md, _, err := upload.Sums(r.Context(), r.Body)
		if err != nil {
			http.Error(w, "couldn't read the file", http.StatusBadRequest)
			return
		}
		writeUpload(w, upload.SumFields(sha, md))
	})

	// a form with the uploadSpec in "spec" and then the file in "file"
	mux.HandleFunc("POST /upload", func(w http.ResponseWriter, r *http.Request) {
		bad := func() { http.Error(w, "invalid upload", http.StatusBadRequest) }
		r = upload.Moving(w, r)
		form, err := r.MultipartReader()
		if err != nil {
			bad()
			return
		}
		var spec uploadSpec
		var file *multipart.Part
		if part, err := form.NextPart(); err != nil || part.FormName() != "spec" || json.NewDecoder(io.LimitReader(part, maxSpec)).Decode(&spec) != nil {
			bad()
			return
		}
		if file, err = form.NextPart(); err != nil || file.FormName() != "file" {
			bad()
			return
		}
		req, e := spec.prepare(hosts)
		var rep flows.Reply
		if e == nil {
			rep = req.Send(r.Context(), file, nil)
			e = rep.Err
		}
		// A browser that is still sending doesn't look at the answer. If it
		// went away, this ends too.
		_, _ = io.Copy(io.Discard, r.Body)
		headers := rep.Headers
		if headers == nil {
			headers = []flows.Header{}
		}
		out := map[string]any{"code": rep.Code, "headers": headers}
		if e != nil {
			out["error"] = e.Text
		} else {
			out["message"] = rep.Message
		}
		writeUpload(w, out)
	})
	return &mux
}

func writeUpload(w http.ResponseWriter, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(b)
}
