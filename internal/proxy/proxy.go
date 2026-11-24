
package proxy

import (
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

type CacheObject struct {
	Response     *http.Response
	ResponseBody []byte
	CreatedAt    time.Time
}

type ProxyResponse struct {
	origin string
	cache  map[string]*CacheObject
	mu     sync.RWMutex
	client *http.Client
}

func NewProxy(origin string) *ProxyResponse {
	return &ProxyResponse{
		origin: origin,
		cache:  make(map[string]*CacheObject),
		client: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// Clears cache
func (p *ProxyResponse) ClearCache() {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.cache = make(map[string]*CacheObject)
}

// Handles incoming HTTP requests
func (p *ProxyResponse) ServeHTTP(w http.ResponseWriter, r *http.Request) {

	cacheKey := r.Method + ":" + r.URL.RequestURI()

	// Check cache
	p.mu.RLock()

	cached, ok := p.cache[cacheKey]

	p.mu.RUnlock()

	if ok {
		fmt.Println("Cache HIT:", cacheKey)

		ResponsewithHeaders(
			w,
			*cached.Response,
			cached.ResponseBody,
			"HIT",
			cacheKey,
		)

		return
	}

	// Cache miss
	fmt.Println("Cache MISS:", cacheKey)

	originURL := p.origin + r.URL.RequestURI()

	req, err := http.NewRequestWithContext(
		r.Context(),
		r.Method,
		originURL,
		r.Body,
	)

	if err != nil {
		http.Error(w, "Error creating request", http.StatusInternalServerError)
		return
	}

	req.Header = r.Header.Clone()

	response, err := p.client.Do(req)

	if err != nil {
		http.Error(w, "Error forwarding request", http.StatusBadGateway)
		return
	}

	defer response.Body.Close()

	body, err := io.ReadAll(response.Body)

	if err != nil {
		http.Error(w, "Error reading response body", http.StatusInternalServerError)
		return
	}

	// Store in cache (only GET responses)
	if r.Method == http.MethodGet && response.StatusCode == http.StatusOK {

		p.mu.Lock()

		p.cache[cacheKey] = &CacheObject{
			Response:     response,
			ResponseBody: body,
			CreatedAt:    time.Now(),
		}

		p.mu.Unlock()
	}

	ResponsewithHeaders(
		w,
		*response,
		body,
		"MISS",
		cacheKey,
	)
}

// Writes response headers and body
func ResponsewithHeaders(
	w http.ResponseWriter,
	res http.Response,
	body []byte,
	cacheHeader string,
	key string,
) {

	fmt.Printf("Cache %s: %s\n", cacheHeader, key)

	for k, v := range res.Header {
		w.Header()[k] = v
	}

	w.Header().Set("X-Cache", cacheHeader)

	w.WriteHeader(res.StatusCode)

	w.Write(body)
}
