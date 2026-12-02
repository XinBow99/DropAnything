package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/XinBow99/DropAnything/internal/auth"
	"github.com/XinBow99/DropAnything/internal/progress"
)

func getStatus(h http.Handler, cookie *http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/api/status", nil)
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestStatus(t *testing.T) {
	a := auth.New(auth.Options{})
	tracker := &progress.Tracker{}
	h := New(Config{
		Mobile:   fstest.MapFS{},
		Auth:     a,
		Index:    fakeIndex{have: map[string]bool{hashB: true, hashC: true}},
		Progress: tracker,
	})
	tok, _ := a.Token()
	cookie := sessionCookie(t, postSession(h, `{"token":"`+tok+`"}`, nil))

	if rec := getStatus(h, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("without session: %d", rec.Code)
	}

	// /api/check counts what the computer already has as skipped.
	postCheck(h, `[{"hash":"`+hashA+`"},{"hash":"`+hashB+`"},{"hash":"`+hashC+`"}]`, cookie)
	sess, _ := a.Session(cookie.Value)
	tracker.Stored(sess.ID, 1234)

	rec := getStatus(h, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d %s", rec.Code, rec.Body.String())
	}
	var got statusResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Device != "iPhone" || got.ConnectedAt.IsZero() {
		t.Errorf("session info = %+v", got)
	}
	if want := (progress.Counts{Stored: 1, Skipped: 2, StoredBytes: 1234}); got.Counts != want {
		t.Errorf("counts = %+v, want %+v", got.Counts, want)
	}
}
