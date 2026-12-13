package httpapi

import (
	"errors"
	"net/http"
	"testing"
	"time"
)

func TestCursorRoundTrip(t *testing.T) {
	c := Cursor{Time: time.Date(2026, 12, 13, 5, 14, 36, 123456000, time.UTC), ID: 42}
	s := EncodeCursor(c)
	got, err := DecodeCursor(s)
	if err != nil || !got.Time.Equal(c.Time) || got.ID != 42 {
		t.Fatalf("DecodeCursor(%q) = %+v, %v", s, got, err)
	}
	for _, bad := range []string{"", "***", "bm9jb2xvbg", "MTIzOmFiYw", "LTE6LTE"} {
		if _, err := DecodeCursor(bad); err == nil {
			t.Errorf("DecodeCursor(%q) succeeded", bad)
		}
	}
}

func TestErrorCodes(t *testing.T) {
	tests := map[int]string{
		400: "bad_request", 401: "unauthorized", 403: "forbidden", 404: "not_found", 409: "conflict",
		413: "request_entity_too_large", 422: "unprocessable_entity", 423: "locked", 429: "too_many_requests",
		500: "internal_server_error", 503: "service_unavailable",
	}
	for status, want := range tests {
		if got := codeFor(status); got != want {
			t.Errorf("codeFor(%d) = %q, want %q", status, got, want)
		}
	}
	e := NewError(http.StatusUnprocessableEntity, "bad input", errors.New("a"), nil, errors.New("b")).(*APIError)
	if e.GetStatus() != 422 || e.Body.Code != "unprocessable_entity" || len(e.Body.Details) != 2 {
		t.Fatalf("NewError = %+v", e)
	}
}

func TestValidHostname(t *testing.T) {
	for _, h := range []string{"mstdn.jp", "fedibird.com", "a-b.example.co.jp"} {
		if !validHostname(h) {
			t.Errorf("%s rejected", h)
		}
	}
	for _, h := range []string{"", "localhost", "1.2.3.4", "mstdn.jp:443", "-a.jp", "a..jp", "https://mstdn.jp"} {
		if validHostname(h) {
			t.Errorf("%s accepted", h)
		}
	}
}

func TestInviteStatus(t *testing.T) {
	now := time.Now()
	if inviteStatus(nil, now.Add(time.Hour), now) != "active" || inviteStatus(nil, now, now) != "expired" ||
		inviteStatus(&now, now.Add(-time.Hour), now) != "used" {
		t.Fatal("inviteStatus")
	}
}
