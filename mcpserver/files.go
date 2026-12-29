package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/fullstorydev/grpcui/internal/flows"
	"github.com/fullstorydev/grpcui/internal/upload"
	"github.com/fullstorydev/grpcui/storage"
)

// maxListed is how many files of the folder the assistant is told of.
const maxListed = 100

// folder is the one that the assistant may use files of without asking; see
// Options.FilesDir. A nil folder has no files.
type folder struct {
	path string // without symbolic links
	root *os.Root
}

func openFolder(dir string) (*folder, error) {
	if dir == "" {
		return nil, nil
	}
	path, err := filepath.Abs(dir)
	if err == nil {
		path, err = filepath.EvalSymlinks(path)
	}
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return nil, err
	}
	return &folder{path, root}, nil
}

func (d *folder) close() {
	if d != nil {
		_ = d.root.Close()
	}
}

type listedFile struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}

// list returns the files that are right in the folder.
func (d *folder) list() []listedFile {
	out := []listedFile{}
	if d == nil {
		return out
	}
	entries, _ := fs.ReadDir(d.root.FS(), ".")
	for _, e := range entries {
		// one that leads out of the folder has no info
		if info, err := d.root.Stat(e.Name()); err == nil && info.Mode().IsRegular() && len(out) < maxListed {
			out = append(out, listedFile{e.Name(), info.Size()})
		}
	}
	return out
}

// openFile is a file that a run uses. It stays open, so that it is still the
// one the user allowed when it is sent.
type openFile struct {
	path   string // as the user is shown it
	inside bool   // of the folder
	own    bool   // the assistant gave the path
	temp   string // the path of a copy that has to be removed
	f      *os.File
	info   os.FileInfo
}

func (o *openFile) close() {
	_ = o.f.Close()
	if o.temp != "" {
		_ = os.Remove(o.temp)
	}
}

// keepFile makes a temporary copy of a file that comes from the page.
func keepFile(name string, body io.Reader) (*openFile, error) {
	f, err := os.CreateTemp("", "grpcui-upload-*")
	if err != nil {
		return nil, err
	}
	o := &openFile{path: filepath.Base(filepath.Clean("/" + name)), temp: f.Name(), f: f}
	if os.Remove(f.Name()) == nil { // Windows keeps files that are open
		o.temp = ""
	}
	if _, err = io.Copy(f, body); err == nil {
		o.info, err = f.Stat()
	}
	if err != nil {
		o.close()
		return nil, err
	}
	return o, nil
}

var errNoFile = toolErrorf("invalid_request", "There is no file there that grpcui can read. Folders and devices don't count.")

// open opens a file: one with a relative path in the folder, or any one with a
// full path.
func (d *folder) open(path string) (*openFile, error) {
	local := path
	if filepath.IsAbs(path) {
		local = ""
		if d != nil {
			real := path
			if dir, err := filepath.EvalSymlinks(filepath.Dir(path)); err == nil {
				real = filepath.Join(dir, filepath.Base(path))
			}
			if rel, err := filepath.Rel(d.path, real); err == nil && filepath.IsLocal(rel) {
				local = rel
			}
		}
	} else if d == nil {
		return nil, toolErrorf("invalid_request", "Give the full path of the file, on the computer that grpcui runs on.")
	}
	if local != "" && filepath.IsLocal(local) {
		// Stat first: opening a pipe would wait
		if info, err := d.root.Stat(local); err == nil && info.Mode().IsRegular() {
			f, err := d.root.Open(local)
			return checked(f, err, info, filepath.Join(d.path, local), true)
		}
	}
	if !filepath.IsAbs(path) || strings.HasPrefix(filepath.VolumeName(path), `\\`) {
		// Windows would sign in at the server of a network path
		return nil, errNoFile
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return nil, errNoFile
	}
	info, err := os.Lstat(real)
	if err != nil || !info.Mode().IsRegular() {
		return nil, errNoFile
	}
	f, err := os.Open(real)
	return checked(f, err, info, real, false)
}

func checked(f *os.File, err error, want os.FileInfo, path string, inside bool) (*openFile, error) {
	if err != nil {
		return nil, errNoFile
	}
	info, err := f.Stat()
	if err != nil || !os.SameFile(info, want) {
		_ = f.Close()
		return nil, errNoFile
	}
	return &openFile{path: path, inside: inside, own: true, f: f, info: info}, nil
}

