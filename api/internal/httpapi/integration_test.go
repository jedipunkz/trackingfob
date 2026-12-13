package httpapi_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jedipunkz/trackingfob/api/internal/auth"
	"github.com/jedipunkz/trackingfob/api/internal/db"
	"github.com/jedipunkz/trackingfob/api/internal/feed"
	"github.com/jedipunkz/trackingfob/api/internal/httpapi"
	"github.com/jedipunkz/trackingfob/api/internal/safehttp"
	"github.com/jedipunkz/trackingfob/api/internal/testdb"
)

type env struct {
	t     *testing.T
	pool  *pgxpool.Pool
	srv   *httptest.Server
	feeds *httptest.Server
	now   atomic.Pointer[time.Time]
}

func newEnv(t *testing.T) *env {
	t.Helper()
	pool := testdb.New(t)
	_, key, _ := ed25519.GenerateKey(rand.Reader)
	logger := slog.New(slog.DiscardHandler)
	e := &env{t: t, pool: pool}
	fs := &feed.Service{
		Client:        safehttp.New(safehttp.Options{Version: "test", AllowPrivateNetworks: true}),
		Pool:          pool,
		Sanitizer:     feed.NewSanitizer(),
		RetentionDays: 180,
		Logger:        logger,
	}
	h := httpapi.NewHandler("test", httpapi.Deps{
		Pool: pool, Keys: auth.NewKeySet(key), Feeds: fs, Logger: logger,
		AuthRateLimit:      1000,
		CORSAllowedOrigins: []string{"chrome-extension://abc"},
		Now: func() time.Time {
			if p := e.now.Load(); p != nil {
				return *p
			}
			return time.Now()
		},
	})
	e.srv = httptest.NewServer(h)
	t.Cleanup(e.srv.Close)
	e.feeds = httptest.NewServer(feedMux())
	t.Cleanup(e.feeds.Close)
	return e
}

// feedMux serves test feeds and HTML pages.
func feedMux() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/feed.xml", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		var items strings.Builder
		base := time.Now().UTC().Add(-time.Hour)
		for i := range 5 {
			fmt.Fprintf(&items, `<item><title>Post %d</title><link>/posts/%d</link><guid>post-%d</guid><pubDate>%s</pubDate>
<description>&lt;p&gt;Body %d &lt;a href="https://other.example/x"&gt;x&lt;/a&gt;&lt;script&gt;alert(1)&lt;/script&gt;&lt;/p&gt;</description></item>`,
				i, i, i, base.Add(time.Duration(i)*time.Minute).Format(time.RFC1123Z), i)
		}
		fmt.Fprintf(w, `<?xml version="1.0"?><rss version="2.0"><channel><title>Test Feed</title><link>https://site.example/</link>%s</channel></rss>`, items.String())
	})
	mux.HandleFunc("/atom.xml", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, `<?xml version="1.0"?><feed xmlns="http://www.w3.org/2005/Atom"><title>Atom Feed</title>
<entry><title>A1</title><id>urn:a1</id><updated>%s</updated><link href="https://atom.example/a1"/></entry></feed>`,
			time.Now().UTC().Format(time.RFC3339))
	})
	mux.HandleFunc("/page", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `<html><head><link rel="alternate" type="application/atom+xml" href="/atom.xml"></head><body>hi</body></html>`)
	})
	mux.HandleFunc("/multi", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `<html><head><link rel="alternate" type="application/atom+xml" href="/atom.xml">
<link rel="alternate" type="application/rss+xml" href="/feed.xml"></head><body></body></html>`)
	})
	mux.HandleFunc("/nofeed", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `<html><head></head><body>nothing</body></html>`)
	})
	return mux
}

type resp struct {
	status int
	body   []byte
	header http.Header
}

func (r resp) json(t *testing.T) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(r.body, &m); err != nil {
		t.Fatalf("response is not a JSON object: %v: %s", err, r.body)
	}
	return m
}

