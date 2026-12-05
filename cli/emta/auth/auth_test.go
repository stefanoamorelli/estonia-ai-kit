package auth

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func mustURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestExtractProviderForm(t *testing.T) {
	pageURL := mustURL(t, "https://maasikas.emta.ee/v1/login?authst=ignored")

	tests := []struct {
		name       string
		page       string
		wantAction string
		wantAuthst string
		wantErr    string
	}{
		{
			name: "govsso.client form",
			page: `<html><body>
<form method="POST" action="provider=govsso.client">
<input type="hidden" name="authst" value="TOKEN-GOVSSO"/>
<button type="submit">Sign in</button>
</form></body></html>`,
			wantAction: "https://maasikas.emta.ee/v1/provider=govsso.client",
			wantAuthst: "TOKEN-GOVSSO",
		},
		{
			name: "legacy tara.smartid form",
			page: `<html><body>
<form method="POST" action="provider=tara.smartid">
<input type="hidden" name="authst" value="TOKEN-TARA"/>
</form></body></html>`,
			wantAction: "https://maasikas.emta.ee/v1/provider=tara.smartid",
			wantAuthst: "TOKEN-TARA",
		},
		{
			name: "skips unrelated forms",
			page: `<form action="/search"><input name="authst" value="WRONG"/></form>
<form action="provider=govsso.client"><input type="hidden" name="authst" value="RIGHT"/></form>`,
			wantAction: "https://maasikas.emta.ee/v1/provider=govsso.client",
			wantAuthst: "RIGHT",
		},
		{
			name:    "no form",
			page:    `<html><body><h1>Sisselogimine ebaõnnestus</h1></body></html>`,
			wantErr: "no provider login form",
		},
		{
			name:    "provider form with empty authst",
			page:    `<form action="provider=govsso.client"><input type="hidden" name="authst" value=""/></form>`,
			wantErr: "no provider login form",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			action, authst, err := extractProviderForm([]byte(tt.page), pageURL)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("error = %v, want containing %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if action != tt.wantAction {
				t.Errorf("action = %q, want %q", action, tt.wantAction)
			}
			if authst != tt.wantAuthst {
				t.Errorf("authst = %q, want %q", authst, tt.wantAuthst)
			}
		})
	}
}

func TestAcceptLanguageSentOnInitialAndRedirectedRequests(t *testing.T) {
	var got []string
	mux := http.NewServeMux()
	mux.HandleFunc("/start", func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Header.Get("Accept-Language"))
		http.Redirect(w, r, "/final", http.StatusSeeOther)
	})
	mux.HandleFunc("/final", func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Header.Get("Accept-Language"))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	client := newHTTPClient(nil)
	resp, err := client.Get(srv.URL + "/start")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	if len(got) != 2 {
		t.Fatalf("server saw %d requests, want 2", len(got))
	}
	for i, v := range got {
		if v != defaultAcceptLanguage {
			t.Errorf("request %d Accept-Language = %q, want %q", i, v, defaultAcceptLanguage)
		}
	}
}

func TestAcceptLanguageKeepsExplicitValue(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("Accept-Language")
	}))
	defer srv.Close()

	req, _ := http.NewRequest("GET", srv.URL, nil)
	req.Header.Set("Accept-Language", "et")
	resp, err := newHTTPClient(nil).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if got != "et" {
		t.Errorf("Accept-Language = %q, want et", got)
	}
}

func TestHostPathOmitsQuery(t *testing.T) {
	u := mustURL(t, "https://govsso.ria.ee/login/init?login_challenge=secret")
	if got := hostPath(u); got != "govsso.ria.ee/login/init" {
		t.Errorf("hostPath = %q", got)
	}
}