// start returns a reader of the whole file, unless it was changed.
func (o *openFile) start() (io.Reader, error) {
	info, err := o.f.Stat()
	if err != nil || info.Size() != o.info.Size() || !info.ModTime().Equal(o.info.ModTime()) {
		return nil, &flows.Error{Text: "The file was changed after it was chosen.", Safe: "The file was changed after it was chosen."}
	}
	return io.NewSectionReader(o.f, 0, o.info.Size()), nil
}

// chosen returns what the run is told about the file.
func (o *openFile) chosen(ctx context.Context, sums bool) (*flows.File, error) {
	name := filepath.Base(o.path)
	out := &flows.File{Name: name, Size: o.info.Size(), Type: upload.TypeOf(name), Own: o.own, Source: o}
	if !sums {
		return out, nil
	}
	r, err := o.start()
	if err != nil {
		return nil, err
	}
	sha, md, n, err := upload.Sums(ctx, r)
	if err != nil || n != o.info.Size() {
		return nil, &flows.Error{Text: "The file can't be read.", Safe: "The file can't be read."}
	}
	out.Sums = upload.SumFields(sha, md)
	return out, nil
}

// preparedFile is a file outside the folder that the assistant wants to use in
// a run. The user is asked about each one.
type preparedFile struct {
	flow *preparedFlow
	view fileView
}

// fileView is what the user is shown about a file.
type fileView struct {
	Flow string `json:"flow"`
	Path string `json:"path"`
	Size int64  `json:"size"`
	// Addresses are those of the flow's upload steps, with variables as
	// {{name}}.
	Addresses []string `json:"addresses"`
}

func (*preparedFile) covered() bool                           { return false }
func (*preparedFile) showsValues() bool                       { return false }
func (*preparedFile) coveredBy(storage.Permission) bool       { return false }
func (*preparedFile) rule() (perm storage.Permission, _ bool) { return perm, false }

func (p *preparedFile) describe(v *approvalView) {
	v.Kind, v.Client, v.EnvironmentID, v.Environment = "file", p.flow.client, p.flow.environmentID, p.flow.environment
	v.File = &p.view
}

// uploadService is the service of permissions for uploads, of which the method
// is where they go, such as "https://example.com". No gRPC service can have a
// name like it.
const uploadService = "upload:"

// preparedUpload is an upload to a host that the user may not have allowed yet.
type preparedUpload struct {
	flow       *preparedFlow
	origin     string
	listed     bool // by standalone.WithUploads
	permission bool
	view       uploadView
}

// uploadView is what the user is shown about an upload.
type uploadView struct {
	Flow    string   `json:"flow"`
	Path    string   `json:"path"`
	Size    int64    `json:"size"`
	Method  string   `json:"method"`
	Origin  string   `json:"origin"`
	Target  string   `json:"target"`
	Headers []string `json:"headers"` // names
}

func (p *preparedUpload) covered() bool                     { return p.listed || p.permission }
func (*preparedUpload) showsValues() bool                   { return false }
func (*preparedUpload) coveredBy(_ storage.Permission) bool { return true } // it is for the same host

func (p *preparedUpload) rule() (storage.Permission, bool) {
	return storage.Permission{EnvironmentID: p.flow.environmentID, Environment: p.flow.environment, Service: uploadService, Method: p.origin}, true
}

func (p *preparedUpload) describe(v *approvalView) {
	v.Kind, v.Client, v.EnvironmentID, v.Environment = "upload", p.flow.client, p.flow.environmentID, p.flow.environment
	v.Upload = &p.view
}

// chooseFile opens the file that the assistant gave for a question, once the
// user allows it, or lets the user choose one if path is "".
func (r *flowRun) chooseFile(ctx context.Context, path string) (*flows.File, error) {
	t := r.t
	if t.allowAll {
		// nobody checks, so only files of the folder
		if t.files == nil {
			return nil, errNoFolder
		}
		if path == "" {
			return nil, toolErrorf("invalid_request", "With -mcp-allow-all the user isn't asked. Give file, the name of a file in %s.", t.files.path)
		}
		o, err := t.files.open(path)
		if err == nil && o.inside {
			return &flows.File{Source: o}, nil
		}
		if err == nil {
			o.close()
		}
		// the same for all others, so that nothing shows which exist
		return nil, toolErrorf("invalid_request", "There is no such file in the folder %s, and with -mcp-allow-all you can only use files that are in it.", t.files.path)
	}
	p := &preparedFile{flow: r.f, view: fileView{Flow: r.f.def.name, Addresses: []string{}}}
	var o *openFile
	if path != "" {
		var err error
		if o, err = t.files.open(path); err != nil {
			return nil, err
		}
		if o.inside {
			return &flows.File{Source: o}, nil
		}
		p.view.Path, p.view.Size = o.path, o.info.Size()
	}
	for i := range r.f.def.rpc.Steps {
		if st := &r.f.def.rpc.Steps[i]; st.Type == "upload" && !slices.Contains(p.view.Addresses, st.URL) {
			p.view.Addresses = append(p.view.Addresses, st.URL)
		}
	}
	g, err := t.approve.ask(ctx, p)
	if err == nil && g.file == nil && o == nil {
		err = errDenied // allowed, but there is no file
	}
	if err != nil || g.file != nil {
		if o != nil {
			o.close()
		}
		o = g.file
	}
	if err != nil {
		return nil, err
	}
	return &flows.File{Source: o}, nil
}

