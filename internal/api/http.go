package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"router-agent/internal/core"
	"router-agent/internal/homeassistant"
	"router-agent/internal/kb"
	"router-agent/internal/llm"
	"router-agent/internal/memory"
	"router-agent/internal/nlu"
	"router-agent/internal/rag"
)

type mux struct {
	cfg       *core.Config
	store     *memory.Store
	kb        *rag.KnowledgeBase
	llmRouter *llm.ProviderRouter
	ha        *homeassistant.Client
}

func NewMux(cfg *core.Config, store *memory.Store) http.Handler {
	// Initialize optional services used by API endpoints
	embedder := rag.NewEmbeddingRouter(*cfg)
	kbase := rag.NewKnowledgeBase(embedder)
	llmRouter := llm.NewProviderRouter(*cfg)
	haClient := homeassistant.NewClient(*cfg)

	m := &mux{cfg: cfg, store: store, kb: kbase, llmRouter: llmRouter, ha: haClient}

	// Load persisted KB documents into in-memory vector store (if any)
	if persisted, err := store.ListKBDocuments(); err == nil {
		if len(persisted) > 0 {
			docs := make([]rag.Document, 0, len(persisted))
			for _, d := range persisted {
				docs = append(docs, rag.Document{ID: d.ID, Content: d.Content, Metadata: d.Metadata, Embedding: d.Embedding})
			}
			m.kb.LoadPreembeddedDocuments(docs)
		}
	}
	mx := http.NewServeMux()
	mx.HandleFunc("/api/v1/chat", m.auth(m.handleChat))
	mx.HandleFunc("/api/v1/members", m.auth(m.handleMembers))
	mx.HandleFunc("/api/v1/inventory", m.auth(m.handleInventory))
	mx.HandleFunc("/api/v1/events", m.auth(m.handleEvents))
	// YAML import/export
	mx.HandleFunc("/api/v1/import/yaml", m.auth(m.handleImportYAML))
	mx.HandleFunc("/api/v1/export/yaml", m.auth(m.handleExportYAML))
	// Knowledge base (RAG)
	mx.HandleFunc("/api/v1/kb/upload", m.auth(m.handleKbUpload))
	mx.HandleFunc("/api/v1/kb/search", m.auth(m.handleKbSearch))
	// Home Assistant
	mx.HandleFunc("/api/v1/homeassistant/state", m.auth(m.handleHAState))
	mx.HandleFunc("/api/v1/homeassistant/command", m.auth(m.handleHACommand))
	mx.HandleFunc("/", m.serveIndex)
	return mx
}

func (m *mux) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tok := r.Header.Get("Authorization")
		if m.cfg.Token != "" && !strings.HasSuffix(tok, m.cfg.Token) {
			w.WriteHeader(401)
			_, _ = w.Write([]byte("unauthorized"))
			return
		}
		next(w, r)
	}
}

func (m *mux) serveIndex(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	io.WriteString(w, `<html><body><h1>router-agent (Home AI)</h1>
	<form method=post action='/api/v1/chat' onsubmit='event.preventDefault();fetch("/api/v1/chat",{method:"POST",headers:{"Content-Type":"application/json"},body:JSON.stringify({user:document.getElementById("u").value,q:document.getElementById("q").value})}).then(r=>r.json()).then(x=>document.getElementById("out").textContent=JSON.stringify(x,null,2));'>
	User:<input id=u value='ken'/> Question:<input id=q value='今晚吃什么?'/><button>Ask</button></form>
	<pre id=out></pre></body></html>`)
}

type chatReq struct {
	User string `json:"user"`
	Q    string `json:"q"`
}
type chatResp struct {
	Answer  string `json:"answer"`
	Context any    `json:"context,omitempty"`
}

func (m *mux) handleChat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(405)
		return
	}
	var req chatReq
	_ = json.NewDecoder(r.Body).Decode(&req)
	if req.User == "" {
		req.User = "guest"
	}

	mems, _ := m.store.ListMembers()
	items, _ := m.store.ListItems()
	events, _ := m.store.ListEvents()

	intent := nlu.Detect(req.Q)
	ctx := nlu.BuildContext(intent, req.User, mems, items, events)

	// Use provider router; fallback to local template on error
	answer, err := m.llmRouter.Generate(r.Context(), req.Q, ctx)
	if err != nil {
		answer = llm.LocalTemplate(intent, req.Q, ctx)
	}

	writeJSON(w, 200, chatResp{Answer: answer, Context: ctx})
}

