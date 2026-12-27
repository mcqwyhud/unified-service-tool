package toolhandler

import (
 "context"
 "encoding/json"
 "errors"
 "strings"
 "testing"
 "github.com/mcqwyhud/unified-service-tool/internal/purchase"
)
type fakeProvider struct { calls int }
func (p *fakeProvider) ID() string { return "fake" }
func (p *fakeProvider) Discover(context.Context,purchase.Request)([]purchase.Offer,error){return nil,nil}
func (p *fakeProvider) Purchase(context.Context,purchase.Request,purchase.Offer)(purchase.Order,error){return purchase.Order{},errors.New("unused")}
func (p *fakeProvider) ValidateWorkflow(op string,_ json.RawMessage) error { if op!="create" {return errors.New("invalid operation")}; return nil }
func (p *fakeProvider) ExecuteWorkflow(context.Context,string,json.RawMessage)(json.RawMessage,error){p.calls++;return json.RawMessage(`{"id":"one"}`),nil}
func (p *fakeProvider) ValidateDestructiveWorkflow(op string,_ json.RawMessage) error { if op!="delete" {return errors.New("invalid operation")}; return nil }
func (p *fakeProvider) ExecuteDestructiveWorkflow(context.Context,string,json.RawMessage)(json.RawMessage,error){p.calls++;return json.RawMessage(`{"ok":true}`),nil}
func TestGenericWriteAndStatus(t *testing.T) {
 p:=&fakeProvider{}
 s,err:=purchase.NewService(p); if err!=nil {t.Fatal(err)}
 h,err:=New(s); if err!=nil {t.Fatal(err)}
 ctx:=context.Background()
 input:=json.RawMessage(`{"provider_id":"fake","operation":"create","idempotency_key":"k","input":{"a":1}}`)
 for i:=0;i<2;i++ {if _,err=h.Call(ctx,ToolProviderExecute,input);err!=nil {t.Fatal(err)}}
 if p.calls!=1 {t.Fatalf("calls=%d",p.calls)}
 _,err=h.Call(ctx,ToolProviderExecute,json.RawMessage(`{"provider_id":"fake","operation":"create","idempotency_key":"k","input":{"a":2}}`))
 if !errors.Is(err,purchase.ErrIdempotencyConflict) {t.Fatalf("expected conflict: %v",err)}
 if _,err=h.Call(ctx,ToolProviderExecuteGet,json.RawMessage(`{"provider_id":"fake","operation":"create","idempotency_key":"k"}`));err!=nil {t.Fatal(err)}
 if _,err=h.Call(ctx,ToolProviderDestroy,json.RawMessage(`{"provider_id":"fake","operation":"delete","idempotency_key":"d"}`));err!=nil {t.Fatal(err)}
 if p.calls!=2 {t.Fatalf("calls=%d",p.calls)}
}
func TestRegisteredToolsHaveHandlers(t *testing.T) {
 s,err:=purchase.NewService(&fakeProvider{});if err!=nil {t.Fatal(err)}
 h,err:=New(s);if err!=nil {t.Fatal(err)}
 for _,id:=range RegisteredToolIDs() {
  _,err:=h.Call(context.Background(),id,json.RawMessage(`{}`))
  if err==nil || strings.Contains(err.Error(),"unknown tool") {t.Errorf("invalid handler %s: %v",id,err)}
 }
}
