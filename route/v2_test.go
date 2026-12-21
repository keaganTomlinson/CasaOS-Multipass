package route

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/keaganTomlinson/CasaOS-Multipass/pkg/multipass"
)

func TestThePageIsServedWithoutAToken(t *testing.T) {
	e := New(Options{Client: multipass.New(), RuntimePath: t.TempDir()})
	req := httptest.NewRequest(http.MethodGet, APIPath+"/", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "localStorage.getItem('access_token')") {
		t.Fatalf("page = %d", rec.Code)
	}
	if rec.Header().Get("Content-Security-Policy") == "" {
		t.Fatal("page has no content security policy")
	}
}

func TestTheCardIsTheObjectItself(t *testing.T) {
	client := multipass.New()
	client.UseStateDir(t.TempDir())
	e := New(Options{Client: client, SkipAuth: true})
	rec := call(t, e, http.MethodGet, APIPath+"/card", "")
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `"success"`) || !strings.Contains(rec.Body.String(), `"schema":1`) {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
}

func TestStatusWithoutATokenIsRefused(t *testing.T) {
	e := New(Options{Client: multipass.New(), RuntimePath: t.TempDir()})
	req := httptest.NewRequest(http.MethodGet, APIPath+"/status", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
}

func TestAMissingSnapAnswersAndInstallIsRefusedOffLinux(t *testing.T) {
	client := multipass.New()
	client.UseStateDir(t.TempDir())
	e := New(Options{Client: client, SkipAuth: true})

	status := call(t, e, http.MethodGet, APIPath+"/status", "")
	if status.Code != http.StatusOK {
		t.Fatalf("status = %d", status.Code)
	}
	instances := call(t, e, http.MethodGet, APIPath+"/instances", "")
	if instances.Code != http.StatusConflict {
		t.Fatalf("instances = %d, want 409 while Multipass is not ready", instances.Code)
	}
	install := call(t, e, http.MethodPost, APIPath+"/install", "")
	if install.Code != http.StatusConflict && install.Code != http.StatusOK {
		t.Fatalf("install = %d", install.Code)
	}
}

func TestMaintenanceStatusIsTheShapeAnUpgradeReads(t *testing.T) {
	client := multipass.New()
	client.UseStateDir(t.TempDir())
	e := New(Options{Client: client, SkipAuth: true})
	rec := call(t, e, http.MethodGet, APIPath+"/maintenance/status", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"state":"ready"`) {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
}

func TestLaunchRefusesABadName(t *testing.T) {
	host := readyClient(t)
	e := New(Options{Client: host, SkipAuth: true})
	rec := call(t, e, http.MethodPost, APIPath+"/instances", `{"name":"bad;name","image":"lts"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("launch = %d %s", rec.Code, rec.Body.String())
	}
}

func call(t *testing.T, e http.Handler, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

func readyClient(t *testing.T) *multipass.Client {
	t.Helper()
	return multipass.New()
}
