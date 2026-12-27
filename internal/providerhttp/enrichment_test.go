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
 "github.com/mcqwyhud/unified-service-tool/internal/operations"
 "github.com/mcqwyhud/unified-service-tool/internal/workflow"
)

func TestGenericResponseEnrichments(t *testing.T) {
 server:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  w.Header().Set("Content-Type","application/json")
  switch r.URL.Path {
  case "/plans": _,_=w.Write([]byte(`{"plans":[{"id":"a"},{"id":"b"}]}`))
  case "/prices":
   if r.URL.Query().Get("zone")!="west" {t.Errorf("unexpected query: %s",r.URL.RawQuery)}
   _,_=w.Write([]byte(`{"prices":{"a":{"amount":7}}}`))
  case "/detail": _,_=w.Write([]byte(`{"id":"x","zone":"west"}`))
  case "/disks":
   if r.URL.Query().Get("zone")!="west" {t.Errorf("unexpected query: %s",r.URL.RawQuery)}
   _,_=w.Write([]byte(`{"data":{"items":[{"id":"disk1"}]}}`))
  default: http.NotFound(w,r)
  }
 }));defer server.Close()
 cfg:=providerconfig.Config{SchemaVersion:"1",Provider:providerconfig.Provider{ID:"demo",Name:"Demo"},API:providerconfig.API{BaseURL:server.URL,AllowedHosts:[]string{"127.0.0.1"},Timeout:providerconfig.Duration(5*time.Second)},Operations:map[string]providerconfig.Operation{
 "plans":{Effect:"read",Method:"GET",Path:"/plans",ResponseCollectionPath:"plans",ResponseItemMapping:map[string]string{"id":"id"},ResponseEnrichments:[]providerconfig.Enrichment{{Method:"GET",Path:"/prices",ForEach:"items",SkipMissing:true,QueryTemplates:map[string]string{"zone":"{{input.zone}}"},ResponseMapping:map[string]string{"price.amount":"response.prices.{{item.id}}.amount"}}}},
 "detail":{Effect:"read",Method:"GET",Path:"/detail",ResponseMapping:map[string]string{"id":"id","attributes.zone":"zone"},ResponseEnrichments:[]providerconfig.Enrichment{{Method:"GET",Path:"/disks",QueryMapping:map[string]string{"zone":"result.attributes.zone"},ResponseCollectionPath:"data.items",ResponseItemMapping:map[string]string{"id":"id"},TargetPath:"attributes.disks"}}},
 }}
 p,err:=New(cfg,providerruntime.New(server.Client()));if err!=nil{t.Fatal(err)}
 raw,err:=p.CallWorkflow(context.Background(),"plans",json.RawMessage(`{"zone":"west"}`));if err!=nil{t.Fatal(err)}
 var plans struct{Items []map[string]any `json:"items"`};if err=json.Unmarshal(raw,&plans);err!=nil{t.Fatal(err)}
 if len(plans.Items)!=2 || plans.Items[0]["price"].(map[string]any)["amount"]!=float64(7) || plans.Items[1]["price"]!=nil {t.Fatalf("unexpected plans: %s",raw)}
 raw,err=p.CallWorkflow(context.Background(),"detail",nil);if err!=nil{t.Fatal(err)}
 var detail struct{Attributes struct{Disks []struct{ID string `json:"id"`} `json:"disks"`} `json:"attributes"`};if err=json.Unmarshal(raw,&detail);err!=nil{t.Fatal(err)}
 if len(detail.Attributes.Disks)!=1 || detail.Attributes.Disks[0].ID!="disk1"{t.Fatalf("unexpected detail: %s",raw)}
}

func TestComposedDestructiveWorkflowAndSchema(t *testing.T) {
 calls:=0
 server:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){calls++;w.Header().Set("Content-Type","application/json");_,_=w.Write([]byte(`{"id":"ok"}`))}));defer server.Close()
 cfg:=providerconfig.Config{SchemaVersion:"1",Provider:providerconfig.Provider{ID:"demo",Name:"Demo"},API:providerconfig.API{BaseURL:server.URL,AllowedHosts:[]string{"127.0.0.1"},Timeout:providerconfig.Duration(5*time.Second)},Operations:map[string]providerconfig.Operation{
 "create":{Effect:"write",Method:"POST",Path:"/create"},
 "remove":{Effect:"destructive",Method:"DELETE",Path:"/remove"},
 },Workflows:map[string]workflow.Definition{"sequence":{Version:"1",InputSchema:map[string]any{"type":"object","properties":map[string]any{"name":map[string]any{"type":"string"}},"required":[]any{"name"}},Steps:[]workflow.Step{{ID:"first",Operation:"create"},{ID:"second",Operation:"create"},{ID:"last",Operation:"remove"}},Output:map[string]any{"id":"{{steps.last.id}}"}}}}
 p,err:=New(cfg,providerruntime.New(server.Client()));if err!=nil{t.Fatal(err)}
 svc,err:=operations.NewService(p);if err!=nil{t.Fatal(err)}
 schema,err:=svc.ComposedWorkflowSchema("demo","sequence");if err!=nil || !json.Valid(schema){t.Fatalf("schema: %s %v",schema,err)}
 if _,err=svc.DestroyComposedWorkflow(context.Background(),"demo","sequence","key",json.RawMessage(`{}`));err==nil{t.Fatal("expected input validation failure")}
 input:=json.RawMessage(`{"name":"test"}`)
 if _,err=svc.ExecuteComposedWorkflow(context.Background(),"demo","sequence","key",input);err==nil{t.Fatal("expected destructive operation rejection")}
 for i:=0;i<2;i++ {if _,err=svc.DestroyComposedWorkflow(context.Background(),"demo","sequence","key",input);err!=nil{t.Fatal(err)}}
 if calls!=3 {t.Fatalf("expected 3 calls, got %d",calls)}
}
