package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/XinBow99/DropAnything/internal/auth"
)

type fakeIndex struct {
	have map[string]bool
	err  error
}

func (f fakeIndex) Has(hash string) (bool, error) { return f.have[hash], f.err }

var (
	hashA = strings.Repeat("a", 64)
	hashB = strings.Repeat("b", 64)
	hashC = strings.Repeat("c", 64)
)

func checkServer(t *testing.T, idx HashIndex) (http.Handler, *http.Cookie) {
	t.Helper()
	a := auth.New(auth.Options{})
	h := New(Config{Mobile: fstest.MapFS{}, Auth: a, Index: idx})
	tok, _ := a.Token()
	return h, sessionCookie(t, postSession(h, `{"token":"`+tok+`"}`, nil))
}

func postCheck(h http.Handler, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/check", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestCheckReturnsOnlyMissingHashes(t *testing.T) {
	h, cookie := checkServer(t, fakeIndex{have: map[string]bool{hashB: true}})
	body := `[
		{"hash":"` + hashA + `","size":1,"name":"a.jpg","mime":"image/jpeg","lastModified":1},
		{"hash":"` + hashB + `","size":2,"name":"b.jpg"},
		{"hash":"` + hashC + `","size":3,"name":"c.jpg"},
		{"hash":"` + hashA + `","size":1,"name":"a copy.jpg"}
	]`
	rec := postCheck(h, body, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d %s", rec.Code, rec.Body.String())
	}
	var resp checkResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if strings.Join(resp.Needed, ",") != hashA+","+hashC {
		t.Fatalf("needed = %v, want [a c] once each", resp.Needed)
	}
}

func TestCheckEmptyListGivesEmptyArray(t *testing.T) {
	h, cookie := checkServer(t, fakeIndex{})
	rec := postCheck(h, `[]`, cookie)
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"needed":[]}` {
		t.Fatalf("got %d %s", rec.Code, rec.Body.String())
	}
}

func TestCheckRejects(t *testing.T) {
	h, cookie := checkServer(t, fakeIndex{})
	tooMany := "[" + strings.Repeat(`{"hash":"`+hashA+`"},`, maxCheckFiles) + `{"hash":"` + hashA + `"}]`

	for name, tc := range map[string]struct {
		body   string
		cookie *http.Cookie
		want   int
	}{
		"no session":   {`[]`, nil, http.StatusUnauthorized},
		"bad hash":     {`[{"hash":"XYZ"}]`, cookie, http.StatusBadRequest},
		"not an array": {`{"hash":"` + hashA + `"}`, cookie, http.StatusBadRequest},
		"too many":     {tooMany, cookie, http.StatusRequestEntityTooLarge},
	} {
		t.Run(name, func(t *testing.T) {
			if rec := postCheck(h, tc.body, tc.cookie); rec.Code != tc.want {
				t.Fatalf("got %d, want %d: %s", rec.Code, tc.want, rec.Body.String())
			}
		})
	}
}

func TestCheckIndexError(t *testing.T) {
	h, cookie := checkServer(t, fakeIndex{err: errors.New("disk gone")})
	if rec := postCheck(h, `[{"hash":"`+hashA+`"}]`, cookie); rec.Code != http.StatusInternalServerError {
		t.Fatalf("got %d", rec.Code)
	}
}

func TestCheckReportsFilesToOnCheck(t *testing.T) {
	a := auth.New(auth.Options{})
	var got []CheckedFile
	var who auth.Session
	h := New(Config{
		Mobile: fstest.MapFS{},
		Auth:   a,
		Index:  fakeIndex{have: map[string]bool{hashB: true}},
		OnCheck: func(s auth.Session, files []CheckedFile) {
			who, got = s, files
		},
	})
	tok, _ := a.Token()
	cookie := sessionCookie(t, postSession(h, `{"token":"`+tok+`"}`, nil))
	postCheck(h, `[{"hash":"`+hashA+`","size":10,"name":"a.jpg","mime":"image/jpeg"},{"hash":"`+hashB+`","size":20,"name":"b.jpg"},{"hash":"`+hashA+`","size":10,"name":"dup.jpg"}]`, cookie)

	if who.ID != cookie.Value {
		t.Fatalf("OnCheck session = %q, want the caller's", who.ID)
	}
	want := []CheckedFile{
		{Hash: hashA, Name: "a.jpg", Size: 10, MIME: "image/jpeg", Needed: true},
		{Hash: hashB, Name: "b.jpg", Size: 20, Needed: false},
	}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("OnCheck files = %+v, want %+v (duplicates once)", got, want)
	}
}
