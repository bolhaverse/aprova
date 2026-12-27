package core

import (
	"context"
	"net/http"
	"net/url"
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

// The e-mail is confirmed for a person who answered from it, and for nobody else.
func TestApprovalConfirmsAProvedEmail(t *testing.T) {
	for name, tc := range map[string]struct {
		from      string // who answers; "" for nobody
		pasted    bool   // a moderator records the answer by hand
		moveTo    string // the applicant changes address after answering
		upstream  bool   // the instance has no confirm in the API
		confirmed bool
	}{
		"answered":        {from: "ana@example.org", confirmed: true},
		"silent":          {},
		"someone else":    {from: "eve@example.org"},
		"pasted":          {pasted: true},
		"address changed": {from: "ana@example.org", moveTo: "victim@example.org"},
		"upstream":        {from: "ana@example.org", upstream: true},
	} {
		t.Run(name, func(t *testing.T) {
			w, ctx, id, no := newWorld(t), context.Background(), uniq(), false
			w.bolha.add(id, "ana", "ana@example.org", "I write about coops")
			w.bolha.mu.Lock()
			w.bolha.accounts[id].Confirmed, w.bolha.noConfirm = &no, tc.upstream
			w.bolha.mu.Unlock()
			p1, p2 := w.login("p1"), w.login("p2")
			p1.review("bolha-us", id, "info", "Who are you?")
			mid := w.mail.sent[len(w.mail.sent)-1].MessageID
			if tc.from != "" {
				w.srv.inbox = &fakeInbox{done: map[uint32]bool{}, msgs: []Inbound{{UID: 1, MessageID: "a" + id + "@ex", References: []string{mid}, From: tc.from, Body: "Ana, from Recife."}}}
				w.srv.readReplies(ctx)
			}
			if tc.pasted {
				if _, loc := p1.post("/r/bolha-us/"+id+"/answer", url.Values{"body": {"Ana, from Recife."}}); !strings.Contains(loc, "done=answered") {
					t.Fatalf("answer: %s", loc)
				}
			}
			if tc.moveTo != "" {
				w.bolha.mu.Lock()
				w.bolha.accounts[id].Email = tc.moveTo
				w.bolha.mu.Unlock()
			}
			p1.review("bolha-us", id, "approve", "")
			loc := p2.review("bolha-us", id, "approve", "")
			w.bolha.mu.Lock()
			got := *w.bolha.accounts[id].Confirmed
			w.bolha.mu.Unlock()
			want := "done=approved_unconfirmed"
			if tc.confirmed {
				want = "done=approved"
			}
			if got != tc.confirmed || !strings.HasSuffix(loc, want) {
				t.Errorf("confirmed=%v, %s", got, loc)
			}
			body := w.mail.sent[len(w.mail.sent)-1].Body
			if strings.Contains(body, "You can sign in now") != tc.confirmed {
				t.Errorf("e-mail: %s", body)
			}
		})
	}
}
