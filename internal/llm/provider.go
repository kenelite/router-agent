package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"router-agent/internal/core"
	"router-agent/internal/nlu"
	"strings"
	"time"
)

// Provider interface for different LLM backends
type Provider interface {
	Generate(ctx context.Context, prompt string, context nlu.Context) (string, error)
	GenerateStream(ctx context.Context, prompt string, context nlu.Context) (<-chan string, error)
}

// OpenAIProvider implements OpenAI API
type OpenAIProvider struct {
	client  *http.Client
	apiKey  string
	model   string
	baseURL string
}

func NewOpenAIProvider(cfg core.Config) *OpenAIProvider {
	return &OpenAIProvider{
		client:  &http.Client{Timeout: 30 * time.Second},
		apiKey:  cfg.LLM.APIKey,
		model:   cfg.LLM.Model,
		baseURL: cfg.LLM.Endpoint,
	}
}

func (p *OpenAIProvider) Generate(ctx context.Context, prompt string, context nlu.Context) (string, error) {
	systemPrompt := buildSystemPrompt(context)

	reqBody := map[string]interface{}{
		"model": p.model,
		"messages": []map[string]string{
			{"role": "system", "content": systemPrompt},
			{"role": "user", "content": prompt},
		},
		"max_tokens":  500,
		"temperature": 0.7,
	}

	jsonData, _ := json.Marshal(reqBody)
	req, _ := http.NewRequestWithContext(ctx, "POST", p.baseURL+"/v1/chat/completions", bytes.NewBuffer(jsonData))
	req.Header.Set("Authorization", "Bearer "+p.apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := p.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		return "", fmt.Errorf("openai API error: %d", resp.StatusCode)
	}

	var result struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", err
	}

	if len(result.Choices) == 0 {
		return "", fmt.Errorf("no response from OpenAI")
	}

	return result.Choices[0].Message.Content, nil
}

func (p *OpenAIProvider) GenerateStream(ctx context.Context, prompt string, context nlu.Context) (<-chan string, error) {
	// Simplified streaming implementation
	ch := make(chan string, 1)
	go func() {
		defer close(ch)
		result, err := p.Generate(ctx, prompt, context)
		if err != nil {
			ch <- fmt.Sprintf("Error: %v", err)
		} else {
			ch <- result
		}
	}()
	return ch, nil
}

// OllamaProvider implements Ollama API
type OllamaProvider struct {
	client  *http.Client
	baseURL string
	model   string
}

func NewOllamaProvider(cfg core.Config) *OllamaProvider {
	return &OllamaProvider{
		client:  &http.Client{Timeout: 60 * time.Second},
		baseURL: cfg.LLM.Endpoint,
		model:   cfg.LLM.Model,
	}
}

