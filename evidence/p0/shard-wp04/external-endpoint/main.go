// Command external-endpoint is a mock external conversation endpoint for the
// WP0-4 live-fire exercise. It receives the Kernel's signed forced-confirmation
// webhook, renders the deterministic card the Kernel produced, and on a human
// decision sends the signed callback back to the Kernel.
package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"html/template"
	"io"
	"log"
	"net/http"
	"os"
	"sync"
)

type confirmationEvent struct {
	Type         string         `json:"type"`
	ChallengeID  string         `json:"challengeId"`
	Command      string         `json:"command"`
	RiskLevel    string         `json:"riskLevel"`
	RequiredRole string         `json:"requiredRole"`
	Evidence     string         `json:"evidenceSummary"`
	Idempotency  string         `json:"idempotencyKey"`
	ExpiresAt    string         `json:"expiresAt"`
	Payload      map[string]any `json:"payload,omitempty"`
	CardText     string         `json:"cardText"`
}

type endpoint struct {
	secret     string
	gatewayURL string
	mu         sync.Mutex
	events     map[string]confirmationEvent
	order      []string
}

func main() {
	port := flag.Int("port", 18089, "listen port")
	gatewayURL := flag.String("gateway", "http://127.0.0.1:18088", "Kernel gateway base URL")
	secret := flag.String("secret", "kernel-review-dev-secret", "shared HMAC secret")
	flag.Parse()

	e := &endpoint{secret: *secret, gatewayURL: *gatewayURL, events: map[string]confirmationEvent{}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /external/webhook", e.receiveWebhook)
	mux.HandleFunc("GET /card", e.listCards)
	mux.HandleFunc("GET /card/{id}", e.oneCard)
	mux.HandleFunc("POST /approve/{id}", e.approve)
	mux.HandleFunc("POST /reject/{id}", e.reject)
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok"))
	})

	log.Printf("external endpoint listening on :%d, gateway=%s", *port, *gatewayURL)
	log.Fatal(http.ListenAndServe(fmt.Sprintf(":%d", *port), mux))
}

func (e *endpoint) receiveWebhook(w http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if !e.validSignature(raw, r.Header.Get("X-AI-Kernel-Signature")) {
		http.Error(w, "invalid webhook signature", http.StatusUnauthorized)
		return
	}
	var event confirmationEvent
	if err := json.Unmarshal(raw, &event); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	e.mu.Lock()
	if _, exists := e.events[event.ChallengeID]; !exists {
		e.order = append(e.order, event.ChallengeID)
	}
	e.events[event.ChallengeID] = event
	e.mu.Unlock()
	log.Printf("received forced confirmation %s for %s (%s)", event.ChallengeID, event.Command, event.RiskLevel)
	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(map[string]string{"challengeId": event.ChallengeID})
}

func (e *endpoint) listCards(w http.ResponseWriter, _ *http.Request) {
	e.mu.Lock()
	defer e.mu.Unlock()
	var cards []confirmationEvent
	for _, id := range e.order {
		cards = append(cards, e.events[id])
	}
	renderCards(w, cards)
}

func (e *endpoint) oneCard(w http.ResponseWriter, r *http.Request) {
	e.mu.Lock()
	event, ok := e.events[r.PathValue("id")]
	e.mu.Unlock()
	if !ok {
		http.NotFound(w, r)
		return
	}
	renderCards(w, []confirmationEvent{event})
}

func (e *endpoint) approve(w http.ResponseWriter, r *http.Request) {
	e.sendDecision(w, r, "approve", "")
}

func (e *endpoint) reject(w http.ResponseWriter, r *http.Request) {
	e.sendDecision(w, r, "reject", "外部人审拒绝：风险参数未通过业务确认")
}

func (e *endpoint) sendDecision(w http.ResponseWriter, r *http.Request, action, reason string) {
	id := r.PathValue("id")
	body := map[string]string{"action": action, "reason": reason, "reviewerRef": "external-human-001"}
	raw, _ := json.Marshal(body)
	url := e.gatewayURL + "/v1/confirmations/" + id + "/decision"
	request, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-AI-Kernel-Signature", e.sign(raw))
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	defer response.Body.Close()
	respBody, _ := io.ReadAll(response.Body)
	w.WriteHeader(response.StatusCode)
	_, _ = w.Write(respBody)
}

func (e *endpoint) validSignature(body []byte, header string) bool {
	const prefix = "sha256="
	if len(header) < len(prefix) || header[:len(prefix)] != prefix {
		return false
	}
	supplied, err := hex.DecodeString(header[len(prefix):])
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, []byte(e.secret))
	_, _ = mac.Write(body)
	return hmac.Equal(supplied, mac.Sum(nil))
}

func (e *endpoint) sign(body []byte) string {
	mac := hmac.New(sha256.New, []byte(e.secret))
	_, _ = mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

var pageTemplate = template.Must(template.New("page").Parse(`<!doctype html>
<html lang="zh-CN"><head><meta charset="utf-8"><title>外部人审确认卡片</title>
<style>
body{font-family:-apple-system,"Segoe UI",sans-serif;background:#f4f6f8;margin:0;padding:24px;color:#1f2937}
.card{background:#fff;border:1px solid #e5e7eb;border-radius:10px;padding:20px 24px;margin-bottom:18px;max-width:760px}
h2{margin:0 0 12px;font-size:18px}
pre{white-space:pre-wrap;word-break:break-word;background:#f9fafb;border:1px solid #eef0f2;border-radius:8px;padding:14px;font-size:13px;line-height:1.6}
button{border:0;border-radius:8px;padding:9px 18px;font-size:14px;margin-right:10px;cursor:pointer}
.approve{background:#1570ef;color:#fff}.reject{background:#fff;color:#b42318;border:1px solid #fda29b}
</style></head><body>
<h1 style="font-size:20px">外部对话端 · 强制人工确认</h1>
{{range .}}
<div class="card"><h2>挑战 {{.ChallengeID}} · {{.RiskLevel}}</h2>
<pre>{{.CardText}}</pre>
<button class="approve" onclick="act('approve','{{.ChallengeID}}')">批准放行</button>
<button class="reject" onclick="act('reject','{{.ChallengeID}}')">拒绝</button>
</div>
{{end}}
<script>
async function act(action,id){
 const r=await fetch('/'+action+'/'+id,{method:'POST'});
 const t=await r.text();alert('HTTP '+r.status+'\n'+t);location.reload();
}
</script></body></html>`))

func renderCards(w http.ResponseWriter, cards []confirmationEvent) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := pageTemplate.Execute(w, cards); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func init() {
	if _, err := os.Stat("."); err != nil {
		log.Fatal(err)
	}
}
