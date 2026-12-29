package main

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"html/template"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/time/rate"
	_ "modernc.org/sqlite"
)

//go:embed public/theme.css
var theme string

//go:embed public/index.html
var indexHTML string

type M = map[string]any

type App struct {
	db                           *sql.DB
	owner, public, master, agent string
	mu                           sync.Mutex
	sessions                     map[string]time.Time
	limits                       map[string]*rate.Limiter
}

func token() string {
	var b [32]byte
	rand.Read(b[:])
	return base64.RawURLEncoding.EncodeToString(b[:])
}

func equal(a, b string) bool {
	x, y := sha256.Sum256([]byte(a)), sha256.Sum256([]byte(b))
	return subtle.ConstantTimeCompare(x[:], y[:]) == 1
}

func database(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`
    PRAGMA journal_mode = WAL;
    PRAGMA foreign_keys = ON;

    CREATE TABLE IF NOT EXISTS artifacts (
        id TEXT PRIMARY KEY,
        title TEXT,
        format TEXT,
        content TEXT,
        updated INTEGER
    );

    CREATE TABLE IF NOT EXISTS shares (
        id TEXT PRIMARY KEY,
        artifact TEXT REFERENCES artifacts(id) ON DELETE CASCADE,
        hash TEXT,
        expires INTEGER,
        cap INTEGER,
        views INTEGER DEFAULT 0,
        snapshot TEXT
    );

    CREATE INDEX IF NOT EXISTS byArtifact ON shares(artifact);
    CREATE INDEX IF NOT EXISTS recent ON artifacts(updated DESC);
`)
	return db, err
}

func reply(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func fail(w http.ResponseWriter, status int, msg string) {
	reply(w, status, M{"error": msg})
}

func decode(w http.ResponseWriter, r *http.Request, d any) bool {
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(d) != nil {
		fail(w, 400, "Invalid request.")
		return false
	}
	return true
}

func trouble(w http.ResponseWriter, err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, 404, "Artifact not found.")
	} else {
		log.Print(err)
		fail(w, 500, "Storage error.")
	}
	return true
}