func closeAnswer(a flows.Answer) {
	if a.File != nil {
		a.File.Source.(*openFile).close()
	}
}

// received completes an answer: it reads what the run needs to know of a file.
func (r *flowRun) received(ctx context.Context, q flows.Question, a flows.Answer) (flows.Answer, error) {
	if a.File == nil {
		return a, nil
	}
	o := a.File.Source.(*openFile)
	r.mu.Lock()
	r.files = append(r.files, o)
	r.mu.Unlock()
	var err error
	a.File, err = o.chosen(ctx, q.Sums)
	return a, err
}

// fileQuestion says which files can be the answer to a question.
type fileQuestion struct {
	Folder string       `json:"folder,omitempty"`
	Files  []listedFile `json:"files,omitempty"`
	About  string       `json:"about"`
}

func (t *tools) fileQuestion() *fileQuestion {
	q := &fileQuestion{About: "Give file, the full path of a file on the computer that grpcui runs on, which the user is asked about. Or give ask_user, and they choose one."}
	if t.files == nil {
		return q
	}
	q.Folder, q.Files = t.files.path, t.files.list()
	q.About = "Give file, the name of a file in the folder. " + strings.Replace(q.About, "Give file,", "Or give", 1)
	if t.allowAll {
		q.About = "Give file, the name of a file in the folder. You can't use others."
	}
	return q
}

// say sets what progress messages say.
func (r *flowRun) say(what string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.saying = what
}

var errNoFolder = toolErrorf("no_files", "With -mcp-allow-all nobody checks which files you use, so grpcui must also be started with -mcp-files and a folder. "+
	"Ask the user to do that, or to run this flow in the grpcui page.")

// Upload implements flows.Host.
func (r *flowRun) Upload(ctx context.Context, f *flows.File, up flows.Upload) flows.Reply {
	fail := func(err error) flows.Reply {
		var e *flows.Error
		if !errors.As(err, &e) {
			errors.As(r.hostError(err), &e)
		}
		return flows.Reply{Err: e}
	}
	o := f.Source.(*openFile)
	req, problem := upload.Prepare(up, o.info.Size(), r.t.host.UploadHosts)
	if problem != nil {
		return flows.Reply{Err: problem}
	}
	p := &preparedUpload{flow: r.f, origin: req.Origin(), listed: upload.Hosts(r.t.host.UploadHosts).Listed(req.URL()),
		view: uploadView{Flow: r.f.def.name, Path: o.path, Size: o.info.Size(), Method: req.Method(), Origin: req.Origin(), Target: req.Target(), Headers: req.HeaderNames()}}
	perms, err := r.t.store.Permissions(ctx, r.t.host.ServerID)
	if err != nil {
		return fail(err)
	}
	p.permission = slices.ContainsFunc(perms, func(perm storage.Permission) bool {
		return perm.Service == uploadService && perm.Method == p.origin && perm.EnvironmentID == r.f.environmentID
	})
	defer r.say("")
	r.say(waitingForUser)
	_, err = r.t.approve.ask(ctx, p)
	if err != nil {
		return fail(err)
	}
	running, done, err := r.t.approve.begin(ctx)
	if err != nil {
		return fail(err)
	}
	defer done()
	body, err := o.start()
	if err != nil {
		return fail(err)
	}
	size := o.info.Size()
	return req.Send(running, body, func(n int64) {
		r.say(fmt.Sprintf("Uploading: %d%%", n*100/max(size, 1)))
	})
}

// checkUploads returns an error if a flow has steps that can't work.
func (t *tools) checkUploads(def *flowDef) error {
	if def.has("upload") && len(t.host.UploadHosts) == 0 {
		return toolErrorf("uploads_off", "This flow uploads a file, and this grpcui doesn't allow that. The user can say where to with -upload-host.")
	}
	if def.has("file") && t.allowAll && t.files == nil {
		return errNoFolder
	}
	return nil
}
