package providerhttp

import (
 "context"
 "encoding/json"
 "net/http"
 "net/http/httptest"
 "testing"
 "time"
 "github.com/mcqwyhud/unified-service-tool/internal/providerconfig"
 "github.com/mcqwyhud/unified-service-tool/internal/providerruntime"
)
func TestDestructiveNoContent(t *testing.T) {
 server:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){w.WriteHeader(http.StatusNoContent)}));defer server.Close()
 cfg:=providerconfig.Config{SchemaVersion:"1",Provider:providerconfig.Provider{ID:"demo",Name:"Demo"},API:providerconfig.API{BaseURL:server.URL,AllowedHosts:[]string{"127.0.0.1"},Timeout:providerconfig.Duration(5*time.Second)},Operations:map[string]providerconfig.Operation{"remove":{Effect:"destructive",Method:"DELETE",Path:"/item",SuccessStatus:[]int{204}}}}
 p,err:=New(cfg,providerruntime.New(server.Client()));if err!=nil{t.Fatal(err)}
 raw,err:=p.ExecuteDestructiveWorkflow(context.Background(),"remove",nil);if err!=nil || string(raw)!="null" || !json.Valid(raw){t.Fatalf("response: %s %v",raw,err)}
}
