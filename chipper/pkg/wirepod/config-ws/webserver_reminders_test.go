package webserver

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/kercre123/wire-pod/chipper/pkg/vars"
	"github.com/kercre123/wire-pod/chipper/pkg/wirepod/reminders"
	"github.com/kercre123/wire-pod/chipper/pkg/webguard"
)

// The reminder endpoints are exercised through the same wrapper the real server
// installs (webguard.Guard), so host/origin policy is covered too.
func remindersTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/api/", apiHandler)
	srv := httptest.NewServer(webguard.Guard(mux))
	t.Cleanup(srv.Close)
	return srv
}

// One sequenced scenario on purpose: the reminders package caches its store and
// has no exported reset, so separate test functions would each inherit the
// previous one's pending items through vars.RemindersPath.
func TestReminderEndpoints(t *testing.T) {
	vars.RemindersPath = filepath.Join(t.TempDir(), "reminders.json")
	reminders.HandleText("TESTBOT", "remind me to test the api in 20 minutes")
	srv := remindersTestServer(t)

	// --- list ---
	body := getReminders(t, srv)
	if len(body.Reminders) != 1 {
		t.Fatalf("expected 1 pending reminder, got %+v", body.Reminders)
	}
	item := body.Reminders[0]
	if item.ID <= 0 || item.ESN != "TESTBOT" || item.Summary == "" {
		t.Fatalf("incomplete wire view: %+v", item)
	}

	// --- an unknown id is a 404 and removes nothing ---
	resp := postJSON(t, srv.URL+"/api/cancel_reminder", `{"id":99999}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown id status = %d, want 404", resp.StatusCode)
	}
	if len(getReminders(t, srv).Reminders) != 1 {
		t.Fatal("a failed cancel must not remove anything")
	}

	// --- cancelling by id removes exactly that item ---
	resp = postJSON(t, srv.URL+"/api/cancel_reminder", `{"id":`+itoa(item.ID)+`}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("cancel status = %d, want 200", resp.StatusCode)
	}
	if left := getReminders(t, srv).Reminders; len(left) != 0 {
		t.Fatalf("expected an empty list after cancel, got %+v", left)
	}

	// --- the bulk endpoint clears everything and reports the count ---
	reminders.HandleText("TESTBOT", "wake me up at 7")
	reminders.HandleText("TESTBOT", "set a timer for 10 minutes")
	if n := len(getReminders(t, srv).Reminders); n != 2 {
		t.Fatalf("expected 2 pending before bulk, got %d", n)
	}
	var bulk struct {
		Removed int `json:"removed"`
	}
	decode(t, postJSON(t, srv.URL+"/api/cancel_all_reminders", `{}`), &bulk)
	if bulk.Removed != 2 {
		t.Fatalf("removed = %d, want 2", bulk.Removed)
	}
	if left := getReminders(t, srv).Reminders; len(left) != 0 {
		t.Fatalf("expected everything cleared, got %+v", left)
	}

	// --- the write endpoints are not reachable cross-site or without JSON ---
	req, err := http.NewRequest(http.MethodPost, srv.URL+"/api/cancel_reminder",
		bytes.NewReader([]byte(`{"id":1}`)))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-site status = %d, want 403", resp.StatusCode)
	}

	formResp, err := srv.Client().Post(srv.URL+"/api/cancel_reminder",
		"application/x-www-form-urlencoded", bytes.NewReader([]byte("id=1")))
	if err != nil {
		t.Fatal(err)
	}
	formResp.Body.Close()
	if formResp.StatusCode != http.StatusUnsupportedMediaType {
		t.Fatalf("non-JSON status = %d, want 415", formResp.StatusCode)
	}
}

type remindersResponse struct {
	Reminders []reminders.Item `json:"reminders"`
}

func getReminders(t *testing.T, srv *httptest.Server) remindersResponse {
	t.Helper()
	resp, err := http.Get(srv.URL + "/api/get_reminders")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list status = %d, want 200", resp.StatusCode)
	}
	var body remindersResponse
	decode(t, resp, &body)
	return body
}

func postJSON(t *testing.T, url, body string) *http.Response {
	t.Helper()
	resp, err := http.Post(url, "application/json", bytes.NewReader([]byte(body)))
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func decode(t *testing.T, r *http.Response, into interface{}) {
	t.Helper()
	if err := json.NewDecoder(r.Body).Decode(into); err != nil {
		t.Fatal(err)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}