func (m *mux) handleMembers(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		mem, _ := m.store.ListMembers()
		writeJSON(w, 200, mem)
		return
	}
	if r.Method == http.MethodPost {
		var v memory.Member
		_ = json.NewDecoder(r.Body).Decode(&v)
		_ = m.store.UpsertMember(v)
		writeJSON(w, 200, map[string]string{"status": "ok"})
		return
	}
	w.WriteHeader(405)
}

func (m *mux) handleInventory(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		it, _ := m.store.ListItems()
		writeJSON(w, 200, it)
		return
	}
	if r.Method == http.MethodPost {
		var v memory.Item
		_ = json.NewDecoder(r.Body).Decode(&v)
		_ = m.store.UpsertItem(v)
		writeJSON(w, 200, map[string]string{"status": "ok"})
		return
	}
	w.WriteHeader(405)
}

func (m *mux) handleEvents(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		ev, _ := m.store.ListEvents()
		writeJSON(w, 200, ev)
		return
	}
	if r.Method == http.MethodPost {
		var v memory.Event
		_ = json.NewDecoder(r.Body).Decode(&v)
		_ = m.store.UpsertEvent(v)
		writeJSON(w, 200, map[string]string{"status": "ok"})
		return
	}
	w.WriteHeader(405)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// --- YAML import/export ---

func (m *mux) handleImportYAML(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(405)
		return
	}
	bundle, err := kb.ParseYAML(r.Body)
	if err != nil {
		w.WriteHeader(400)
		_, _ = w.Write([]byte(fmt.Sprintf("invalid yaml: %v", err)))
		return
	}

	// Members
	for _, mm := range bundle.Members {
		var mem memory.Member
		if v, ok := mm["name"].(string); ok {
			mem.Name = v
		}
		mem.Allergies = toStringSlice(mm["allergies"])
		mem.Dislikes = toStringSlice(mm["dislikes"])
		mem.Diet = toStringSlice(mm["diet"])
		if v, ok := mm["health_notes"].(string); ok {
			mem.HealthNotes = v
		}
		mem.CalendarURLs = toStringSlice(mm["calendar_urls"])
		if slp, ok := mm["sleep"].(map[string]any); ok {
			if v, ok2 := slp["bed"].(string); ok2 {
				mem.Sleep.Bed = v
			}
			if v, ok2 := slp["wake"].(string); ok2 {
				mem.Sleep.Wake = v
			}
		}
		mem.Tags = toStringSlice(mm["tags"])
		_ = m.store.UpsertMember(mem)
	}

	// Inventory
	for _, ii := range bundle.Inventory {
		var it memory.Item
		if v, ok := ii["name"].(string); ok {
			it.Name = v
		}
		it.Qty = toFloat(ii["qty"])
		if v, ok := ii["unit"].(string); ok {
			it.Unit = v
		}
		if v, ok := ii["location"].(string); ok {
			it.Location = v
		}
		it.Tags = toStringSlice(ii["tags"])
		if v, ok := ii["min_threshold"]; ok {
			it.MinThreshold = toFloat(v)
		}
		if v, ok := ii["alert_enabled"].(bool); ok {
			it.AlertEnabled = v
		}
		_ = m.store.UpsertItem(it)
	}

	// Events
	for _, ee := range bundle.Events {
		var ev memory.Event
		if v, ok := ee["id"].(string); ok {
			ev.ID = v
		}
		if v, ok := ee["title"].(string); ok {
			ev.Title = v
		}
		if v, ok := ee["when"].(string); ok {
			ev.When = v
		}
		if v, ok := ee["notes"].(string); ok {
			ev.Notes = v
		}
		ev.Who = toStringSlice(ee["who"])
		ev.Tags = toStringSlice(ee["tags"])
		_ = m.store.UpsertEvent(ev)
	}

	writeJSON(w, 200, map[string]string{"status": "ok"})
}

func (m *mux) handleExportYAML(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(405)
		return
	}
	members, _ := m.store.ListMembers()
	items, _ := m.store.ListItems()
	events, _ := m.store.ListEvents()

	var b kb.Bundle
	// Members
	for _, mem := range members {
		mm := map[string]any{
			"name":          mem.Name,
			"allergies":     mem.Allergies,
			"dislikes":      mem.Dislikes,
			"diet":          mem.Diet,
			"health_notes":  mem.HealthNotes,
			"sleep":         map[string]any{"bed": mem.Sleep.Bed, "wake": mem.Sleep.Wake},
			"tags":          mem.Tags,
			"calendar_urls": mem.CalendarURLs,
		}
		b.Members = append(b.Members, mm)
	}
	// Inventory
	for _, it := range items {
		ii := map[string]any{
			"name":          it.Name,
			"qty":           it.Qty,
			"unit":          it.Unit,
			"location":      it.Location,
			"tags":          it.Tags,
			"min_threshold": it.MinThreshold,
			"alert_enabled": it.AlertEnabled,
		}
		b.Inventory = append(b.Inventory, ii)
	}
	// Events
	for _, ev := range events {
		ee := map[string]any{
			"id":    ev.ID,
			"title": ev.Title,
			"when":  ev.When,
			"who":   ev.Who,
			"notes": ev.Notes,
			"tags":  ev.Tags,
		}
		b.Events = append(b.Events, ee)
	}

	out, err := kb.ToYAML(&b)
	if err != nil {
		w.WriteHeader(500)
		_, _ = w.Write([]byte(err.Error()))
		return
	}
	w.Header().Set("Content-Type", "text/yaml; charset=utf-8")
	_, _ = io.WriteString(w, out)
}