func (a *App) allow(r *http.Request) bool {
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	if ip == "127.0.0.1" {
		if h := r.Header.Get("CF-Connecting-IP"); r.Host == strings.TrimPrefix(a.public, "https://") && net.ParseIP(h) != nil {
			ip = h
		} else if h := r.Header.Get("Tailscale-User-Login"); h != "" {
			ip = h
		}
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	if a.limits[ip] == nil {
		if len(a.limits) > 10000 {
			for k, l := range a.limits {
				if l.Tokens() >= 25 {
					delete(a.limits, k)
				}
			}
			if len(a.limits) > 10000 {
				return false
			}
		}
		a.limits[ip] = rate.NewLimiter(rate.Every(3*time.Second), 25)
	}
	return a.limits[ip].Allow()
}

const cookie = "__Host-folio"

func (a *App) login(w http.ResponseWriter, r *http.Request) {
	var in struct{ Password string }
	if !decode(w, r, &in) {
		return
	}
	if !equal(in.Password, a.master) {
		fail(w, 401, "Incorrect password.")
		return
	}
	key := token()

	a.mu.Lock()
	for k, end := range a.sessions {
		if time.Now().After(end) {
			delete(a.sessions, k)
		}
	}
	a.sessions[key] = time.Now().Add(12 * time.Hour)
	a.mu.Unlock()
	http.SetCookie(w, &http.Cookie{
		Name:     cookie,
		Value:    key,
		HttpOnly: true,
		Secure:   true,
		Path:     "/",
		MaxAge:   43200,
		SameSite: http.SameSiteStrictMode,
	})
	reply(w, 200, M{})
}

var md = goldmark.New(goldmark.WithExtensions(extension.GFM))

const frameScript = `<script>` +
	`document.addEventListener("click",e=>{` +
	`if(e.defaultPrevented||e.button!==0||e.metaKey||e.ctrlKey||e.shiftKey||e.altKey)return;` +
	`const a=e.target instanceof Element&&e.target.closest("a[href^='#']");` +
	`if(!a)return;` +
	`e.preventDefault();` +
	`let id=a.getAttribute("href").slice(1);` +
	`try{id=decodeURIComponent(id)}catch{}` +
	`const t=id&&(document.getElementById(id)||document.getElementsByName(id)[0]);` +
	`if(t)t.scrollIntoView();else if(!id||id.toLowerCase()==="top")scrollTo(0,0);` +
	`});` +
	`(()=>{` +
	`const copy=s=>{` +
	`const t=document.createElement("textarea");` +
	`t.value=String(s);t.readOnly=true;` +
	`t.style.cssText="position:fixed;left:-9999px;top:0;opacity:0";` +
	`const p=document.activeElement;` +
	`(document.body||document.documentElement).appendChild(t);` +
	`t.focus({preventScroll:true});t.select();t.setSelectionRange(0,t.value.length);` +
	`const ok=document.execCommand("copy");` +
	`t.remove();` +
	`if(p instanceof HTMLElement)p.focus({preventScroll:true});` +
	`if(!ok)throw new DOMException("Copy failed","NotAllowedError");` +
	`};` +
	`const c=navigator.clipboard;` +
	`if(c&&c.writeText){` +
	`const w=c.writeText.bind(c);` +
	`try{Object.defineProperty(c,"writeText",{configurable:true,value:s=>w(s).catch(()=>copy(s))})}catch{}` +
	`}else{` +
	`try{Object.defineProperty(navigator,"clipboard",{configurable:true,value:{writeText:s=>Promise.resolve().then(()=>copy(s))}})}catch{}` +
	`}` +
	`})();` +
	`</script>`

func preview(d Document) M {
	content := d.Content
	if d.Format == "markdown" {
		var b bytes.Buffer
		md.Convert([]byte(content), &b)
		content = "<article>" + b.String() + "</article>"
	}
	return M{
		"title": d.Title,
		"html": `<!doctype html>` +
			`<meta charset=utf-8>` +
			`<meta name="viewport" content="width=device-width, initial-scale=1">` +
			`<meta http-equiv="Content-Security-Policy" content="` +
			`default-src 'none'; ` +
			`style-src 'unsafe-inline'; ` +
			`script-src 'unsafe-inline'; ` +
			`img-src data: blob:; ` +
			`font-src data:; ` +
			`media-src data: blob:; ` +
			`form-action 'none'; ` +
			`base-uri 'none'">` +
			`<style>` + theme + `</style>` + frameScript + content,
	}
}

func version(d Document) string {
	b, _ := json.Marshal(d)
	sum := sha256.Sum256(b)
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func (a *App) share(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Artifact, Password, Version string
		Expires, Cap                *int64
		Live                        bool
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Expires != nil && *in.Expires <= time.Now().UnixMilli() || in.Cap != nil && *in.Cap <= 0 {
		fail(w, 400, "Choose a future deadline and a positive view limit.")
		return
	}

	var hash, snapshot *string
	if in.Password != "" {
		b, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
		if err != nil {
			fail(w, 400, "Use at most 72 bytes for the guest password.")
			return
		}
		v := string(b)
		hash = &v
	}
	d, err := a.get(in.Artifact)
	if trouble(w, err) {
		return
	}
	if !in.Live && version(d) != in.Version {
		fail(w, 409, "An agent edited this artifact. Reload and review the changes before sharing a copy.")
		return
	}
	if !in.Live {
		b, _ := json.Marshal(d)
		v := string(b)
		snapshot = &v
	}

	id := token()
	_, err = a.db.Exec(
		"INSERT INTO shares(id,artifact,hash,expires,cap,snapshot) VALUES(?,?,?,?,?,?)",
		id, in.Artifact, hash, in.Expires, in.Cap, snapshot,
	)
	if !trouble(w, err) {
		reply(w, 200, M{"id": id})
	}
}

func (a *App) open(w http.ResponseWriter, r *http.Request) {
	var in struct{ ID, Password string }
	if !decode(w, r, &in) {
		return
	}

	const valid = " WHERE id=? AND (expires IS NULL OR expires>?) AND (cap IS NULL OR views<cap)"
	gone := func(err error) bool {
		if errors.Is(err, sql.ErrNoRows) {
			fail(w, 410, "This link has expired or been revoked.")
			return true
		}
		return trouble(w, err)
	}

	var hash *string
	if gone(a.db.QueryRow("SELECT hash FROM shares"+valid, in.ID, time.Now().UnixMilli()).Scan(&hash)) {
		return
	}
	if hash != nil && (len(in.Password) == 0 || len(in.Password) > 72 ||
		bcrypt.CompareHashAndPassword([]byte(*hash), []byte(in.Password)) != nil) {
		fail(w, 401, "Incorrect password.")
		return
	}

	var snapshot *string
	var id string
	// Recheck both limits after password verification and claim the view in the same statement.
	if gone(a.db.QueryRow(
		"UPDATE shares SET views=views+1"+valid+" RETURNING artifact,snapshot",
		in.ID, time.Now().UnixMilli(),
	).Scan(&id, &snapshot)) {
		return
	}

	var d Document
	var err error
	if snapshot != nil {
		err = json.Unmarshal([]byte(*snapshot), &d)
	} else {
		d, err = a.get(id)
	}
	if !trouble(w, err) {
		reply(w, 200, preview(d))
	}
}

func (a *App) artifact(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	d, err := a.get(id)
	if trouble(w, err) {
		return
	}

	out := preview(d)
	out["version"] = version(d)
	out["base"] = a.public
	reply(w, 200, out)
}

func (a *App) links(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	rows, err := a.db.Query(`
    SELECT id, expires, cap, views, hash IS NOT NULL, snapshot IS NULL
    FROM shares
    WHERE artifact = ?
    ORDER BY rowid DESC
`, id)
	if trouble(w, err) {
		return
	}
	defer rows.Close()

	links := []M{}
	for rows.Next() {
		var key string
		var expires, cap *int64
		var views int
		var locked, live bool
		if trouble(w, rows.Scan(&key, &expires, &cap, &views, &locked, &live)) {
			return
		}
		links = append(links, M{
			"id":      key,
			"expires": expires,
			"cap":     cap,
			"views":   views,
			"locked":  locked,
			"live":    live,
		})
	}
	if trouble(w, rows.Err()) {
		return
	}
	rows.Close()
	reply(w, 200, links)
}

func (a *App) routes(lan string) http.Handler {
	a.sessions = map[string]time.Time{}
	a.limits = map[string]*rate.Limiter{}
	mux := http.NewServeMux()
	agents := a.agents()

	for _, path := range []string{"GET /healtz", "GET /healthz"} {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			var n int
			if err := a.db.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM artifacts)").Scan(&n); err != nil {
				fail(w, 503, "Storage unavailable.")
				return
			}
			reply(w, 200, M{"status": "ok"})
		})
	}

	agentOnly := func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if !equal(r.Header.Get("Authorization"), "Bearer "+a.agent) {
				fail(w, 401, "Agent token required.")
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, 26<<20)
			next(w, r)
		}
	}

	mux.HandleFunc("/mcp", agentOnly(agents.ServeHTTP))

	mux.HandleFunc("POST /api/artifacts", agentOnly(func(w http.ResponseWriter, r *http.Request) {
		var doc Document
		if err := json.NewDecoder(r.Body).Decode(&doc); err != nil {
			fail(w, 400, "Invalid document.")
			return
		}
		result, err := a.save("", doc)
		if errors.Is(err, errInvalidDocument) {
			fail(w, 400, err.Error())
			return
		}
		if !trouble(w, err) {
			reply(w, 201, result)
		}
	}))

	index := template.Must(template.New("index").Parse(indexHTML))
	page := func(title, description string) http.HandlerFunc {
		var html bytes.Buffer
		err := index.Execute(&html, M{
			"Title":       title,
			"Description": description,
			"Image":       a.public + "/social.png",
		})
		if err != nil {
			panic(err)
		}
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Write(html.Bytes())
		}
	}

	mux.HandleFunc("GET /{$}", page(
		"Folio · Private artifact library",
		"Publish HTML and Markdown with the Folio CLI or an MCP agent. Share private artifacts with expiring guest links.",
	))
	mux.HandleFunc("GET /s", page(
		"Shared artifact · Folio",
		"Open an artifact shared with you through Folio.",
	))

	for _, name := range []string{
		"app.js", "app.css", "theme.css",
		"favicon.ico", "favicon.svg", "apple-touch-icon.png", "social.png",
	} {
		mux.HandleFunc("GET /"+name, func(w http.ResponseWriter, r *http.Request) {
			http.ServeFile(w, r, "public/"+name)
		})
	}

	for _, font := range []string{"geist"} {
		mux.HandleFunc("GET /"+font+".woff2", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "public,max-age=604800")
			http.ServeFile(w, r, "node_modules/@fontsource-variable/"+font+"/files/"+font+"-latin-wght-normal.woff2")
		})
	}

	mux.HandleFunc("POST /login", a.login)
	mux.HandleFunc("POST /open", a.open)

	private := http.NewServeMux()

	private.HandleFunc("GET /library", func(w http.ResponseWriter, r *http.Request) {
		items, err := a.list(-1, 0)
		if !trouble(w, err) {
			reply(w, 200, items)
		}
	})

	private.HandleFunc("GET /artifact/{id}", a.artifact)
	private.HandleFunc("GET /links/{id}", a.links)
	private.HandleFunc("POST /share", a.share)

	for _, table := range []string{"artifact", "share"} {
		private.HandleFunc("DELETE /"+table+"/{id}", func(w http.ResponseWriter, r *http.Request) {
			_, err := a.db.Exec("DELETE FROM "+table+"s WHERE id=?", r.PathValue("id"))
			if !trouble(w, err) {
				reply(w, 200, M{})
			}
		})
	}

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(cookie)
		if err != nil {
			fail(w, 401, "Sign in to continue.")
			return
		}
		a.mu.Lock()
		valid := time.Now().Before(a.sessions[c.Value])
		logout := r.Method == "POST" && r.URL.Path == "/logout"
		if logout {
			delete(a.sessions, c.Value)
		}
		a.mu.Unlock()
		if !valid {
			fail(w, 401, "Sign in to continue.")
			return
		}
		if logout {
			reply(w, 200, M{})
			return
		}
		private.ServeHTTP(w, r)
	})

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "private,no-store")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Content-Security-Policy",
			"default-src 'none'; "+
				"script-src 'self' 'unsafe-inline'; "+
				"style-src 'self' 'unsafe-inline'; "+
				"img-src 'self' data: blob:; "+
				"font-src 'self' data:; "+
				"connect-src 'self'; "+
				"frame-src 'self'; "+
				"frame-ancestors 'none'; "+
				"base-uri 'none'; "+
				"form-action 'self'; "+
				"media-src data: blob:",
		)

		origin := "https://" + r.Host
		if origin != a.owner && origin != a.public &&
			origin != "https://"+lan+":4546" &&
			r.Host != "127.0.0.1:4545" && r.Host != "localhost:4545" {
			fail(w, 403, "Unknown host.")
			return
		}
		if o := r.Header.Get("Origin"); o != "" && o != origin {
			fail(w, 403, "Unknown origin.")
			return
		}
		if r.Method == "POST" && strings.Split(r.Header.Get("Content-Type"), ";")[0] != "application/json" {
			fail(w, 415, "Expected JSON.")
			return
		}
		if (r.URL.Path == "/login" || r.URL.Path == "/open") && !a.allow(r) {
			fail(w, 429, "Too many requests. Try again in a minute.")
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "stdio" {
		if err := bridge(); err != nil {
			log.Fatal(err)
		}
		return
	}

	a := App{
		owner:  os.Getenv("OWNER_URL"),
		public: os.Getenv("PUBLIC_URL"),
		master: os.Getenv("MASTER_PASSWORD"),
		agent:  os.Getenv("AGENT_TOKEN"),
	}
	if a.master == "" || a.agent == "" || a.agent == a.master || a.owner == "" || os.Getenv("DB") == "" {
		log.Fatal("Set MASTER_PASSWORD, separate AGENT_TOKEN, OWNER_URL and DB")
	}
	if a.public == "" {
		a.public = a.owner
	}

	db, err := database(os.Getenv("DB"))
	if err != nil {
		log.Fatal(err)
	}

	a.db = db
	lan := os.Getenv("LAN_IP")
	handler := a.routes(lan)
	server := func(addr string) *http.Server {
		return &http.Server{
			Addr:              addr,
			Handler:           handler,
			ReadHeaderTimeout: 5 * time.Second,
			ReadTimeout:       30 * time.Second,
			WriteTimeout:      45 * time.Second,
			IdleTimeout:       90 * time.Second,
		}
	}

	if lan != "" {
		go func() {
			dir := os.Getenv("TLS_DIR")
			for {
				err := server(lan+":4546").ListenAndServeTLS(dir+"/cert.pem", dir+"/key.pem")
				log.Print(err)
				time.Sleep(time.Minute)
			}
		}()
	}

	log.Fatal(server("127.0.0.1:4545").ListenAndServe())
}
