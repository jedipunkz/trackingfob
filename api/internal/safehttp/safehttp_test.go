package safehttp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
)

func TestIsBlocked(t *testing.T) {
	blocked := []string{
		"127.0.0.1", "10.1.2.3", "172.16.0.1", "172.31.255.255", "192.168.1.1", "169.254.169.254",
		"100.64.0.1", "100.127.255.255", "0.0.0.0", "224.0.0.1", "255.255.255.255", "240.0.0.1",
		"::1", "::", "fe80::1", "fc00::1", "fd00:ec2::254", "ff02::1", "::ffff:127.0.0.1",
		"::ffff:10.0.0.1", "64:ff9b::7f00:1", "2002:7f00:1::", "2001:db8::1",
	}
	for _, s := range blocked {
		if !IsBlocked(netip.MustParseAddr(s)) {
			t.Errorf("%s should be blocked", s)
		}
	}
	allowed := []string{"93.184.215.14", "1.1.1.1", "8.8.8.8", "100.128.0.1", "2606:4700::1111", "172.32.0.1"}
	for _, s := range allowed {
		if IsBlocked(netip.MustParseAddr(s)) {
			t.Errorf("%s should be allowed", s)
		}
	}
}

func TestDialControl(t *testing.T) {
	if err := dialControl("tcp4", "127.0.0.1:80", nil); !errors.Is(err, ErrBlockedAddress) {
		t.Errorf("loopback: %v", err)
	}
	if err := dialControl("udp4", "1.1.1.1:53", nil); err == nil {
		t.Error("udp allowed")
	}
	if err := dialControl("tcp6", "[2606:4700::1111]:443", nil); err != nil {
		t.Errorf("public v6 blocked: %v", err)
	}
}

func TestClientBlocksLoopback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("secret"))
	}))
	defer srv.Close()
	c := New(Options{Version: "test"})
	_, err := c.Get(context.Background(), srv.URL, nil)
	if err == nil || !errors.Is(err, ErrBlockedAddress) {
		t.Fatalf("expected blocked error, got %v", err)
	}
	// "localhost" resolves to loopback and is blocked at connect time too.
	u := strings.Replace(srv.URL, "127.0.0.1", "localhost", 1)
	if _, err := c.Get(context.Background(), u, nil); err == nil {
		t.Fatal("localhost allowed")
	}
}

func TestClientRedirectsAndLimits(t *testing.T) {
	var gotUA string
	mux := http.NewServeMux()
	mux.HandleFunc("/old", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/new", http.StatusMovedPermanently)
	})
	mux.HandleFunc("/new", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/final", http.StatusPermanentRedirect)
	})
	mux.HandleFunc("/temp", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/final", http.StatusFound)
	})
	mux.HandleFunc("/final", func(w http.ResponseWriter, r *http.Request) {
		gotUA = r.Header.Get("User-Agent")
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("/loop", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/loop", http.StatusFound)
	})
	mux.HandleFunc("/big", func(w http.ResponseWriter, _ *http.Request) {
		chunk := make([]byte, 1<<20)
		for range 11 {
			_, _ = w.Write(chunk)
		}
	})
	mux.HandleFunc("/to-file", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "file:///etc/passwd", http.StatusFound)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	c := New(Options{Version: "1.2.3", AllowPrivateNetworks: true})
	ctx := context.Background()

	r, err := c.Get(ctx, srv.URL+"/old", nil)
	if err != nil {
		t.Fatal(err)
	}
	if string(r.Body) != "ok" || r.PermanentURL != srv.URL+"/final" || r.FinalURL != srv.URL+"/final" {
		t.Fatalf("got body=%q permanent=%q final=%q", r.Body, r.PermanentURL, r.FinalURL)
	}
	if !strings.HasPrefix(gotUA, "trackingfob/1.2.3") {
		t.Errorf("User-Agent = %q", gotUA)
	}
	r, err = c.Get(ctx, srv.URL+"/temp", nil)
	if err != nil || r.PermanentURL != "" {
		t.Fatalf("temporary redirect: %v permanent=%q", err, r.PermanentURL)
	}
	if _, err := c.Get(ctx, srv.URL+"/loop", nil); err == nil {
		t.Error("redirect loop not stopped")
	}
	if _, err := c.Get(ctx, srv.URL+"/big", nil); !errors.Is(err, ErrBodyTooLarge) {
		t.Errorf("big body: %v", err)
	}
	if _, err := c.Get(ctx, srv.URL+"/to-file", nil); err == nil {
		t.Error("redirect to file scheme followed")
	}
	if _, err := c.Get(ctx, "ftp://example.com/", nil); err == nil {
		t.Error("ftp scheme accepted")
	}
}
