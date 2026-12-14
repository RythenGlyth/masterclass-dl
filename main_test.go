package main

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Danny-Dasilva/CycleTLS/cycletls"
)

func TestLoginOmitsSecretsFromDiagnostics(t *testing.T) {
	const password = "testing-password&with=encoding"
	const token = "testing-csrf-token"
	const cookie = "testing-cookie-value"
	for _, tc := range []struct {
		name      string
		response  cycletls.Response
		wantError string
	}{
		{
			name: "invalid credentials",
			response: cycletls.Response{
				Status: 200, Body: "Invalid password",
			},
			wantError: "invalid credentials",
		},
		{
			name: "unexpected status echoes secrets",
			response: cycletls.Response{
				Status: 503, Body: password + token + cookie,
			},
			wantError: "status=503",
		},
		{
			name: "missing session with response title and cookie",
			response: cycletls.Response{
				Status: 200, Body: "<title>" + token + "</title>",
				Cookies: []*http.Cookie{{Name: "temporary", Value: cookie}},
			},
			wantError: "no valid session cookie received",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := func(endpoint string, options cycletls.Options, method string) (cycletls.Response, error) {
				switch {
				case strings.HasSuffix(endpoint, "/csrf-token"):
					return cycletls.Response{Status: 200, Body: fmt.Sprintf(`{"param":"authenticity_token","token":%q}`, token)}, nil
				case method == http.MethodPost:
					form, err := url.ParseQuery(options.Body)
					if err != nil || form.Get("password") != password || options.Headers["X-Csrf-Token"] != token {
						t.Error("authentication request lost its credentials")
					}
					return tc.response, nil
				default:
					return cycletls.Response{Status: 200}, nil
				}
			}

			logPath := filepath.Join(t.TempDir(), "stdout")
			log, err := os.Create(logPath)
			if err != nil {
				t.Fatal(err)
			}
			defer log.Close()
			stdout := os.Stdout
			os.Stdout = log
			defer func() { os.Stdout = stdout }()

			err = loginWithRequester(nil, "", "test@example.com", password, true, request)
			if err == nil || !strings.Contains(err.Error(), tc.wantError) {
				t.Fatalf("want login error containing %q, got %v", tc.wantError, err)
			}
			output, readErr := os.ReadFile(logPath)
			if readErr != nil {
				t.Fatal(readErr)
			}
			if !strings.Contains(string(output), "Logging in...") {
				t.Error("debug output lost the login progress message")
			}
			diagnostics := string(output) + err.Error()
			for _, secret := range []string{password, url.QueryEscape(password), token, cookie} {
				if strings.Contains(diagnostics, secret) {
					t.Error("authentication diagnostics contain a test secret")
				}
			}
		})
	}
}
