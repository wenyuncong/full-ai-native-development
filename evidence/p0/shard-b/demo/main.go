// Demo: end-to-end external manual confirmation loop.
//
// Layout on one port (18089):
//   /                       home page with "issue L2 challenge" button
//   POST /internal/issue    kernel side: issue challenge, push signed webhook
//   POST /external/webhook  mock external conversation endpoint receives event
//   GET  /card              external-rendered confirmation card (screenshot target)
//   POST /act               external endpoint signs + forwards the human decision
//   /confirmations/...     the real review.CallbackHandler (kernel truth)
//
// Run:  go run ./evidence/p0/shard-b/demo
package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/ai-development-kernel/ai-development-kernel/review"
)

const secret = "demo-shared-secret"

var (
	store     *review.Store
	dispatcher *review.ConfirmationDispatcher
	latestEvent *review.ConfirmationEvent
	latestErr   string
)

func sign(body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func main() {
	dataDir := filepath.Join("evidence", "p0", "shard-b", "demo-data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		log.Fatal(err)
	}
	var err error
	store, err = review.NewPersistentStore(filepath.Join(dataDir, "review"))
	if err != nil {
		log.Fatal(err)
	}
	port := "18089"
	dispatcher, err = review.NewConfirmationDispatcher("http://localhost:"+port+"/external/webhook", secret)
	if err != nil {
		log.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /home", home)
	mux.HandleFunc("POST /internal/issue", issue)
	mux.HandleFunc("POST /external/webhook", externalWebhook)
	mux.HandleFunc("GET /card", card)
	mux.HandleFunc("POST /act", act)
	mux.Handle("/kernel/", http.StripPrefix("/kernel", review.NewCallbackHandler(store, secret).Handler()))

	log.Printf("demo listening on http://localhost:%s", port)
	log.Fatal(http.ListenAndServe(":"+port, mux))
}

func home(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/card", http.StatusFound)
}

func issue(w http.ResponseWriter, r *http.Request) {
	now := time.Now().UTC()
	challenge, err := store.IssueChallenge(review.ConfirmationChallenge{
		ChallengeID:     "ch-demo-" + now.Format("150405"),
		Command:        "deploy.release",
		Payload:        map[string]any{"version": "v1.4.0", "channel": "prod", "migrations": "auto"},
		RiskLevel:      review.RiskL2,
		RequiredRole:   "ops-admin",
		EvidenceSummary: "37 packages green; 112 test files pass; S5 gate signed",
		IdempotencyKey: "idem-demo-" + now.Format("150405"),
		IssuedAt:       now,
		ExpiresAt:      now.Add(5 * time.Minute),
		State:          review.ChallengePending,
	}, now)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if err := dispatcher.Push(context.Background(), challenge); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/card", http.StatusFound)
}

func externalWebhook(w http.ResponseWriter, r *http.Request) {
	buf := new(bytes.Buffer)
	_, _ = buf.ReadFrom(r.Body)
	sig := r.Header.Get("X-AI-Kernel-Signature")
	if !hmac.Equal([]byte(sig), []byte(sign(buf.Bytes()))) {
		http.Error(w, "bad signature", http.StatusUnauthorized)
		return
	}
	var event review.ConfirmationEvent
	if err := json.Unmarshal(buf.Bytes(), &event); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	latestEvent = &event
	w.WriteHeader(http.StatusAccepted)
}

func card(w http.ResponseWriter, r *http.Request) {
	var body string
	if latestEvent == nil {
		body = `<p>no pending challenge</p><form method="post" action="/internal/issue"><button>Issue L2 forced confirmation</button></form>`
	} else {
		esc := htmlEscape(latestEvent.CardText)
		body = fmt.Sprintf(`
	<div class="card">
	  <div class="badge risk-%s">%s</div>
	  <h2>外部对话端 · 人工确认卡片</h2>
	  <pre>%s</pre>
	  <div class="actions">
	    <form method="post" action="/act"><input type="hidden" name="id" value="%s"><input type="hidden" name="action" value="approve">
	      <button class="approve">批准放行</button></form>
	    <form method="post" action="/act"><input type="hidden" name="id" value="%s"><input type="hidden" name="action" value="reject">
	      <button class="reject">拒绝</button></form>
	  </div>
	  <p class="note">state: pending · signed callback enforced by kernel</p>
	</div>`, latestEvent.RiskLevel, latestEvent.RiskLevel, esc, latestEvent.ChallengeID, latestEvent.ChallengeID)
	}
	if latestErr != "" {
		body += `<p class="note">last: ` + htmlEscape(latestErr) + `</p>`
	}
	_, _ = io.WriteString(w, pageHTML(body))
}

func act(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	id := r.FormValue("id")
	action := r.FormValue("action")
	reason := r.FormValue("reason")
	if action == "reject" && reason == "" {
		reason = "manual review rejected"
	}
	payload, _ := json.Marshal(review.CallbackRequest{Action: action, Reason: reason, ReviewerRef: "ops-admin"})
	req, _ := http.NewRequest(http.MethodPost, "http://localhost:18089/kernel/confirmations/"+id+"/decision", bytes.NewReader(payload))
	req.Header.Set("X-AI-Kernel-Signature", sign(payload))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		latestErr = err.Error()
	} else {
		buf := new(bytes.Buffer)
		_, _ = buf.ReadFrom(resp.Body)
		resp.Body.Close()
		latestErr = fmt.Sprintf("kernel %d: %s", resp.StatusCode, buf.String())
		if resp.StatusCode == http.StatusOK && action == "approve" {
			latestEvent = nil
		}
	}
	http.Redirect(w, r, "/card", http.StatusFound)
}

func htmlEscape(s string) string {
	out := bytes.Buffer{}
	for _, ch := range s {
		switch ch {
		case '<':
			out.WriteString("&lt;")
		case '>':
			out.WriteString("&gt;")
		case '&':
			out.WriteString("&amp;")
		default:
			out.WriteRune(ch)
		}
	}
	return out.String()
}

func pageHTML(body string) string {
	return `<!doctype html><html><head><meta charset="utf-8"><title>外部人工确认</title>
<style>
body{font-family:-apple-system,"Segoe UI",sans-serif;background:#f3f4f6;margin:0;padding:40px}
.card{max-width:640px;margin:0 auto;background:#fff;border-radius:12px;padding:32px;box-shadow:0 4px 24px rgba(0,0,0,.08)}
.badge{display:inline-block;padding:2px 10px;border-radius:999px;font-size:12px;font-weight:600}
.risk-L2{background:#fee2e2;color:#b91c1c}
h2{margin:12px 0}pre{background:#f9fafb;padding:16px;border-radius:8px;white-space:pre-wrap;font-size:13px;line-height:1.6}
.actions{display:flex;gap:12px;margin-top:20px}button{padding:10px 20px;border:none;border-radius:8px;cursor:pointer;font-size:15px}
.approve{background:#16a34a;color:#fff}.reject{background:#dc2626;color:#fff}
.note{color:#6b7280;font-size:12px;margin-top:16px}
</style></head><body>` + body + `</body></html>`
}
