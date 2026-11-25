package cache

import(
	"net/http"
	"time"
)

type CacheObject struct {
	Response     *http.Response
	ResponseBody []byte
	CreatedAt    time.Time
}

// freash , stale,rotten 
// cache header : max - age = 30 sec, stale-age : 60  seconds
// if time.now().seconds() - createdAt.seconds() <= max-age call cache
// if time.now().seconds() - createdAt.seconds() > max-age && <= stale-age return cache and update cache from the origin
// else call origin and update cache

