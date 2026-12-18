package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClientIsolationAndErrors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/fail" {
			w.WriteHeader(401)
			w.Write([]byte(`{"error":"session expired"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"token":"` + r.Header.Get("Authorization") + `"}`))
	}))
	defer server.Close()
	base, err := New(server.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	alice := base.WithToken("alice")
	bob := base.WithToken("bob")
	for _, client := range []*Client{alice, bob, base} {
		var response struct {
			Token string `json:"token"`
		}
		if err := client.Do(context.Background(), "GET", "/api/me", nil, &response); err != nil {
			t.Fatal(err)
		}
		want := ""
		if client.Token != "" {
			want = "Bearer " + client.Token
		}
		if response.Token != want {
			t.Fatal("token leaked across sessions")
		}
	}
	err = alice.Do(context.Background(), "GET", "/api/fail", nil, nil)
	var failure *Error
	if !errors.As(err, &failure) || failure.Status != 401 {
		t.Fatalf("wrong error: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := alice.Do(ctx, "GET", "/api/me", nil, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation lost: %v", err)
	}
}

func TestInvalidDestinations(t *testing.T) {
	for _, value := range []string{"localhost:8080", "file:///tmp/test", "http://user:pass@host", "http://host?x=y"} {
		if _, err := New(value, ""); err == nil {
			t.Fatalf("accepted %q", value)
		}
	}
}
