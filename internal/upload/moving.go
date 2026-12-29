package upload

import (
	"io"
	"net/http"
	"time"
)

// Moving returns a copy of r whose body fails when the client sends nothing for
// too long, for example because its computer sleeps. It is a copy because the
// server looks at the body of r itself in the end.
func Moving(w http.ResponseWriter, r *http.Request) *http.Request {
	r = r.WithContext(r.Context())
	r.Body = &movingBody{r.Body, http.NewResponseController(w)}
	return r
}

type movingBody struct {
	io.ReadCloser
	conn *http.ResponseController
}

func (b *movingBody) Read(p []byte) (int, error) {
	// not every ResponseWriter can do this; the connection ends at some time
	_ = b.conn.SetReadDeadline(time.Now().Add(idle))
	n, err := b.ReadCloser.Read(p)
	if err == nil || err == io.EOF {
		_ = b.conn.SetReadDeadline(time.Time{})
	}
	// Otherwise it stays, or the server would wait for the rest of the body
	// before it answers.
	return n, err
}