func (p *OllamaProvider) Generate(ctx context.Context, prompt string, context nlu.Context) (string, error) {
	systemPrompt := buildSystemPrompt(context)
	fullPrompt := fmt.Sprintf("%s\n\nUser: %s\nAssistant:", systemPrompt, prompt)

	reqBody := map[string]interface{}{
		"model":  p.model,
		"prompt": fullPrompt,
		"stream": false,
	}

	jsonData, _ := json.Marshal(reqBody)
	req, _ := http.NewRequestWithContext(ctx, "POST", p.baseURL+"/api/generate", bytes.NewBuffer(jsonData))
	req.Header.Set("Content-Type", "application/json")

	resp, err := p.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		return "", fmt.Errorf("ollama API error: %d", resp.StatusCode)
	}

	var result struct {
		Response string `json:"response"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", err
	}

	return strings.TrimSpace(result.Response), nil
}

func (p *OllamaProvider) GenerateStream(ctx context.Context, prompt string, context nlu.Context) (<-chan string, error) {
	systemPrompt := buildSystemPrompt(context)
	fullPrompt := fmt.Sprintf("%s\n\nUser: %s\nAssistant:", systemPrompt, prompt)

	reqBody := map[string]interface{}{
		"model":  p.model,
		"prompt": fullPrompt,
		"stream": true,
	}

	jsonData, _ := json.Marshal(reqBody)
	req, _ := http.NewRequestWithContext(ctx, "POST", p.baseURL+"/api/generate", bytes.NewBuffer(jsonData))
	req.Header.Set("Content-Type", "application/json")

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}

	ch := make(chan string, 10)
	go func() {
		defer close(ch)
		defer resp.Body.Close()

		decoder := json.NewDecoder(resp.Body)
		for {
			var result struct {
				Response string `json:"response"`
				Done     bool   `json:"done"`
			}

			if err := decoder.Decode(&result); err != nil {
				if err == io.EOF {
					break
				}
				ch <- fmt.Sprintf("Error: %v", err)
				break
			}

			if result.Response != "" {
				ch <- result.Response
			}

			if result.Done {
				break
			}
		}
	}()

	return ch, nil
}

// LocalTemplateProvider implements local template-based responses
type LocalTemplateProvider struct{}

func NewLocalTemplateProvider() *LocalTemplateProvider {
	return &LocalTemplateProvider{}
}

func (p *LocalTemplateProvider) Generate(ctx context.Context, prompt string, context nlu.Context) (string, error) {
	return LocalTemplate(context.Intent, prompt, context), nil
}

func (p *LocalTemplateProvider) GenerateStream(ctx context.Context, prompt string, context nlu.Context) (<-chan string, error) {
	ch := make(chan string, 1)
	go func() {
		defer close(ch)
		result, _ := p.Generate(ctx, prompt, context)
		ch <- result
	}()
	return ch, nil
}

// ProviderRouter selects appropriate provider based on configuration
type ProviderRouter struct {
	providers       map[string]Provider
	defaultProvider string
}

func NewProviderRouter(cfg core.Config) *ProviderRouter {
	router := &ProviderRouter{
		providers:       make(map[string]Provider),
		defaultProvider: cfg.LLM.Provider,
	}

	// Register available providers
	router.providers["local"] = NewLocalTemplateProvider()

	if cfg.LLM.Endpoint != "" {
		if cfg.LLM.Provider == "openai" && cfg.LLM.APIKey != "" {
			router.providers["openai"] = NewOpenAIProvider(cfg)
		} else if cfg.LLM.Provider == "ollama" {
			router.providers["ollama"] = NewOllamaProvider(cfg)
		}
	}

	return router
}

func (r *ProviderRouter) Generate(ctx context.Context, prompt string, context nlu.Context) (string, error) {
	provider, exists := r.providers[r.defaultProvider]
	if !exists {
		provider = r.providers["local"] // fallback
	}
	return provider.Generate(ctx, prompt, context)
}

func (r *ProviderRouter) GenerateStream(ctx context.Context, prompt string, context nlu.Context) (<-chan string, error) {
	provider, exists := r.providers[r.defaultProvider]
	if !exists {
		provider = r.providers["local"] // fallback
	}
	return provider.GenerateStream(ctx, prompt, context)
}

// buildSystemPrompt creates context-aware system prompt
func buildSystemPrompt(ctx nlu.Context) string {
	var parts []string

	parts = append(parts, "You are a helpful home AI assistant running on a router. You help manage family information, inventory, events, and answer questions about household matters.")

	if ctx.Member != nil {
		parts = append(parts, fmt.Sprintf("Current user: %s", ctx.Member.Name))
		if len(ctx.Member.Allergies) > 0 {
			parts = append(parts, fmt.Sprintf("Allergies: %s", strings.Join(ctx.Member.Allergies, ", ")))
		}
		if len(ctx.Member.Diet) > 0 {
			parts = append(parts, fmt.Sprintf("Diet preferences: %s", strings.Join(ctx.Member.Diet, ", ")))
		}
		if ctx.Member.HealthNotes != "" {
			parts = append(parts, fmt.Sprintf("Health notes: %s", ctx.Member.HealthNotes))
		}
	}

	if len(ctx.Items) > 0 {
		parts = append(parts, "Current inventory:")
		for _, item := range ctx.Items {
			parts = append(parts, fmt.Sprintf("- %s: %.1f %s @ %s", item.Name, item.Qty, item.Unit, item.Location))
		}
	}

	if len(ctx.Events) > 0 {
		parts = append(parts, "Upcoming events:")
		for _, event := range ctx.Events {
			parts = append(parts, fmt.Sprintf("- %s @ %s (participants: %s)", event.Title, event.When, strings.Join(event.Who, ", ")))
		}
	}

	parts = append(parts, "Respond in Chinese unless asked otherwise. Be helpful, concise, and family-friendly.")

	return strings.Join(parts, "\n")
}

// Legacy function for backward compatibility
func LocalTemplate(intent nlu.Intent, q string, ctx nlu.Context) string {
	switch intent {
	case nlu.IntentDiet:
		return dietSuggest(q, ctx)
	case nlu.IntentInventory:
		return inventoryAnswer(q, ctx)
	case nlu.IntentSchedule:
		return scheduleAnswer(q, ctx)
	default:
		return fallbackAnswer(q, ctx)
	}
}

func dietSuggest(q string, ctx nlu.Context) string {
	name := ctx.User
	member := ctx.Member
	if member != nil && member.Name != "" {
		name = member.Name
	}

	var dietPrefs, avoidList []string
	if member != nil {
		dietPrefs = append(dietPrefs, member.Diet...)
		avoidList = append(avoidList, member.Allergies...)
		avoidList = append(avoidList, member.Dislikes...)
	}

	avoidSet := map[string]struct{}{}
	for _, a := range avoidList {
		if strings.TrimSpace(a) != "" {
			avoidSet[strings.TrimSpace(a)] = struct{}{}
		}
	}

	// Light/low-oil suggestion if stomach/GERD mentioned in health notes
	lightCooking := false
	if member != nil {
		hs := strings.ToLower(member.HealthNotes)
		if strings.Contains(hs, "胃") || strings.Contains(hs, "清淡") || strings.Contains(hs, "少油") {
			lightCooking = true
		}
	}

	// Quick inventory probes by substring
	has := func(keyword string) bool {
		kw := strings.TrimSpace(keyword)
		if kw == "" {
			return false
		}
		for _, it := range ctx.Items {
			if strings.Contains(it.Name, kw) {
				return true
			}
		}
		return false
	}

	// Helper to gate suggestions by both avoid list and inventory
	canMake := func(ingredients ...string) bool {
		for _, ing := range ingredients {
			for avoid := range avoidSet {
				if avoid != "" && strings.Contains(ing, avoid) {
					return false
				}
			}
			if !has(ing) {
				return false
			}
		}
		return true
	}

	suggestions := []string{}

	vegPref := hasAnyFold(dietPrefs, []string{"vegetarian", "vegan", "素", "纯素"})
	lowCarb := hasAnyFold(dietPrefs, []string{"low-carb", "低碳"})
	highProtein := hasAnyFold(dietPrefs, []string{"high-protein", "高蛋白"})

	// Vegetarian / light options
	if vegPref {
		if canMake("豆腐") && has("菜") {
			suggestions = append(suggestions, "清炒蔬菜+煎豆腐")
		}
		if has("面") && has("菜") {
			suggestions = append(suggestions, "番茄蔬菜意面/清汤面")
		}
		if has("米") && has("菜") {
			suggestions = append(suggestions, "蔬菜炒饭（少油少盐）")
		}
	}

	// Omnivore options
	if !vegPref {
		if canMake("鸡胸", "菜") || (has("鸡") && has("菜")) {
			if lightCooking {
				suggestions = append(suggestions, "清炒时蔬+鸡胸肉（少油少辣）")
			} else {
				suggestions = append(suggestions, "黑椒鸡胸+蔬菜沙拉/米饭")
			}
		}
		if canMake("鸡蛋", "菜") {
			suggestions = append(suggestions, "西红柿炒蛋+青菜")
		}
	}

	// Carbs choice
	carb := "米饭"
	if lowCarb {
		carb = "花椰菜米/多蔬菜替代主食"
	}
	if has("面") && !lowCarb {
		carb = "面条"
	}

	// Protein emphasis
	if highProtein && !vegPref {
		if has("鸡胸") {
			suggestions = prependIfMissing(suggestions, "香煎鸡胸+沙拉")
		}
		if has("鸡蛋") {
			suggestions = prependIfMissing(suggestions, "蛋白卷/蔬菜蛋饼")
		}
	}

	// Fallbacks when inventory is sparse
	if len(suggestions) == 0 {
		if vegPref {
			suggestions = append(suggestions, "时令蔬菜拼盘+豆腐汤")
		} else {
			suggestions = append(suggestions, "清炒蔬菜+鸡蛋/鸡胸")
		}
	}

	// Compose output
	avoidLine := strings.Join(avoidList, ", ")
	dietLine := strings.Join(dietPrefs, ", ")
	// Select up to 2-3 options
	if len(suggestions) > 3 {
		suggestions = suggestions[:3]
	}
	for i := range suggestions {
		suggestions[i] = suggestions[i] + " + " + carb
	}

	return fmt.Sprintf("给 %s 的饮食建议：\n- 偏好：%s\n- 忌口：%s\n- 建议：\n  - %s\n%s",
		name, dietLine, avoidLine, strings.Join(suggestions, "\n  - "), "(基于库存与健康备注生成，实际可按口味微调)")
}

// hasAnyFold returns true if any target substring (case-insensitive) appears in any value
func hasAnyFold(values []string, targets []string) bool {
	if len(values) == 0 || len(targets) == 0 {
		return false
	}
	for _, v := range values {
		lv := strings.ToLower(strings.TrimSpace(v))
		if lv == "" {
			continue
		}
		for _, t := range targets {
			lt := strings.ToLower(strings.TrimSpace(t))
			if lt == "" {
				continue
			}
			if strings.Contains(lv, lt) {
				return true
			}
		}
	}
	return false
}

// prependIfMissing adds s to the front if not already present
func prependIfMissing(list []string, s string) []string {
	for _, v := range list {
		if v == s {
			return list
		}
	}
	return append([]string{s}, list...)
}

func inventoryAnswer(q string, ctx nlu.Context) string {
	// naive: extract last word if Chinese; for demo return top few items
	list := []string{}
	for _, it := range ctx.Items {
		list = append(list, fmt.Sprintf("%s: %.2f %s @%s", it.Name, it.Qty, it.Unit, it.Location))
	}
	if len(list) == 0 {
		return "家里库存为空，去补货吧。"
	}
	return "库存速览：\n- " + strings.Join(list, "\n- ")
}

func scheduleAnswer(q string, ctx nlu.Context) string {
	if len(ctx.Events) == 0 {
		return "今天没有记录的家庭事件。"
	}
	var b strings.Builder
	b.WriteString("近期家庭事件：\n")
	for _, ev := range ctx.Events {
		b.WriteString(fmt.Sprintf("- %s @ %s 参与: %v\n", ev.Title, ev.When, ev.Who))
	}
	return b.String()
}

func fallbackAnswer(q string, ctx nlu.Context) string {
	name := ctx.User
	if ctx.Member != nil {
		name = ctx.Member.Name
	}
	return fmt.Sprintf("%s，我记录到你的喜好：%v；你可以问我：'今晚吃什么？家里还有鸡蛋吗？明天有什么安排？'", name, ctx.Member)
}
