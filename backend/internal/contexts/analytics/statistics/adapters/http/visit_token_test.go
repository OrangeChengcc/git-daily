package http

import (
	"encoding/json"
	application "gitdaily/api/internal/contexts/analytics/statistics/application"
	"gitdaily/api/internal/testutil"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestVisitProofRejectsForgedOriginRotatingIDsAndCookies(t *testing.T) {
	store := &FakeStore{}
	h := NewHandler(application.NewService(store, acceptingDeduplicator{}, nil), "https://gitdaily.example")
	const id = "c0a039b0-9454-4572-85c4-927fef5e59f5"
	reply := httptest.NewRecorder()
	testutil.HTTP(h.VisitToken)(reply, httptest.NewRequest("GET", "/api/stats/visit-token?visitId="+id, nil))
	var proof VisitTokenResponse
	if err := json.Unmarshal(reply.Body.Bytes(), &proof); err != nil {
		t.Fatal(err)
	}
	cookie := reply.Result().Cookies()[0]
	if !cookie.HttpOnly || !cookie.Secure || cookie.Path != "/" || !strings.HasPrefix(cookie.Name, "__Host-") {
		t.Fatal("unsafe visitor cookie", cookie)
	}
	for _, tc := range []struct {
		id, token string
		cookie    bool
		status    int
	}{
		{id, "", true, 403}, {id, proof.VisitToken, false, 403},
		{"c0a039b0-9454-4572-85c4-927fef5e59f6", proof.VisitToken, true, 403},
		{id, proof.VisitToken + "forged", true, 403}, {id, proof.VisitToken, true, 200},
	} {
		r := httptest.NewRequest("POST", "/api/stats/visits", strings.NewReader(`{"visitId":"`+tc.id+`","visitToken":"`+tc.token+`"}`))
		r.Header.Set("Origin", "https://gitdaily.example")
		r.Header.Set("Content-Type", "application/json")
		if tc.cookie {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		testutil.HTTP(h.RecordVisit)(w, r)
		if w.Code != tc.status {
			t.Fatal("proof boundary", tc, w.Code, w.Body.String())
		}
	}
	if len(store.Recorded) != 1 {
		t.Fatal("forged requests reached database", store.Recorded)
	}
}

func TestVisitProofRejectsExpiredAndFarFutureTokens(t *testing.T) {
	h := NewHandler(nil, "https://gitdaily.example")
	const id = "c0a039b0-9454-4572-85c4-927fef5e59f5"
	cookie := &http.Cookie{Name: h.cookieName(), Value: strings.Repeat("a", 43)}
	request := httptest.NewRequest("POST", "/api/stats/visits", nil)
	request.AddCookie(cookie)
	for _, offset := range []time.Duration{-time.Minute, time.Hour} {
		expiry := strconv.FormatInt(time.Now().Add(offset).Unix(), 10)
		if h.validVisitToken(request, id, expiry+"."+h.signVisit(id, cookie.Value, expiry)) {
			t.Fatal("accepted a token outside validity window")
		}
	}
}