// --- Knowledge Base (RAG) ---

func (m *mux) handleKbUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(405)
		return
	}
	if err := r.ParseMultipartForm(10 << 20); err != nil {
		w.WriteHeader(400)
		_, _ = w.Write([]byte("invalid multipart form"))
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		w.WriteHeader(400)
		_, _ = w.Write([]byte("file not provided"))
		return
	}
	defer file.Close()
	if err := m.kb.AddFile(r.Context(), file, header); err != nil {
		w.WriteHeader(500)
		_, _ = w.Write([]byte(err.Error()))
		return
	}
	// Persist all chunks (idempotent by ID)
	for _, d := range m.kb.GetAllDocuments() {
		_ = m.store.UpsertKBDocument(memory.KBDocument{ID: d.ID, Content: d.Content, Metadata: d.Metadata, Embedding: d.Embedding})
	}
	writeJSON(w, 200, m.kb.GetStats())
}

func (m *mux) handleKbSearch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(405)
		return
	}
	q := r.URL.Query().Get("q")
	if strings.TrimSpace(q) == "" {
		w.WriteHeader(400)
		_, _ = w.Write([]byte("missing q"))
		return
	}
	topK := 5
	if v := r.URL.Query().Get("top_k"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			topK = n
		}
	}
	res, err := m.kb.Query(r.Context(), q, topK)
	if err != nil {
		w.WriteHeader(500)
		_, _ = w.Write([]byte(err.Error()))
		return
	}
	writeJSON(w, 200, map[string]any{"results": res})
}

// --- Home Assistant ---

func (m *mux) handleHAState(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(405)
		return
	}
	entity := r.URL.Query().Get("entity")
	if entity == "" {
		w.WriteHeader(400)
		_, _ = w.Write([]byte("missing entity"))
		return
	}
	st, err := m.ha.GetEntityState(r.Context(), entity)
	if err != nil {
		w.WriteHeader(502)
		_, _ = w.Write([]byte(err.Error()))
		return
	}
	writeJSON(w, 200, st)
}

func (m *mux) handleHACommand(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(405)
		return
	}
	var req struct {
		Domain  string         `json:"domain"`
		Service string         `json:"service"`
		Data    map[string]any `json:"data"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.WriteHeader(400)
		return
	}
	if req.Domain == "" || req.Service == "" {
		w.WriteHeader(400)
		_, _ = w.Write([]byte("missing domain/service"))
		return
	}
	if req.Data == nil {
		req.Data = map[string]any{}
	}
	if err := m.ha.CallService(r.Context(), homeassistant.ServiceCall{Domain: req.Domain, Service: req.Service, Data: req.Data}); err != nil {
		w.WriteHeader(502)
		_, _ = w.Write([]byte(err.Error()))
		return
	}
	writeJSON(w, 200, map[string]string{"status": "ok"})
}

// --- helpers ---

func toStringSlice(v any) []string {
	switch t := v.(type) {
	case nil:
		return nil
	case []string:
		return t
	case []any:
		out := make([]string, 0, len(t))
		for _, e := range t {
			if s, ok := e.(string); ok {
				out = append(out, s)
			}
		}
		return out
	case string:
		if strings.TrimSpace(t) == "" {
			return nil
		}
		parts := strings.Split(t, ",")
		for i := range parts {
			parts[i] = strings.TrimSpace(parts[i])
		}
		return parts
	default:
		return nil
	}
}

func toFloat(v any) float64 {
	switch t := v.(type) {
	case nil:
		return 0
	case float64:
		return t
	case float32:
		return float64(t)
	case int:
		return float64(t)
	case int64:
		return float64(t)
	case json.Number:
		f, _ := t.Float64()
		return f
	case string:
		f, _ := strconv.ParseFloat(t, 64)
		return f
	default:
		return 0
	}
}
