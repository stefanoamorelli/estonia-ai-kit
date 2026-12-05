package api

import (
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stefanoamorelli/estonia-ai-kit/cli/emta/auth"
)

func testClient(t *testing.T, tsdStatus int, principalStatus ...int) (*Client, *[]string) {
	t.Helper()
	var calls []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		if r.Method == "PUT" && len(principalStatus) > 0 {
			w.WriteHeader(principalStatus[0])
		}
		if strings.HasPrefix(r.URL.Path, "/tsd2/") {
			w.WriteHeader(tsdStatus)
		}
	}))
	t.Cleanup(srv.Close)

	orig := baseURL
	baseURL = srv.URL
	t.Cleanup(func() { baseURL = orig })

	jar, _ := cookiejar.New(nil)
	return NewClient(&auth.Session{
		AccessToken: "test-token",
		PrincipalID: 42,
		Client:      &http.Client{Jar: jar},
	}), &calls
}

func TestEnsureSessionSelectsPrincipalBeforeTSD(t *testing.T) {
	c, calls := testClient(t, http.StatusOK)

	if err := c.ensureSession(); err != nil {
		t.Fatalf("ensureSession: %v", err)
	}
	if len(*calls) < 2 || (*calls)[0] != "PUT /wfm-api/client/v1/principal" || !strings.HasPrefix((*calls)[1], "GET /tsd2/client/declarations/") {
		t.Errorf("calls = %v, want principal PUT before TSD GET", *calls)
	}
}

func TestEnsureSessionFailsOnTSDServerError(t *testing.T) {
	c, _ := testClient(t, http.StatusInternalServerError)

	err := c.ensureSession()
	if err == nil || !strings.Contains(err.Error(), "500") || !strings.Contains(err.Error(), "/tsd2/client/declarations/") {
		t.Fatalf("error = %v, want status 500 and TSD path", err)
	}
	if c.initialized {
		t.Error("session must not be marked initialized after a 500")
	}
}

func TestSetPrincipalTreatsConflictAsAlreadySelected(t *testing.T) {
	c, calls := testClient(t, http.StatusOK, http.StatusConflict)

	if err := c.setPrincipalWithToken(42); err != nil {
		t.Fatalf("setPrincipalWithToken: %v", err)
	}
	if err := c.ensureSession(); err != nil {
		t.Fatalf("ensureSession: %v", err)
	}
	last := (*calls)[len(*calls)-1]
	if !strings.HasPrefix(last, "GET /tsd2/client/declarations/") {
		t.Errorf("last call = %q, want TSD GET after a 409 principal PUT", last)
	}
}
