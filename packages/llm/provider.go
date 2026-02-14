package llm

import (
	"encoding/json"
	"net/http"
	"sync"
)

const (
	ProviderOpenAI    = "openai"
	ProviderAnthropic = "anthropic"
)

const (
	DefaultOpenAIBaseURL    = "https://api.openai.com/v1"
	DefaultAnthropicBaseURL = "https://api.anthropic.com/v1"
)

type ProviderConfig struct {
	Provider   string          `json:"provider"`
	APIKey     string          `json:"api_key"`
	BaseURL    string          `json:"base_url,omitempty"`
	HTTPClient *http.Client     `json:"-"`
	Model       string          `json:"model,omitempty"`
	Extra       map[string]any    `json:"extra,omitempty"`
}

func ProviderConfigFromJSON(jsonStr string) (*ProviderConfig, error) {
	var cfg ProviderConfig
	if err := json.Unmarshal([]byte(jsonStr), &cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func NewProviderConfig(provider, apiKey string) *ProviderConfig {
	return &ProviderConfig{
		Provider: provider,
		APIKey:   apiKey,
	}
}

func (c *ProviderConfig) WithModel(model string) *ProviderConfig {
	c.Model = model
	return c
}

func (c *ProviderConfig) WithBaseURL(url string) *ProviderConfig {
	c.BaseURL = url
	return c
}

func (c *ProviderConfig) WithHTTPClient(client *http.Client) *ProviderConfig {
	c.HTTPClient = client
	return c
}

func (c *ProviderConfig) WithExtra(extra map[string]any) *ProviderConfig {
	c.Extra = extra
	return c
}

func (c *ProviderConfig) GetBaseURL() string {
	if c.BaseURL != "" {
		return c.BaseURL
	}
	switch c.Provider {
	case ProviderOpenAI:
		return DefaultOpenAIBaseURL
	case ProviderAnthropic:
		return DefaultAnthropicBaseURL
	default:
		return ""
	}
}

func (c *ProviderConfig) GetHTTPClient() *http.Client {
	if c.HTTPClient != nil {
		return c.HTTPClient
	}
	return http.DefaultClient
}

type Provider interface {
	Name() string
	Client(config *ProviderConfig) (Client, error)
	Validate(config *ProviderConfig) error
}

type ProviderRegistry struct {
	mu        sync.RWMutex
	providers map[string]Provider
}

func NewProviderRegistry() *ProviderRegistry {
	return &ProviderRegistry{
		providers: make(map[string]Provider),
	}
}

func (r *ProviderRegistry) Register(p Provider) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.providers[p.Name()] = p
}

func (r *ProviderRegistry) Unregister(name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.providers, name)
}

func (r *ProviderRegistry) Get(name string) Provider {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.providers[name]
}

func (r *ProviderRegistry) List() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	names := make([]string, 0, len(r.providers))
	for name := range r.providers {
		names = append(names, name)
	}
	return names
}

func (r *ProviderRegistry) CreateClient(config *ProviderConfig) (Client, error) {
	p := r.Get(config.Provider)
	if p == nil {
		return nil, ErrInvalidProvider
	}
	if err := p.Validate(config); err != nil {
		return nil, err
	}
	return p.Client(config)
}

var DefaultRegistry = NewProviderRegistry()

func RegisterProvider(p Provider) {
	DefaultRegistry.Register(p)
}

func UnregisterProvider(name string) {
	DefaultRegistry.Unregister(name)
}

func GetProvider(name string) Provider {
	return DefaultRegistry.Get(name)
}

func ListProviders() []string {
	return DefaultRegistry.List()
}

func CreateClient(config *ProviderConfig) (Client, error) {
	return DefaultRegistry.CreateClient(config)
}

func MustRegister(p Provider) {
	if p == nil {
		panic("llm: cannot register nil provider")
	}
	if p.Name() == "" {
		panic("llm: provider name cannot be empty")
	}
	RegisterProvider(p)
}

func QuickClient(provider, apiKey, model string) (Client, error) {
	config := &ProviderConfig{
		Provider: provider,
		APIKey:   apiKey,
		Model:    model,
	}
	return CreateClient(config)
}
