package fx

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/sony/gobreaker"
)

type Client struct {
	baseURL string
	httpc   *http.Client
	cb      *gobreaker.CircuitBreaker
	mu      sync.RWMutex
	cache   map[string]cachedRate // key "FROM:TO"
}

type cachedRate struct {
	rate float64
	at   time.Time
	ttl  time.Duration
}

type RateSource string

const (
	RateLive  RateSource = "live"
	RateCache RateSource = "cache"
	RateNone  RateSource = "none"
)

func NewClient(baseURL string) *Client {
	st := gobreaker.Settings{
		Name: "rate-service",
		// Abre depois de 5 falhas consecutivas
		ReadyToTrip: func(c gobreaker.Counts) bool { return c.ConsecutiveFailures >= 5 },
		// Janela de half-open apos 10s
		Timeout: 10 * time.Second,
		// Reinicia os contadores a cada 60s
		Interval: 60 * time.Second,
	}
	return &Client{
		baseURL: baseURL,
		httpc:   &http.Client{Timeout: 2 * time.Second},
		cb:      gobreaker.NewCircuitBreaker(st),
		cache:   make(map[string]cachedRate),
	}
}

func (c *Client) key(from, to string) string { return from + ":" + to }

func (c *Client) getCached(from, to string) (float64, bool) {
	c.mu.RLock()
	v, ok := c.cache[c.key(from, to)]
	c.mu.RUnlock()
	if !ok {
		return 0, false
	}
	if time.Since(v.at) > v.ttl {
		return 0, false
	}
	return v.rate, true
}

func (c *Client) setCached(from, to string, rate float64, ttl time.Duration) {
	c.mu.Lock()
	c.cache[c.key(from, to)] = cachedRate{rate: rate, at: time.Now(), ttl: ttl}
	c.mu.Unlock()
}

func (c *Client) Rate(ctx context.Context, from, to string) (rate float64, src RateSource, err error) {
	// Tentativa "live" via breaker
	result, err := c.cb.Execute(func() (interface{}, error) {
		req, _ := http.NewRequestWithContext(ctx, "GET",
			fmt.Sprintf("%s/rate?from=%s&to=%s", c.baseURL, from, to), nil)
		resp, err := c.httpc.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			return nil, fmt.Errorf("rate status %d", resp.StatusCode)
		}
		var out struct {
			Rate float64 `json:"rate"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			return nil, err
		}

		// Se o breaker estiver fechado e FX responder 200, retorno a taxa live, cacheio por 5 min e converto.
		c.setCached(from, to, out.Rate, 5*time.Minute)
		return out.Rate, nil
	})
	if err == nil {
		return result.(float64), RateLive, nil
	}

	// Se der erro (HTTP ou breaker abriu)
	// Fallback ao cache, ou seja tento pegar do cache (getCached). Se houver, converto com a taxa dele (sem erro)
	if r, ok := c.getCached(from, to); ok {
		return r, RateCache, nil
	}
	return 0, RateNone, errors.New("rate unavailable and no cache")
}
