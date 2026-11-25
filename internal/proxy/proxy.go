package proxy

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/Santhoshkumar044/proxy_cache/internal/cache"
)

const (
	maxAge = 1800 * time.Second
	swr    = 1800 * time.Second
)

type ProxyResponse struct {
	origin     string
	cache      map[string]*cache.CacheObject
	refreshing map[string]bool

	mu     sync.RWMutex
	client *http.Client
}

func NewProxy(origin string) *ProxyResponse {
	return &ProxyResponse{
		origin:     origin,
		cache:      make(map[string]*cache.CacheObject),
		refreshing: make(map[string]bool),
		client: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// Clears cache
func (p *ProxyResponse) ClearCache() {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.cache = make(map[string]*cache.CacheObject)
}

// Handles incoming HTTP requests
func (p *ProxyResponse) ServeHTTP(w http.ResponseWriter, r *http.Request) {

	cacheKey := r.Method + ":" + r.URL.RequestURI()

	// Only GET requests are cached.
	if r.Method != http.MethodGet {
		p.handleOriginRequest(w, r)

		// Invalidate the corresponding GET cache after mutation.
		if r.Method == http.MethodPost ||
			r.Method == http.MethodPut ||
			r.Method == http.MethodPatch ||
			r.Method == http.MethodDelete {

			getKey := http.MethodGet + ":" + r.URL.RequestURI()

			p.mu.Lock()
			delete(p.cache, getKey)
			p.mu.Unlock()
		}

		return
	}

	// Check cache
	p.mu.RLock()
	cached, ok := p.cache[cacheKey]
	p.mu.RUnlock()

	if ok && cached != nil {
		age := time.Since(cached.CreatedAt)

		// Fresh cache
		if age <= maxAge {
			fmt.Println("Cache HIT:", cacheKey)
			ResponsewithHeaders(w, cached, "HIT")
			return
		}

		// Stale but can still be served
		if age <= maxAge+swr {
			fmt.Println("Cache STALE:", cacheKey)

			ResponsewithHeaders(w, cached, "STALE")

			// Refresh cache in background
			p.RefreshCache(r, cacheKey)
			return
		}
	}

	// Cache miss or expired
	fmt.Println("Cache MISS:", cacheKey)
	p.handleOriginRequest(w, r)
}

// Fetches from origin and writes the response
func (p *ProxyResponse) handleOriginRequest(
	w http.ResponseWriter,
	r *http.Request,
) {
	response, err := p.DoRequestOrigin(r)

	if err != nil {
		http.Error(
			w,
			"Error forwarding request to origin",
			http.StatusBadGateway,
		)
		return
	}

	// Store only successful GET responses
	if r.Method == http.MethodGet &&
		response.Response.StatusCode == http.StatusOK {

		cacheKey := r.Method + ":" + r.URL.RequestURI()

		p.mu.Lock()
		p.cache[cacheKey] = response
		p.mu.Unlock()
	}

	ResponsewithHeaders(w, response, "MISS")
}

// Writes response headers and body
func ResponsewithHeaders(
	w http.ResponseWriter,
	res *cache.CacheObject,
	cacheStatus string,
) {
	fmt.Println("Cache status:", cacheStatus)

	for k, v := range res.Response.Header {
		w.Header()[k] = append([]string(nil), v...)
	}

	// Cache-Control directives
	w.Header().Set(
		"Cache-Control",
		"max-age=1800, stale-while-revalidate=1800",
	)

	w.Header().Set("X-Cache", cacheStatus)

	w.WriteHeader(res.Response.StatusCode)

	_, err := w.Write(res.ResponseBody)
	if err != nil {
		fmt.Println("Error writing response:", err)
	}
}

// Fetches response from origin
func (p *ProxyResponse) DoRequestOrigin(
	r *http.Request,
) (*cache.CacheObject, error) {

	originURL := p.origin + r.URL.RequestURI()

	req, err := http.NewRequestWithContext(
		r.Context(),
		r.Method,
		originURL,
		r.Body,
	)

	if err != nil {
		return nil, err
	}

	req.Header = r.Header.Clone()

	response, err := p.client.Do(req)

	if err != nil {
		return nil, err
	}

	defer response.Body.Close()

	body, err := io.ReadAll(response.Body)

	if err != nil {
		return nil, err
	}

	// Keep response metadata, but don't retain the closed body.
	response.Header = response.Header.Clone()
	response.Body = nil

	return &cache.CacheObject{
		Response:     response,
		ResponseBody: body,
		CreatedAt:    time.Now(),
	}, nil
}

// Refreshes stale cache in the background
func (p *ProxyResponse) RefreshCache(
	r *http.Request,
	cacheKey string,
) {
	// Prevent multiple refreshes for the same key
	p.mu.Lock()

	if p.refreshing[cacheKey] {
		p.mu.Unlock()
		return
	}

	p.refreshing[cacheKey] = true
	p.mu.Unlock()

	defer func() {
		p.mu.Lock()
		delete(p.refreshing, cacheKey)
		p.mu.Unlock()
	}()

	// Don't depend on the original client's context.
	ctx, cancel := context.WithTimeout(
		context.Background(),
		30*time.Second,
	)
	defer cancel()

	backgroundRequest := r.Clone(ctx)
	backgroundRequest.Body = nil

	response, err := p.DoRequestOrigin(backgroundRequest)
	if err != nil {
		fmt.Println("Background refresh failed:", err)
		return
	}

	if response.Response.StatusCode != http.StatusOK {
		fmt.Println("Background refresh returned:", response.Response.StatusCode)
		return
	}

	// Update cache
	p.mu.Lock()
	p.cache[cacheKey] = response
	p.mu.Unlock()

	fmt.Println("Cache refreshed:", cacheKey)
}
