package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// runMainEnv makes the test binary behave as the linkcheck command, so that
// flag parsing, output and exit codes can be tested in a subprocess.
const runMainEnv = "LINKCHECK_RUN_MAIN"

func TestMain(m *testing.M) {
	if os.Getenv(runMainEnv) == "1" {
		main()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func runLinkcheck(t *testing.T, args ...string) (stdout, stderr string, code int) {
	t.Helper()

	cmd := exec.Command(os.Args[0], args...)
	cmd.Env = append(os.Environ(), runMainEnv+"=1")
	var out, errOut strings.Builder
	cmd.Stdout = &out
	cmd.Stderr = &errOut

	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			t.Fatalf("running linkcheck: %v", err)
		}
		code = exitErr.ExitCode()
	}
	return out.String(), errOut.String(), code
}

// newSite serves each path in pages as an HTML document and 404s the rest.
func newSite(t *testing.T, pages map[string]string) *httptest.Server {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := pages[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestCommandCleanSite(t *testing.T) {
	srv := newSite(t, map[string]string{"/docs": `<p>nothing to follow</p>`})

	stdout, stderr, code := runLinkcheck(t, srv.URL+"/docs")

	if code != 0 {
		t.Errorf("exit code = %d, want 0; stderr=%q", code, stderr)
	}
	if want := "\nChecked 1 URL(s), found 0 broken link(s).\n"; stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
}

func TestCommandReportsBrokenLink(t *testing.T) {
	srv := newSite(t, map[string]string{"/docs": `<a href="/docs/gone">gone</a>`})

	stdout, stderr, code := runLinkcheck(t, srv.URL+"/docs")

	if code != 1 {
		t.Errorf("exit code = %d, want 1; stderr=%q", code, stderr)
	}
	want := "[404] " + srv.URL + "/docs/gone  (linked from " + srv.URL + "/docs)\n" +
		"\nChecked 2 URL(s), found 1 broken link(s).\n"
	if stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
}

func TestCommandSummaryDisabled(t *testing.T) {
	srv := newSite(t, map[string]string{"/docs": `<p>ok</p>`})

	stdout, _, code := runLinkcheck(t, "-summary=false", srv.URL+"/docs")

	if code != 0 || stdout != "" {
		t.Errorf("got code=%d stdout=%q, want 0 and no output", code, stdout)
	}
}

func TestCommandBrokenStartURL(t *testing.T) {
	srv := newSite(t, nil)

	stdout, _, code := runLinkcheck(t, "-summary=false", srv.URL+"/nope")

	if code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	if want := "[404] " + srv.URL + "/nope\n"; stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
}

func TestCommandUnreachableStartURL(t *testing.T) {
	srv := newSite(t, nil)
	srv.Close()

	stdout, _, code := runLinkcheck(t, "-summary=false", srv.URL+"/")

	if code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	if !strings.HasPrefix(stdout, "[ERROR] "+srv.URL+"/  (") {
		t.Errorf("stdout = %q, want an [ERROR] line for the start URL", stdout)
	}
}

func TestCommandVerbose(t *testing.T) {
	srv := newSite(t, map[string]string{"/docs": `<p>ok</p>`})

	_, stderr, _ := runLinkcheck(t, "-v", srv.URL+"/docs")

	if want := "crawling " + srv.URL + "/docs\n"; stderr != want {
		t.Errorf("stderr = %q, want %q", stderr, want)
	}
}

func TestCommandCheckExternalFlag(t *testing.T) {
	external := newSite(t, nil)
	srv := newSite(t, map[string]string{"/docs": `<a href="` + external.URL + `/gone">x</a>`})

	if stdout, _, code := runLinkcheck(t, srv.URL+"/docs"); code != 0 {
		t.Errorf("without -check-external: code=%d stdout=%q, want 0", code, stdout)
	}

	stdout, _, code := runLinkcheck(t, "-check-external", srv.URL+"/docs")
	if code != 1 || !strings.Contains(stdout, "[404] "+external.URL+"/gone") {
		t.Errorf("with -check-external: code=%d stdout=%q, want 1 and the external 404", code, stdout)
	}
}

func TestCommandUsageErrors(t *testing.T) {
	cases := []struct {
		name       string
		args       []string
		wantStderr string
	}{
		{"no URL", nil, "Usage:"},
		{"two URLs", []string{"a.example", "b.example"}, "Usage:"},
		{"unknown flag", []string{"-bogus", "a.example"}, "flag provided but not defined"},
		{"missing host", []string{"https://"}, "missing host"},
		{"unparseable URL", []string{"http://[::1"}, "invalid URL"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, stderr, code := runLinkcheck(t, c.args...)
			if code != 2 {
				t.Errorf("exit code = %d, want 2", code)
			}
			if !strings.Contains(stderr, c.wantStderr) {
				t.Errorf("stderr = %q, want it to contain %q", stderr, c.wantStderr)
			}
		})
	}
}

func TestNormalizeURL(t *testing.T) {
	cases := []struct {
		raw  string
		want string
	}{
		{"example.com", "https://example.com/"},
		{"example.com/docs", "https://example.com/docs"},
		{"http://example.com", "http://example.com/"},
		{"https://example.com/a?q=1#section", "https://example.com/a?q=1"},
	}

	for _, c := range cases {
		got, err := normalizeURL(c.raw)
		if err != nil {
			t.Errorf("normalizeURL(%q): %v", c.raw, err)
			continue
		}
		if got.String() != c.want {
			t.Errorf("normalizeURL(%q) = %q, want %q", c.raw, got, c.want)
		}
	}
}
