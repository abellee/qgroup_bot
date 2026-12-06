package admin

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestBindingCodeRequiresAdminAndCSRFAndDoesNotExposeFullCodeInList(t *testing.T) {
	st, srv := newTestServer(t)
	c := newClient(t, srv)
	if rr := c.do(http.MethodPost, "/admin/api/binding-codes", map[string]any{}); rr.Code != 401 {
		t.Fatal("anonymous code creation accepted")
	}
	logIn(t, c)
	csrf := c.csrf
	c.csrf = ""
	if rr := c.do(http.MethodPost, "/admin/api/binding-codes", map[string]any{}); rr.Code != 403 {
		t.Fatal("missing CSRF accepted")
	}
	c.csrf = csrf
	rr := c.do(http.MethodPost, "/admin/api/binding-codes", map[string]any{})
	if rr.Code != 200 {
		t.Fatalf("create failed: %s", rr.Body)
	}
	code, _ := jsonOf(t, rr)["code"].(string)
	if len(code) != 32 {
		t.Fatal("invalid generated code")
	}
	if err := st.BeginBinding("qq1", time.Now().Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := st.BindCode("qq1", code); err != nil {
		t.Fatal(err)
	}
	rr = c.do(http.MethodGet, "/admin/api/binding-codes", nil)
	if rr.Code != 200 || strings.Contains(rr.Body.String(), code) || !strings.Contains(rr.Body.String(), "qq1") {
		t.Fatalf("bad listing: %s", rr.Body)
	}
	if rr := c.do(http.MethodGet, "/admin/api/binding-codes?page=0", nil); rr.Code != 400 {
		t.Fatal("invalid page accepted")
	}
}
