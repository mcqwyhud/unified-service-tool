package providerhttp

import (
 "context"
 "encoding/json"
 "fmt"
 "github.com/mcqwyhud/unified-service-tool/internal/providerconfig"
 "github.com/mcqwyhud/unified-service-tool/internal/providerruntime"
)

// enrichResponse performs configured read-only lookups and merges mapped
// results into the operation's output. No provider-specific field names are assumed.
func (p *Provider) enrichResponse(ctx context.Context, op providerconfig.Operation, input any, body []byte) ([]byte,error) {
 var result map[string]any
 if err:=json.Unmarshal(body,&result);err!=nil || result==nil { return nil,fmt.Errorf("enrichment requires an object result") }
 for i,e:=range op.ResponseEnrichments {
  name:=fmt.Sprintf("response_enrichment_%d",i)
  auth:=e.AuthProfile; if auth=="" {auth=op.AuthProfile}
  lookup:=providerconfig.Operation{Effect:"read",Method:e.Method,Path:e.Path,AuthProfile:auth,RPCAction:e.RPCAction,RPCVersion:e.RPCVersion,QueryMapping:e.QueryMapping,MaxResponseBytes:op.MaxResponseBytes,Timeout:op.Timeout}
  for k:=range e.QueryTemplates {lookup.AllowedQueryParameters=append(lookup.AllowedQueryParameters,k)}
  cfg:=p.config
  cfg.Operations=make(map[string]providerconfig.Operation,len(p.config.Operations)+1)
  for k,v:=range p.config.Operations {cfg.Operations[k]=v};cfg.Operations[name]=lookup
  source:=map[string]any{"input":input,"result":result}
  query,err:=queryParameters(lookup,source);if err!=nil{return nil,err}
  if query==nil {query=map[string]string{}}
  for k,t:=range e.QueryTemplates {
   v,err:=renderTemplateValue(t,source,false);if err!=nil{return nil,err}
   s,ok:=v.(string);if !ok{return nil,fmt.Errorf("query template %s must render a string",k)};query[k]=s
  }
  response,err:=p.runtime.DoWithOptions(ctx,cfg,name,nil,providerruntime.RequestOptions{Query:query})
  if err!=nil{return nil,fmt.Errorf("lookup %d: %w",i,err)}
  var decoded any
  if err:=json.Unmarshal(response.Body,&decoded);err!=nil{return nil,err}
  if e.ForEach!="" {
   raw,ok:=getPath(result,e.ForEach);items,valid:=raw.([]any)
   if !ok || !valid {return nil,fmt.Errorf("for_each %q is not an array",e.ForEach)}
   for _,item:=range items {
    obj,ok:=item.(map[string]any);if !ok{return nil,fmt.Errorf("for_each item must be an object")}
    scope:=map[string]any{"input":input,"result":result,"response":decoded,"item":item}
    mapped:=map[string]any{};missing:=false
    for target,pathTemplate:=range e.ResponseMapping {
     pathValue,err:=renderTemplateValue(pathTemplate,scope,false)
     if err!=nil {if e.SkipMissing {missing=true;break};return nil,err}
     path,ok:=pathValue.(string);if !ok{return nil,fmt.Errorf("mapping path must be a string")}
     value,ok:=getPath(scope,path);if !ok {if e.SkipMissing {missing=true;break};return nil,fmt.Errorf("missing mapping source %q",path)}
     if err:=setPath(mapped,target,value);err!=nil{return nil,err}
    }
    if missing {continue}
    for k,v:=range e.ResponseDefaults {if _,ok:=getPath(mapped,k);!ok {if err:=setPath(mapped,k,v);err!=nil{return nil,err}}}
    mergeMapped(obj,mapped)
   }
  } else {
   sub:=providerconfig.Operation{ResponseCollectionPath:e.ResponseCollectionPath,ResponseItemMapping:e.ResponseItemMapping,ResponseCollectionName:"items"}
   mapped,err:=responsePayload(sub,response.Body,true);if err!=nil{return nil,err}
   var collection map[string]any
   if err:=json.Unmarshal(mapped,&collection);err!=nil{return nil,err}
   if err:=setPath(result,e.TargetPath,collection["items"]);err!=nil{return nil,err}
  }
 }
 return json.Marshal(result)
}
func mergeMapped(dst,src map[string]any) {
 for k,v:=range src {
  if child,ok:=v.(map[string]any);ok {
   if existing,ok:=dst[k].(map[string]any);ok {mergeMapped(existing,child);continue}
  }
  dst[k]=v
 }
}