func (e *env) do(method, path, token string, body any) resp {
	e.t.Helper()
	var rd io.Reader
	ctype := "application/json"
	switch b := body.(type) {
	case nil:
	case string:
		rd = strings.NewReader(b)
	case []byte:
		rd = bytes.NewReader(b)
		ctype = "text/x-opml"
	default:
		j, _ := json.Marshal(b)
		rd = bytes.NewReader(j)
	}
	req, _ := http.NewRequest(method, e.srv.URL+"/api/v1"+path, rd)
	if rd != nil {
		req.Header.Set("Content-Type", ctype)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return resp{status: res.StatusCode, body: b, header: res.Header}
}

func (e *env) must(want int, r resp) resp {
	e.t.Helper()
	if r.status != want {
		e.t.Fatalf("status = %d, want %d: %s", r.status, want, r.body)
	}
	return r
}

func errCode(t *testing.T, r resp) string {
	t.Helper()
	m := r.json(t)
	eo, ok := m["error"].(map[string]any)
	if !ok {
		t.Fatalf("no error object: %s", r.body)
	}
	return eo["code"].(string)
}

const adminPassword = "admin-password-123"

func (e *env) createAdmin(email string) {
	e.t.Helper()
	h, _ := auth.HashPassword(adminPassword)
	if _, err := db.New(e.pool).CreateUser(context.Background(), db.CreateUserParams{Email: email, PasswordHash: h, IsAdmin: true}); err != nil {
		e.t.Fatal(err)
	}
}

type tokens struct {
	Access, Refresh, UserID string
}

func (e *env) login(email, pw string) tokens {
	e.t.Helper()
	m := e.must(200, e.do("POST", "/auth/login", "", map[string]any{"email": email, "password": pw})).json(e.t)
	return tokens{Access: m["access_token"].(string), Refresh: m["refresh_token"].(string), UserID: m["user"].(map[string]any)["id"].(string)}
}

// registerUser issues an invite as admin and registers a new user.
func (e *env) registerUser(admin tokens, email string) tokens {
	e.t.Helper()
	inv := e.must(201, e.do("POST", "/admin/invites", admin.Access, map[string]any{})).json(e.t)
	m := e.must(201, e.do("POST", "/auth/register", "", map[string]any{
		"email": email, "password": "user-password-123", "invite_code": inv["code"],
	})).json(e.t)
	return tokens{Access: m["access_token"].(string), Refresh: m["refresh_token"].(string), UserID: m["user"].(map[string]any)["id"].(string)}
}

func TestAuthFlow(t *testing.T) {
	e := newEnv(t)
	e.createAdmin("admin@example.com")
	admin := e.login("ADMIN@example.com ", adminPassword)

	// Unauthenticated access.
	r := e.must(401, e.do("GET", "/me", "", nil))
	if errCode(t, r) != "unauthorized" {
		t.Fatalf("code = %s", r.body)
	}
	e.must(401, e.do("GET", "/me", "garbage", nil))

	me := e.must(200, e.do("GET", "/me", admin.Access, nil)).json(t)
	if me["email"] != "admin@example.com" || me["is_admin"] != true || me["mastodon_instance"] != nil || me["discovery_enabled"] != true {
		t.Fatalf("me = %v", me)
	}

	// Invite bound to an email.
	inv := e.must(201, e.do("POST", "/admin/invites", admin.Access, map[string]any{"email": "Bob@Example.com"})).json(t)
	code := inv["code"].(string)
	invite := inv["invite"].(map[string]any)
	if invite["status"] != "active" || invite["email"] != "bob@example.com" || invite["used_at"] != nil {
		t.Fatalf("invite = %v", invite)
	}
	// Wrong email for a bound invite.
	r = e.must(422, e.do("POST", "/auth/register", "", map[string]any{"email": "eve@example.com", "password": "user-password-123", "invite_code": code}))
	if errCode(t, r) != "unprocessable_entity" {
		t.Fatal(string(r.body))
	}
	// Short password.
	e.must(422, e.do("POST", "/auth/register", "", map[string]any{"email": "bob@example.com", "password": "short", "invite_code": code}))
	// Unknown code.
	e.must(422, e.do("POST", "/auth/register", "", map[string]any{"email": "bob@example.com", "password": "user-password-123", "invite_code": "AAAA"}))
	// Success, code typed in lower case with hyphens.
	bob := e.must(201, e.do("POST", "/auth/register", "", map[string]any{
		"email": "bob@example.com", "password": "user-password-123", "invite_code": strings.ToLower(code[:5]) + "-" + code[5:],
	})).json(t)
	if bob["user"].(map[string]any)["is_admin"] != false || bob["refresh_token"] == "" {
		t.Fatalf("register = %v", bob)
	}
	// Single use.
	r = e.must(409, e.do("POST", "/auth/register", "", map[string]any{"email": "bob2@example.com", "password": "user-password-123", "invite_code": code}))
	if errCode(t, r) != "conflict" {
		t.Fatal(string(r.body))
	}
	bobTok := tokens{Access: bob["access_token"].(string), Refresh: bob["refresh_token"].(string)}

	// Non-admin cannot use admin APIs.
	if errCode(t, e.must(403, e.do("GET", "/admin/invites", bobTok.Access, nil))) != "forbidden" {
		t.Fatal("want forbidden")
	}
	list := e.must(200, e.do("GET", "/admin/invites", admin.Access, nil)).json(t)["items"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["status"] != "used" || list[0].(map[string]any)["used_by_email"] != "bob@example.com" {
		t.Fatalf("invites = %v", list)
	}
	usedID := list[0].(map[string]any)["id"].(string)
	e.must(409, e.do("DELETE", "/admin/invites/"+usedID, admin.Access, nil))
	fresh := e.must(201, e.do("POST", "/admin/invites", admin.Access, nil)).json(t)["invite"].(map[string]any)
	e.must(204, e.do("DELETE", "/admin/invites/"+fresh["id"].(string), admin.Access, nil))
	e.must(404, e.do("DELETE", "/admin/invites/"+fresh["id"].(string), admin.Access, nil))

	// Refresh rotation.
	r1 := e.must(200, e.do("POST", "/auth/refresh", "", map[string]any{"refresh_token": bobTok.Refresh})).json(t)
	newRefresh := r1["refresh_token"].(string)
	if newRefresh == bobTok.Refresh {
		t.Fatal("refresh token not rotated")
	}
	// Reusing the old token revokes the whole family, including the new one.
	e.must(401, e.do("POST", "/auth/refresh", "", map[string]any{"refresh_token": bobTok.Refresh}))
	e.must(401, e.do("POST", "/auth/refresh", "", map[string]any{"refresh_token": newRefresh}))

	// Logout revokes the token.
	bt := e.login("bob@example.com", "user-password-123")
	e.must(204, e.do("POST", "/auth/logout", bt.Access, map[string]any{"refresh_token": bt.Refresh}))
	e.must(401, e.do("POST", "/auth/refresh", "", map[string]any{"refresh_token": bt.Refresh}))

	// Password change revokes every refresh token.
	bt = e.login("bob@example.com", "user-password-123")
	e.must(422, e.do("PUT", "/me/password", bt.Access, map[string]any{"current_password": "nope-nope-nope", "new_password": "new-password-456"}))
	e.must(204, e.do("PUT", "/me/password", bt.Access, map[string]any{"current_password": "user-password-123", "new_password": "new-password-456"}))
	e.must(401, e.do("POST", "/auth/refresh", "", map[string]any{"refresh_token": bt.Refresh}))
	e.must(401, e.do("POST", "/auth/login", "", map[string]any{"email": "bob@example.com", "password": "user-password-123"}))
	bt = e.login("bob@example.com", "new-password-456")

	// Unknown email and wrong password give the same error.
	a := e.must(401, e.do("POST", "/auth/login", "", map[string]any{"email": "nobody@example.com", "password": "whatever-password"}))
	b := e.must(401, e.do("POST", "/auth/login", "", map[string]any{"email": "bob@example.com", "password": "whatever-password"}))
	if string(a.body) != string(b.body) {
		t.Fatalf("login errors differ: %s vs %s", a.body, b.body)
	}
	// Lockout after 10 consecutive failures (one failure above).
	for range 9 {
		e.must(401, e.do("POST", "/auth/login", "", map[string]any{"email": "bob@example.com", "password": "whatever-password"}))
	}
	r = e.must(423, e.do("POST", "/auth/login", "", map[string]any{"email": "bob@example.com", "password": "new-password-456"}))
	if errCode(t, r) != "locked" {
		t.Fatal(string(r.body))
	}
	// After 15 minutes the account unlocks.
	later := time.Now().Add(16 * time.Minute)
	e.now.Store(&later)
	e.login("bob@example.com", "new-password-456")
	e.now.Store(nil)

	// PATCH /me
	u := e.must(200, e.do("PATCH", "/me", bt.Access, map[string]any{"external_search_enabled": true, "mastodon_instance": "MSTDN.jp"})).json(t)
	if u["external_search_enabled"] != true || u["mastodon_instance"] != "mstdn.jp" || u["discovery_enabled"] != true {
		t.Fatalf("patch me = %v", u)
	}
	for _, bad := range []string{"https://mstdn.jp", "mstdn.jp/path", "127.0.0.1", "localhost", "a b.jp"} {
		e.must(422, e.do("PATCH", "/me", bt.Access, map[string]any{"mastodon_instance": bad}))
	}
	u = e.must(200, e.do("PATCH", "/me", bt.Access, map[string]any{"mastodon_instance": ""})).json(t)
	if u["mastodon_instance"] != nil || u["external_search_enabled"] != true {
		t.Fatalf("patch me clear = %v", u)
	}
}

func TestErrorFormat(t *testing.T) {
	e := newEnv(t)
	e.createAdmin("admin@example.com")
	admin := e.login("admin@example.com", adminPassword)

	r := e.must(400, e.do("POST", "/folders", admin.Access, "{not json"))
	if errCode(t, r) != "bad_request" {
		t.Fatal(string(r.body))
	}
	r = e.must(422, e.do("POST", "/folders", admin.Access, map[string]any{"nope": 1}))
	m := r.json(t)["error"].(map[string]any)
	if m["code"] != "unprocessable_entity" || len(m["details"].([]any)) == 0 {
		t.Fatalf("validation error = %s", r.body)
	}
	r = e.must(400, e.do("GET", "/entries?cursor=***", admin.Access, nil))
	if errCode(t, r) != "bad_request" {
		t.Fatal(string(r.body))
	}
	e.must(422, e.do("GET", "/entries?limit=1000", admin.Access, nil))
	if errCode(t, e.must(404, e.do("GET", "/no-such-endpoint", admin.Access, nil))) != "not_found" {
		t.Fatal("unknown path")
	}
	r = e.must(404, e.do("GET", "/entries/999999", admin.Access, nil))
	if errCode(t, r) != "not_found" {
		t.Fatal(string(r.body))
	}
	// No $schema in responses.
	if strings.Contains(string(e.must(200, e.do("GET", "/me", admin.Access, nil)).body), "$schema") {
		t.Fatal("$schema present")
	}
	// CORS preflight for the extension.
	req, _ := http.NewRequest("OPTIONS", e.srv.URL+"/api/v1/me", nil)
	req.Header.Set("Origin", "chrome-extension://abc")
	req.Header.Set("Access-Control-Request-Method", "GET")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 204 || res.Header.Get("Access-Control-Allow-Origin") != "chrome-extension://abc" {
		t.Fatalf("preflight = %d %v", res.StatusCode, res.Header)
	}
}

func TestReaderFlow(t *testing.T) {
	e := newEnv(t)
	e.createAdmin("admin@example.com")
	admin := e.login("admin@example.com", adminPassword)
	user := e.registerUser(admin, "carol@example.com")
	other := e.registerUser(admin, "dave@example.com")
	tok := user.Access

	// Folders.
	tech := e.must(201, e.do("POST", "/folders", tok, map[string]any{"name": "Tech"})).json(t)
	news := e.must(201, e.do("POST", "/folders", tok, map[string]any{"name": "News"})).json(t)
	if tech["sort_order"].(float64) != 0 || news["sort_order"].(float64) != 1 || tech["unread_count"].(float64) != 0 {
		t.Fatalf("folders = %v %v", tech, news)
	}
	e.must(409, e.do("POST", "/folders", tok, map[string]any{"name": "Tech"}))
	e.must(422, e.do("POST", "/folders", tok, map[string]any{"name": "   "}))
	e.must(200, e.do("PATCH", "/folders/"+news["id"].(string), tok, map[string]any{"name": "World"}))
	e.must(404, e.do("PATCH", "/folders/"+news["id"].(string), other.Access, map[string]any{"name": "Hijack"}))
	e.must(422, e.do("PUT", "/folders/order", tok, map[string]any{"folder_ids": []string{tech["id"].(string)}}))
	e.must(204, e.do("PUT", "/folders/order", tok, map[string]any{"folder_ids": []string{news["id"].(string), tech["id"].(string)}}))
	fl := e.must(200, e.do("GET", "/folders", tok, nil)).json(t)["items"].([]any)
	if fl[0].(map[string]any)["name"] != "World" || fl[1].(map[string]any)["name"] != "Tech" {
		t.Fatalf("folder order = %v", fl)
	}

	// Subscriptions.
	r := e.must(409, e.do("POST", "/subscriptions", tok, map[string]any{"url": e.feeds.URL + "/multi"}))
	if d := r.json(t)["error"].(map[string]any)["details"].([]any); len(d) != 2 {
		t.Fatalf("details = %v", d)
	}
	e.must(422, e.do("POST", "/subscriptions", tok, map[string]any{"url": e.feeds.URL + "/nofeed"}))
	e.must(422, e.do("POST", "/subscriptions", tok, map[string]any{"url": e.feeds.URL + "/missing"}))
	e.must(422, e.do("POST", "/subscriptions", tok, map[string]any{"url": "ftp://example.com/"}))
	e.must(404, e.do("POST", "/subscriptions", tok, map[string]any{"url": e.feeds.URL + "/feed.xml", "folder_id": "0190d1a6-0000-7000-8000-000000000000"}))
	sub := e.must(201, e.do("POST", "/subscriptions", tok, map[string]any{"url": e.feeds.URL + "/feed.xml", "folder_id": tech["id"]})).json(t)
	if sub["title"] != "Test Feed" || sub["unread_count"].(float64) != 5 || sub["folder_id"] != tech["id"] ||
		sub["site_url"] != "https://site.example/" || sub["last_fetched_at"] == nil || sub["last_error"] != nil || sub["title_override"] != nil {
		t.Fatalf("subscription = %v", sub)
	}
	if code := errCode(t, e.must(409, e.do("POST", "/subscriptions", tok, map[string]any{"url": e.feeds.URL + "/feed.xml"}))); code != "conflict" {
		t.Fatalf("already subscribed code = %s", code)
	}
	atom := e.must(201, e.do("POST", "/subscriptions", tok, map[string]any{"url": e.feeds.URL + "/page", "title_override": "My Atom"})).json(t)
	if atom["title"] != "My Atom" || atom["folder_id"] != nil || atom["feed_url"] != e.feeds.URL+"/atom.xml" {
		t.Fatalf("atom subscription = %v", atom)
	}
	// Another user subscribing to the same feed shares the feed row.
	osub := e.must(201, e.do("POST", "/subscriptions", other.Access, map[string]any{"url": e.feeds.URL + "/feed.xml"})).json(t)
	if osub["feed_id"] != sub["feed_id"] {
		t.Fatal("feed not shared")
	}
	// Other users cannot see or modify the subscription.
	e.must(404, e.do("PATCH", "/subscriptions/"+sub["id"].(string), other.Access, map[string]any{"title_override": "x"}))
	e.must(404, e.do("DELETE", "/subscriptions/"+sub["id"].(string), other.Access, nil))

	// PATCH: rename, move to unfiled, clear title.
	p := e.must(200, e.do("PATCH", "/subscriptions/"+atom["id"].(string), tok, map[string]any{"title_override": "", "folder_id": news["id"]})).json(t)
	if p["title"] != "Atom Feed" || p["title_override"] != nil || p["folder_id"] != news["id"] {
		t.Fatalf("patched = %v", p)
	}
	p = e.must(200, e.do("PATCH", "/subscriptions/"+atom["id"].(string), tok, map[string]any{"folder_id": ""})).json(t)
	if p["folder_id"] != nil {
		t.Fatalf("patched = %v", p)
	}
	e.must(204, e.do("PUT", "/folders/none/subscriptions/order", tok, map[string]any{"subscription_ids": []string{atom["id"].(string)}}))
	e.must(422, e.do("PUT", "/folders/"+tech["id"].(string)+"/subscriptions/order", tok, map[string]any{"subscription_ids": []string{}}))
	e.must(204, e.do("PUT", "/folders/"+tech["id"].(string)+"/subscriptions/order", tok, map[string]any{"subscription_ids": []string{sub["id"].(string)}}))

	// Menu.
	menu := e.must(200, e.do("GET", "/menu", tok, nil)).json(t)
	if menu["all_unread"].(float64) != 6 || menu["starred_count"].(float64) != 0 || menu["recommendations_new"].(float64) != 0 {
		t.Fatalf("menu = %v", menu)
	}
	folders := menu["folders"].([]any)
	if len(folders) != 2 || folders[1].(map[string]any)["unread_count"].(float64) != 5 ||
		len(folders[1].(map[string]any)["subscriptions"].([]any)) != 1 ||
		menu["unfiled"].(map[string]any)["unread_count"].(float64) != 1 {
		t.Fatalf("menu folders = %v", menu)
	}
	ms := folders[1].(map[string]any)["subscriptions"].([]any)[0].(map[string]any)
	if ms["has_error"] != false || ms["title"] != "Test Feed" {
		t.Fatalf("menu subscription = %v", ms)
	}

	// Entries with keyset pagination.
	page1 := e.must(200, e.do("GET", "/entries?limit=4", tok, nil)).json(t)
	items := page1["items"].([]any)
	if len(items) != 4 || page1["next_cursor"] == nil {
		t.Fatalf("page1 = %v", page1)
	}
	first := items[0].(map[string]any)
	if first["title"] != "A1" && first["title"] != "Post 4" {
		t.Fatalf("order: first = %v", first["title"])
	}
	page2 := e.must(200, e.do("GET", "/entries?limit=4&cursor="+url.QueryEscape(page1["next_cursor"].(string)), tok, nil)).json(t)
	if len(page2["items"].([]any)) != 2 || page2["next_cursor"] != nil {
		t.Fatalf("page2 = %v", page2)
	}
	seen := map[float64]bool{}
	var prev time.Time
	for _, it := range append(items, page2["items"].([]any)...) {
		m := it.(map[string]any)
		id := m["id"].(float64)
		if seen[id] {
			t.Fatalf("duplicate entry %v", id)
		}
		seen[id] = true
		pt, _ := time.Parse(time.RFC3339, m["published_at"].(string))
		if !prev.IsZero() && pt.After(prev) {
			t.Fatal("entries not sorted by published_at desc")
		}
		prev = pt
	}
	feedEntries := e.must(200, e.do("GET", "/entries?feed_id="+sub["feed_id"].(string), tok, nil)).json(t)["items"].([]any)
	if len(feedEntries) != 5 {
		t.Fatalf("feed filter = %d", len(feedEntries))
	}
	e0 := feedEntries[0].(map[string]any)
	if e0["subscription_id"] != sub["id"] || e0["feed_title"] != "Test Feed" || e0["is_read"] != false || e0["author"] != nil {
		t.Fatalf("entry = %v", e0)
	}
	if n := len(e.must(200, e.do("GET", "/entries?folder_id=none", tok, nil)).json(t)["items"].([]any)); n != 1 {
		t.Fatalf("unfiled entries = %d", n)
	}
	if n := len(e.must(200, e.do("GET", "/entries?folder_id="+tech["id"].(string), tok, nil)).json(t)["items"].([]any)); n != 5 {
		t.Fatalf("folder entries = %d", n)
	}
	entryID := int64(e0["id"].(float64))
	detail := e.must(200, e.do("GET", fmt.Sprintf("/entries/%d", entryID), tok, nil)).json(t)
	html, _ := detail["content_html"].(string)
	if !strings.Contains(html, "https://other.example/x") || strings.Contains(html, "<script") || !strings.Contains(html, "noopener") {
		t.Fatalf("content_html = %q", html)
	}
	// Another user without the subscription cannot read the entry.
	atomEntryID := int64(0)
	for _, it := range append(items, page2["items"].([]any)...) {
		if it.(map[string]any)["title"] == "A1" {
			atomEntryID = int64(it.(map[string]any)["id"].(float64))
		}
	}
	e.must(404, e.do("GET", fmt.Sprintf("/entries/%d", atomEntryID), other.Access, nil))

	// States.
	syncStart := time.Now().Add(-time.Minute).UTC().Format(time.RFC3339)
	e.must(204, e.do("PUT", "/entries/state", tok, map[string]any{"items": []map[string]any{
		{"entry_id": entryID, "is_read": true, "is_starred": true},
		{"entry_id": atomEntryID, "is_read": true},
		{"entry_id": 99999999, "is_read": true},
	}}))
	d := e.must(200, e.do("GET", fmt.Sprintf("/entries/%d", entryID), tok, nil)).json(t)
	if d["is_read"] != true || d["is_starred"] != true {
		t.Fatalf("state = %v", d)
	}
	// Unstar only; read stays.
	e.must(204, e.do("PUT", "/entries/state", tok, map[string]any{"items": []map[string]any{{"entry_id": entryID, "is_starred": false}}}))
	d = e.must(200, e.do("GET", fmt.Sprintf("/entries/%d", entryID), tok, nil)).json(t)
	if d["is_read"] != true || d["is_starred"] != false {
		t.Fatalf("state = %v", d)
	}
	e.must(204, e.do("PUT", "/entries/state", tok, map[string]any{"items": []map[string]any{{"entry_id": entryID, "is_starred": true}}}))
	if n := len(e.must(200, e.do("GET", "/entries?status=starred", tok, nil)).json(t)["items"].([]any)); n != 1 {
		t.Fatalf("starred = %d", n)
	}
	if n := len(e.must(200, e.do("GET", "/entries?status=all", tok, nil)).json(t)["items"].([]any)); n != 6 {
		t.Fatalf("all = %d", n)
	}
	if n := e.must(200, e.do("GET", "/unread-count", tok, nil)).json(t)["unread"].(float64); n != 4 {
		t.Fatalf("unread = %v", n)
	}
	// The other user's state is independent.
	if n := e.must(200, e.do("GET", "/unread-count", other.Access, nil)).json(t)["unread"].(float64); n != 5 {
		t.Fatalf("other unread = %v", n)
	}
	menu = e.must(200, e.do("GET", "/menu", tok, nil)).json(t)
	if menu["starred_count"].(float64) != 1 || menu["all_unread"].(float64) != 4 {
		t.Fatalf("menu after states = %v", menu)
	}

	// Sync.
	sy := e.must(200, e.do("GET", "/sync", tok, nil)).json(t)
	if len(sy["entries"].([]any)) != 6 || len(sy["subscriptions"].([]any)) != 2 || len(sy["folders"].([]any)) != 2 ||
		sy["has_more"] != false || sy["next_cursor"] != nil || len(sy["states"].([]any)) != 2 {
		t.Fatalf("initial sync = %s", sy)
	}
	sy = e.must(200, e.do("GET", "/sync?since="+url.QueryEscape(syncStart), tok, nil)).json(t)
	if len(sy["states"].([]any)) != 2 {
		t.Fatalf("delta sync states = %v", sy["states"])
	}
	future := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	sy = e.must(200, e.do("GET", "/sync?since="+url.QueryEscape(future), tok, nil)).json(t)
	if len(sy["entries"].([]any)) != 0 || len(sy["states"].([]any)) != 0 {
		t.Fatalf("future sync = %v", sy)
	}
	e.must(400, e.do("GET", "/sync?since=yesterday", tok, nil))

	// Mark all read in a folder, then everything.
	mr := e.must(200, e.do("POST", "/entries/mark-all-read", tok, map[string]any{"folder_id": tech["id"], "before": time.Now().Add(time.Minute).UTC().Format(time.RFC3339)})).json(t)
	if mr["updated"].(float64) != 4 {
		t.Fatalf("mark-all-read = %v", mr)
	}
	if n := e.must(200, e.do("GET", "/unread-count", tok, nil)).json(t)["unread"].(float64); n != 0 {
		t.Fatalf("unread after mark-all-read = %v", n)
	}
	e.must(422, e.do("POST", "/entries/mark-all-read", tok, map[string]any{"folder_id": "bogus", "before": time.Now().UTC().Format(time.RFC3339)}))

	// Delete folder: subscriptions become unfiled.
	e.must(204, e.do("DELETE", "/folders/"+tech["id"].(string), tok, nil))
	s2 := e.must(200, e.do("GET", "/subscriptions", tok, nil)).json(t)["items"].([]any)
	for _, s := range s2 {
		if s.(map[string]any)["folder_id"] != nil {
			t.Fatalf("subscription still in a folder: %v", s)
		}
	}
	e.must(204, e.do("DELETE", "/subscriptions/"+atom["id"].(string), tok, nil))
	e.must(404, e.do("DELETE", "/subscriptions/"+atom["id"].(string), tok, nil))
}

func TestOPML(t *testing.T) {
	e := newEnv(t)
	e.createAdmin("admin@example.com")
	tok := e.login("admin@example.com", adminPassword).Access
	e.must(201, e.do("POST", "/folders", tok, map[string]any{"name": "Tech"}))
	doc := `<?xml version="1.0"?><opml version="2.0"><head/><body>
<outline text="Tech"><outline text="Go" xmlUrl="https://go.dev/blog/feed.atom"/><outline text="Dup" xmlUrl="https://GO.dev/blog/feed.atom"/></outline>
<outline text="New Folder"><outline text="X" xmlUrl="https://x.example/rss"/></outline>
<outline text="Loose" xmlUrl="https://loose.example/feed"/>
<outline text="Bad" xmlUrl="javascript:alert(1)"/>
</body></opml>`
	r := e.must(200, e.do("POST", "/opml/import", tok, []byte(doc))).json(t)
	if r["imported"].(float64) != 3 || r["skipped"].(float64) != 1 || len(r["errors"].([]any)) != 1 {
		t.Fatalf("import = %v", r)
	}
	menu := e.must(200, e.do("GET", "/menu", tok, nil)).json(t)
	if len(menu["folders"].([]any)) != 2 || len(menu["unfiled"].(map[string]any)["subscriptions"].([]any)) != 1 {
		t.Fatalf("menu = %v", menu)
	}
	ex := e.must(200, e.do("GET", "/opml/export", tok, nil))
	if !strings.HasPrefix(ex.header.Get("Content-Type"), "text/x-opml") {
		t.Fatalf("content type = %q", ex.header.Get("Content-Type"))
	}
	s := string(ex.body)
	for _, want := range []string{`text="Tech"`, `xmlUrl="https://go.dev/blog/feed.atom"`, `text="New Folder"`, `xmlUrl="https://loose.example/feed"`} {
		if !strings.Contains(s, want) {
			t.Fatalf("export lacks %s: %s", want, s)
		}
	}
	// Round trip into a second account.
	admin := e.login("admin@example.com", adminPassword)
	u2 := e.registerUser(admin, "erin@example.com")
	r = e.must(200, e.do("POST", "/opml/import", u2.Access, ex.body)).json(t)
	if r["imported"].(float64) != 3 || r["skipped"].(float64) != 0 {
		t.Fatalf("round trip import = %v", r)
	}
	e.must(400, e.do("POST", "/opml/import", tok, []byte("not xml at all")))
	big := bytes.Repeat([]byte("a"), 3<<20)
	if code := errCode(t, e.must(413, e.do("POST", "/opml/import", tok, big))); code != "request_entity_too_large" {
		t.Fatal(code)
	}
}

func TestRecommendationsAndInterests(t *testing.T) {
	e := newEnv(t)
	e.createAdmin("admin@example.com")
	admin := e.login("admin@example.com", adminPassword)
	tok := admin.Access
	ctx := context.Background()
	q := db.New(e.pool)
	sub := e.must(201, e.do("POST", "/subscriptions", tok, map[string]any{"url": e.feeds.URL + "/feed.xml"})).json(t)

	uid := mustUUID(t, admin.UserID)
	feedID := mustUUID(t, sub["feed_id"].(string))
	samples, _ := json.Marshal([]map[string]any{{"title": "S1", "url": "https://c.example/1", "published_at": time.Now().UTC()}})
	for i, u := range []string{e.feeds.URL + "/atom.xml", "https://cand2.example/feed"} {
		if err := q.UpsertCandidate(ctx, db.UpsertCandidateParams{
			UserID: uid, FeedUrl: u, SiteUrl: "https://c.example/", SiteKey: fmt.Sprintf("c%d.example", i), Title: fmt.Sprintf("Cand %d", i),
			Score: 0.9 - float64(i)*0.1, Sources: []string{"link"}, LinkedByFeedIds: []uuidT{feedID}, MatchedTerms: []string{"go"},
			SampleEntries: samples,
		}); err != nil {
			t.Fatal(err)
		}
	}
	list := e.must(200, e.do("GET", "/recommendations", tok, nil)).json(t)
	items := list["items"].([]any)
	if len(items) != 2 || list["last_run_at"] != nil {
		t.Fatalf("recommendations = %v", list)
	}
	c0 := items[0].(map[string]any)
	lb := c0["linked_by"].([]any)
	if c0["title"] != "Cand 0" || len(lb) != 1 || lb[0].(map[string]any)["subscription_id"] != sub["id"] ||
		len(c0["sample_entries"].([]any)) != 1 || c0["status"] != "new" || c0["description"] != nil {
		t.Fatalf("candidate = %v", c0)
	}
	if n := e.must(200, e.do("GET", "/menu", tok, nil)).json(t)["recommendations_new"].(float64); n != 2 {
		t.Fatalf("recommendations_new = %v", n)
	}
	c1 := items[1].(map[string]any)
	e.must(204, e.do("POST", "/recommendations/"+c1["id"].(string)+"/later", tok, nil))
	if n := len(e.must(200, e.do("GET", "/recommendations?status=later", tok, nil)).json(t)["items"].([]any)); n != 1 {
		t.Fatalf("later = %d", n)
	}
	e.must(204, e.do("POST", "/recommendations/"+c1["id"].(string)+"/dismiss", tok, nil))
	e.must(404, e.do("POST", "/recommendations/0190d1a6-0000-7000-8000-000000000000/dismiss", tok, nil))
	s := e.must(201, e.do("POST", "/recommendations/"+c0["id"].(string)+"/subscribe", tok, map[string]any{})).json(t)
	if s["feed_url"] != e.feeds.URL+"/atom.xml" {
		t.Fatalf("subscribed = %v", s)
	}
	if n := len(e.must(200, e.do("GET", "/recommendations", tok, nil)).json(t)["items"].([]any)); n != 0 {
		t.Fatalf("new after subscribe = %d", n)
	}

	// Manual refresh: once per hour.
	r := e.must(202, e.do("POST", "/recommendations/refresh", tok, nil)).json(t)
	if r["queued"] != true {
		t.Fatal(r)
	}
	if errCode(t, e.must(429, e.do("POST", "/recommendations/refresh", tok, nil))) != "too_many_requests" {
		t.Fatal("want 429")
	}

	// Interests.
	for _, term := range []struct {
		term   string
		weight float64
	}{{"rust", 0.9}, {"機械学習", 0.5}} {
		if err := q.InsertAutoInterestTerm(ctx, db.InsertAutoInterestTermParams{UserID: uid, Term: term.term, Weight: term.weight}); err != nil {
			t.Fatal(err)
		}
	}
	e.must(200, e.do("PUT", "/interests/"+url.PathEscape("機械学習"), tok, map[string]any{"mode": "pinned"}))
	e.must(200, e.do("PUT", "/interests/"+url.PathEscape("Crypto/Web3"), tok, map[string]any{"mode": "excluded"}))
	e.must(404, e.do("PUT", "/interests/unknown", tok, map[string]any{"mode": "auto"}))
	e.must(422, e.do("PUT", "/interests/x", tok, map[string]any{"mode": "bogus"}))
	il := e.must(200, e.do("GET", "/interests", tok, nil)).json(t)["items"].([]any)
	var order []string
	for _, it := range il {
		order = append(order, it.(map[string]any)["term"].(string)+":"+it.(map[string]any)["mode"].(string))
	}
	if strings.Join(order, ",") != "機械学習:pinned,rust:auto,crypto/web3:excluded" {
		t.Fatalf("interests = %v", order)
	}
}

func TestHealthAndOpenAPI(t *testing.T) {
	e := newEnv(t)
	e.must(200, e.do("GET", "/healthz", "", nil))
	r := e.must(200, e.do("GET", "/openapi.json", "", nil))
	if !strings.Contains(string(r.body), `"openapi":"3.1`) {
		t.Fatalf("openapi = %.100s", r.body)
	}
}

type uuidT = uuid.UUID

func mustUUID(t *testing.T, s string) uuid.UUID {
	t.Helper()
	u, err := uuid.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestSyncPagination(t *testing.T) {
	e := newEnv(t)
	e.createAdmin("admin@example.com")
	tok := e.login("admin@example.com", adminPassword).Access
	sub := e.must(201, e.do("POST", "/subscriptions", tok, map[string]any{"url": e.feeds.URL + "/feed.xml"})).json(t)
	_, err := e.pool.Exec(context.Background(), `
INSERT INTO entries (feed_id, guid, url, title, published_at)
SELECT $1, 'bulk-' || g, 'https://site.example/' || g, 'Bulk ' || g, now() - make_interval(secs => g)
FROM generate_series(1, 1200) AS g`, sub["feed_id"])
	if err != nil {
		t.Fatal(err)
	}
	seen := map[float64]bool{}
	cursor := ""
	pages := 0
	for {
		path := "/sync"
		if cursor != "" {
			path += "?cursor=" + url.QueryEscape(cursor)
		}
		r := e.must(200, e.do("GET", path, tok, nil)).json(t)
		pages++
		for _, it := range r["entries"].([]any) {
			id := it.(map[string]any)["id"].(float64)
			if seen[id] {
				t.Fatalf("duplicate %v", id)
			}
			seen[id] = true
		}
		if r["has_more"] != true {
			if r["next_cursor"] != nil {
				t.Fatal("next_cursor without has_more")
			}
			break
		}
		cursor = r["next_cursor"].(string)
	}
	if pages != 2 || len(seen) != 1205 {
		t.Fatalf("pages=%d entries=%d", pages, len(seen))
	}
}
