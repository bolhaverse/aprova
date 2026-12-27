package core

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

// An approval is followed by a check that the person can sign in: the panel, the log and
// the e-mail say what is missing, and nobody blocked by the app is told to come in.
func TestApprovalChecksSignIn(t *testing.T) {
	yes, no := true, false
	for name, tc := range map[string]struct {
		set                  func(*acct)
		flash, result, codes string
		mail                 string // in the approval e-mail; "" when none may go
	}{
		"ready":       {func(a *acct) { a.Confirmed = &yes }, "done=approved", "ok", "", "You can sign in now"},
		"unconfirmed": {func(a *acct) { a.Confirmed = &no }, "done=approved_unconfirmed", "blocked", "email_unconfirmed", "confirm your e-mail"},
		"suspended":   {func(a *acct) { a.Confirmed, a.Suspended = &no, true }, "done=approved_blocked", "blocked", "email_unconfirmed, suspended", ""},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			id := uniq()
			w.bolha.add(id, "ana", "ana@example.org", "I write about coops")
			w.bolha.mu.Lock()
			tc.set(w.bolha.accounts[id])
			w.bolha.mu.Unlock()
			p1, p2 := w.login("p1"), w.login("p2")
			_, _, page := p1.do(http.MethodGet, "/r/bolha-us/"+id, nil)
			if strings.Contains(page, "E-mail not confirmed") != (name != "ready") {
				t.Error("the request page is wrong about the e-mail")
			}
			p1.review("bolha-us", id, "approve", "looks fine")
			loc := p2.review("bolha-us", id, "approve", "")
			if !strings.HasSuffix(loc, tc.flash) {
				t.Errorf("flash: %s", loc)
			}
			if by, _ := w.bolha.state(id); by != "token-p2" {
				t.Errorf("approved by %q", by)
			}
			var result, detail string
			w.srv.db.pool.QueryRow(context.Background(), `SELECT result, detail FROM audit_log WHERE request_id = $1 AND action = 'sign_in_check'`, id).Scan(&result, &detail)
			if result != tc.result || detail != tc.codes {
				t.Errorf("log: %q %q", result, detail)
			}
			var got []Message
			for _, m := range w.mail.sent {
				if m.To == "ana@example.org" {
					got = append(got, m)
				}
			}
			if tc.mail == "" {
				if len(got) != 0 {
					t.Errorf("e-mail to a blocked account: %+v", got)
				}
				return
			}
			if len(got) != 1 || !strings.Contains(got[0].Body, tc.mail) {
				t.Fatalf("e-mail: %+v", got)
			}
			if name == "unconfirmed" && strings.Contains(got[0].Body, "You can sign in now") {
				t.Error("told to sign in with an unconfirmed e-mail")
			}
		})
	}
}
