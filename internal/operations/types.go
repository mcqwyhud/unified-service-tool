package operations

const (
 CachePrefer = "prefer"
 CacheRefresh = "refresh"
 CacheBypass = "bypass"
)
type CachePolicy struct { Mode string `json:"mode,omitempty"` }
