package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestShares(t *testing.T) {

	db, err := database(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	a := App{
		db:     db,
		master: "owner",
		agent:  "agent",
		owner:  "https://test",
		public: "https://test",
	}
	h := a.routes("")

	call := func(method, path string, body M, cookie *http.Cookie) *httptest.ResponseRecorder {
		b, _ := json.Marshal(body)
		r := httptest.NewRequest(method, "https://test"+path, bytes.NewReader(b))
		r.Header.Set("Content-Type", "application/json")
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}

	for _, path := range []string{"/library", "/mcp", "/share"} {
		if call("POST", path, nil, nil).Code != 401 {
			t.Fatal(path)
		}
	}
	if call("POST", "/login", M{"password": "agent"}, nil).Code != 401 {
		t.Fatal("agent can sign in")
	}
	c := call("POST", "/login", M{"password": "owner"}, nil).Result().Cookies()[0]
	out, err := a.save("", Document{"Private", "markdown", "original"})
	if err != nil {
		t.Fatal(err)
	}
	id := out.(M)["id"].(string)

	share := func(body M) string {
		body["artifact"] = id
		body["version"] = version(Document{"Private", "markdown", "original"})
		r := call("POST", "/share", body, c)
		var link ID
		if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &link) != nil || link.ID == "" {
			t.Fatal(r.Body.String())
		}
		return link.ID
	}

	frozen := share(M{"password": "abc", "cap": 1})
	live := share(M{"live": true})
	limited := share(M{"cap": 1})
	expired := share(M{"expires": time.Now().Add(time.Hour).UnixMilli()})
	if _, err := db.Exec("UPDATE shares SET expires=1 WHERE id=?", expired); err != nil {
		t.Fatal(err)
	}
	if _, err := a.save(id, Document{"Edited", "html", "revised"}); err != nil {
		t.Fatal(err)
	}
	if call("POST", "/share", M{
		"artifact": id,
		"version":  version(Document{"Private", "markdown", "original"}),
	}, c).Code != 409 {
		t.Fatal("stale preview shared")
	}

	open := func(key, p string) *httptest.ResponseRecorder {
		return call("POST", "/open", M{"id": key, "password": p}, nil)
	}
	if open(expired, "").Code != 410 ||
		open(frozen, "").Code != 401 ||
		open(frozen, "bad").Code != 401 ||
		!bytes.Contains(open(frozen, "abc").Body.Bytes(), []byte("original")) ||
		open(frozen, "abc").Code != 410 ||
		!bytes.Contains(open(live, "").Body.Bytes(), []byte("revised")) {
		t.Fatal("share rules")
	}

	results := make(chan int, 8)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() { results <- open(limited, "").Code })
	}
	wg.Wait()
	close(results)

	wins := 0
	for code := range results {
		if code == 200 {
			wins++
		} else if code != 410 {
			t.Fatal(code)
		}
	}
	if wins != 1 {
		t.Fatalf("last view claimed %d times", wins)
	}
	if call("DELETE", "/artifact/"+id, nil, c).Code != 200 || open(live, "").Code != 410 {
		t.Fatal("delete did not revoke")
	}
	call("POST", "/logout", M{}, c)
	if call("GET", "/library", nil, c).Code != 401 {
		t.Fatal("session still active")
	}
}

func TestUploadAndHealth(t *testing.T) {

	db, err := database(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	a := App{
		db:     db,
		master: "owner",
		agent:  "agent",
		owner:  "https://test",
		public: "https://test",
	}
	h := a.routes("")

	request := func(method, path, token string, body any) *httptest.ResponseRecorder {
		b, _ := json.Marshal(body)
		r := httptest.NewRequest(method, "https://test"+path, bytes.NewReader(b))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	for _, p := range []string{"/healtz", "/healthz"} {
		if request("GET", p, "", nil).Code != 200 {
			t.Fatal(p)
		}
	}

	const path = "/api/artifacts"
	doc := Document{"Plan", "html", "<p>private</p>"}
	if request("POST", path, "owner", doc).Code != 401 || request("POST", path, "agent", Document{}).Code != 400 {
		t.Fatal("invalid upload accepted")
	}
	res := request("POST", path, "agent", doc)
	var uploaded struct{ ID, URL string }
	if res.Code != 201 || json.Unmarshal(res.Body.Bytes(), &uploaded) != nil ||
		uploaded.URL != "https://test/#"+uploaded.ID {
		t.Fatal(res.Body.String())
	}
	if stored, err := a.get(uploaded.ID); err != nil || stored != doc {
		t.Fatal(stored, err)
	}
	if request("GET", "/artifact/"+uploaded.ID, "agent", nil).Code != 401 {
		t.Fatal("owner access granted")
	}
	if _, err := db.Exec("DROP TABLE artifacts"); err != nil {
		t.Fatal(err)
	}
	if request("GET", "/healtz", "", nil).Code != 503 {
		t.Fatal("health failed to detect missing storage")
	}
}

func TestPublicMetadata(t *testing.T) {
	a := App{owner: "https://private.example", public: "https://public.example"}
	h := a.routes("")
	for _, path := range []string{"/", "/s"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", a.public+path+"?token=private-value", nil))
		body := w.Body.String()
		if w.Code != 200 || !strings.Contains(body, `property="og:image" content="https://public.example/social.png"`) {
			t.Fatalf("missing absolute preview image on %s", path)
		}
		if strings.Contains(body, "private.example") || strings.Contains(body, "private-value") {
			t.Fatalf("private URL information leaked on %s", path)
		}
		if strings.Contains(body, "Shared artifact · Folio") != (path == "/s") {
			t.Fatalf("unexpected guest title on %s", path)
		}
	}
}

func TestArtifactURLPrefersPublic(t *testing.T) {
	db, err := database(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	doc := Document{"Note", "markdown", "hello"}

	a := App{
		db:     db,
		master: "owner",
		agent:  "agent",
		owner:  "https://private.example",
		public: "https://public.example",
	}
	out, err := a.save("", doc)
	if err != nil {
		t.Fatal(err)
	}
	m := out.(M)
	if m["url"] != "https://public.example/#"+m["id"].(string) {
		t.Fatalf("got %v, want public URL", m["url"])
	}

	b, _ := json.Marshal(doc)
	r := httptest.NewRequest("POST", "https://public.example/api/artifacts", bytes.NewReader(b))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer agent")
	w := httptest.NewRecorder()
	a.routes("").ServeHTTP(w, r)
	var uploaded struct{ ID, URL string }
	if w.Code != 201 || json.Unmarshal(w.Body.Bytes(), &uploaded) != nil ||
		uploaded.URL != "https://public.example/#"+uploaded.ID {
		t.Fatalf("unexpected upload response: %d %s", w.Code, w.Body.String())
	}

	a.public = ""
	fallback, err := a.save("", doc)
	if err != nil {
		t.Fatal(err)
	}
	fm := fallback.(M)
	if fm["url"] != "https://private.example/#"+fm["id"].(string) {
		t.Fatalf("got %v, want owner URL fallback", fm["url"])
	}
}
