package providerhttp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/mcqwyhud/unified-service-tool/internal/providerconfig"
)

func requestPayloadWithConfig(config providerconfig.Config, operation providerconfig.Operation, source any)(any,error) {
    if operation.BodyFile != "" {
        if config.ProviderDir == "" { return nil, errors.New("provider directory is unavailable for body template") }
        filename := filepath.Join(config.ProviderDir, filepath.Clean(operation.BodyFile))
        raw, err := os.ReadFile(filename)
        if err != nil { return nil, fmt.Errorf("read request body template: %w", err) }
        var template any
        if err := json.Unmarshal(raw, &template); err != nil { return nil, fmt.Errorf("decode request body template %s: %w", operation.BodyFile, err) }
        encoded, err := json.Marshal(source); if err != nil { return nil, err }
        var decoded any
        if err := json.Unmarshal(encoded, &decoded); err != nil { return nil, err }
        return renderTemplateValue(template, decoded, false)
    }
	if len(operation.RequestMapping)==0 && len(operation.OptionalRequestMapping)==0 { return source,nil }
	var decoded any
	encoded,err:=json.Marshal(source); if err!=nil{return nil,err}
	if err=json.Unmarshal(encoded,&decoded); err!=nil{return nil,err}
	result:=map[string]any{}
	for target,path:=range operation.RequestMapping {
		value,ok:=getPath(decoded,path); if !ok { return nil,fmt.Errorf("request mapping source %q is missing",path) }
		if err:=setPath(result,target,value); err!=nil{return nil,err}
	}
	for target,path:=range operation.OptionalRequestMapping {
		value,ok:=getPath(decoded,path); if !ok { continue }
		if err:=setPath(result,target,value); err!=nil{return nil,err}
	}
	return result,nil
}


func requestPayload(operation providerconfig.Operation, source any) (any, error) { return requestPayloadWithConfig(providerconfig.Config{}, operation, source) }


var placeholderPattern = regexp.MustCompile("^\\{\\{([a-zA-Z0-9_.-]+)(\\?)?\\}\\}$")
var embeddedPlaceholderPattern = regexp.MustCompile("\\{\\{([a-zA-Z0-9_.-]+)\\}\\}")

// renderTemplateValue resolves JSON placeholders without evaluating code.
func renderTemplateValue(value any, source any, inArray bool) (any, error) {
    switch typed := value.(type) {
    case string:
        if match := placeholderPattern.FindStringSubmatch(typed); match != nil {
            resolved, ok := getPath(source, match[1])
            if !ok {
                if match[2] == "?" && !inArray { return nil, nil }
                return nil, fmt.Errorf("request template value %q is missing", match[1])
            }
            return resolved, nil
        }
        unresolved := false
        result := embeddedPlaceholderPattern.ReplaceAllStringFunc(typed, func(token string) string {
            match := embeddedPlaceholderPattern.FindStringSubmatch(token)
            resolved, ok := getPath(source, match[1])
            if !ok { unresolved = true; return token }
            if text, ok := resolved.(string); ok { return text }
            encoded, _ := json.Marshal(resolved)
            return string(encoded)
        })
        if unresolved { return nil, fmt.Errorf("request template contains an unresolved placeholder: %s", result) }
        return result, nil
    case map[string]any:
        output := make(map[string]any, len(typed))
        for key, child := range typed {
            rendered, err := renderTemplateValue(child, source, false)
            if err != nil { return nil, fmt.Errorf("template field %s: %w", key, err) }
            if rendered == nil {
                if text, ok := child.(string); ok { if match := placeholderPattern.FindStringSubmatch(text); match != nil && match[2] == "?" { continue } }
            }
            output[key] = rendered
        }
        return output, nil
    case []any:
        output := make([]any, 0, len(typed))
        for _, child := range typed {
            rendered, err := renderTemplateValue(child, source, true)
            if err != nil { return nil, err }
            if rendered == nil { return nil, errors.New("optional placeholders are not allowed in arrays") }
            output = append(output, rendered)
        }
        return output, nil
    default:
        return value, nil
    }
}

func responsePayload(operation providerconfig.Operation, raw []byte, collection bool)([]byte,error) {
	if operation.ResponseCollectionPath!="" {
		var decoded any
		if err:=json.Unmarshal(raw,&decoded); err!=nil{return nil,err}
		value,ok:=getPath(decoded,operation.ResponseCollectionPath); if !ok{return nil,fmt.Errorf("response collection path %q is missing",operation.ResponseCollectionPath)}
		items,ok:=value.([]any); if !ok{return nil,errors.New("response collection path is not an array")}
		mapped:=make([]any,0,len(items))
		for _,item:=range items {
			entry,err:=mapFields(item,operation.ResponseItemMapping); if err!=nil{return nil,err}
			for target,defaultValue:=range operation.ResponseItemDefaults {
				if _,exists:=getPath(entry,target); !exists {
					if err:=setPath(entry,target,defaultValue); err!=nil{return nil,err}
				}
			}
			mapped=append(mapped,entry)
		}
		collectionName:=operation.ResponseCollectionName
		if collectionName=="" { collectionName="items" }
		return json.Marshal(map[string]any{collectionName:mapped})
	}
	if len(operation.ResponseMapping)==0 { return raw,nil }
	var decoded any
	if err:=json.Unmarshal(raw,&decoded); err!=nil{return nil,err}
	mapped,err:=mapFields(decoded,operation.ResponseMapping); if err!=nil{return nil,err}
	for target,defaultValue:=range operation.ResponseDefaults {
		if _,exists:=getPath(mapped,target); !exists { if err:=setPath(mapped,target,defaultValue); err!=nil{return nil,err} }
	}
	return json.Marshal(mapped)
}

func mapFields(source any,mapping map[string]string)(map[string]any,error) {
	result:=map[string]any{}
	for target,path:=range mapping {
		value,ok:=getPath(source,path); if !ok{return nil,fmt.Errorf("response mapping source %q is missing",path)}
		if err:=setPath(result,target,value); err!=nil{return nil,err}
	}
	return result,nil
}

func getPath(source any,path string)(any,bool) {
	current:=source
	for _,part:=range strings.Split(path,".") {
		switch typed := current.(type) {
		case map[string]any:
			value,ok:=typed[part]; if !ok{return nil,false}; current=value
		case []any:
			index,err:=strconv.Atoi(part); if err!=nil || index<0 || index>=len(typed){return nil,false}; current=typed[index]
		default:
			return nil,false
		}
	}
	return current,true
}

func setPath(target map[string]any,path string,value any)error {
	parts:=strings.Split(path,".")
	current:=target
	for _,part:=range parts[:len(parts)-1] {
		next,ok:=current[part].(map[string]any)
		if !ok { next=map[string]any{}; current[part]=next }
		current=next
	}
	current[parts[len(parts)-1]]=value
	return nil
}

func normalizeResponse(operation providerconfig.Operation,raw []byte,collection bool)([]byte,error) {
 if len(bytes.TrimSpace(raw))==0 && len(operation.ResponseMapping)==0 && operation.ResponseCollectionPath=="" && len(operation.ResponseEnrichments)==0 { return []byte("null"),nil }
	mapped,err:=responsePayload(operation,bytes.TrimSpace(raw),collection)
	if err!=nil{return nil,err}
	if len(operation.ResponseValueMappings)>0 || len(operation.ResponseUnixTimestampFields)>0 || len(operation.FieldLabels)>0 {
		var decoded any
		if err:=json.Unmarshal(mapped,&decoded); err!=nil{return nil,err}
		root,ok:=decoded.(map[string]any)
		if !ok{return nil,errors.New("mapped provider response must be an object for response metadata")}
		for target,values:=range operation.ResponseValueMappings {
			value,exists:=getPath(root,target); if !exists { continue }
			var key string
			switch typed:=value.(type) {
			case string: key=typed
			case float64: key=strconv.FormatFloat(typed,'f',-1,64)
			case bool: key=strconv.FormatBool(typed)
			default: continue
			}
			if normalized,exists:=values[key]; exists {
				if err:=setPath(root,target,normalized); err!=nil{return nil,err}
			}
		}
		for _,target:=range operation.ResponseUnixTimestampFields {
			value,exists:=getPath(root,target); if !exists { continue }
			var unix int64
			switch typed:=value.(type) {
			case float64:
				unix=int64(typed)
			case string:
				parsed,parseErr:=strconv.ParseInt(strings.TrimSpace(typed),10,64)
				if parseErr!=nil { return nil,fmt.Errorf("response unix timestamp %q is not an integer",target) }
				unix=parsed
			default:
				return nil,fmt.Errorf("response unix timestamp %q must be a number or numeric string",target)
			}
			if unix>0 && unix<10_000_000_000 { unix*=1000 }
			normalized:=time.UnixMilli(unix).UTC().Format(time.RFC3339Nano)
			if err:=setPath(root,target,normalized); err!=nil{return nil,err}
		}
		if len(operation.FieldLabels)>0 {
			display:=map[string]any{}
			for target,values:=range operation.FieldLabels {
				metadata,ok:=buildFieldDisplay(root,target,values)
				if !ok { continue }
				mergeDisplayMetadata(display,metadata)
			}
			if len(display)>0 {
				if existing,ok:=root["_display"].(map[string]any); ok { mergeDisplayMetadata(existing,display) } else { root["_display"]=display }
			}
		}
		mapped,err=json.Marshal(root); if err!=nil{return nil,err}
	}
	if !json.Valid(mapped){return nil,errors.New("mapped provider response is not valid JSON")}
	return mapped,nil
}

func applyFieldMetadataJSON(body []byte, metadata map[string]providerconfig.FieldMetadata) ([]byte, error) {
	if len(metadata)==0 { return body,nil }
	var root any
	if err:=json.Unmarshal(body,&root); err!=nil { return nil,err }
	for path, field := range metadata {
		parts := strings.Split(path, ".")
		if len(parts)==0 { continue }
		fieldName := parts[len(parts)-1]
		rawSection := ""
		ownerPath := parts[:len(parts)-1]
		if len(parts)>=2 && (parts[len(parts)-2]=="attributes" || parts[len(parts)-2]=="specs") {
			rawSection = parts[len(parts)-2]
			ownerPath = parts[:len(parts)-2]
		}
		displaySection := rawSection
		switch field.Placement {
		case "sku_spec": displaySection = "specs"
		case "product_attribute", "resource_attribute": displaySection = "attributes"
		}
		if displaySection=="" { displaySection = "attributes" }
		applyFieldMetadataToOwners(root, ownerPath, fieldName, displaySection, rawSection, field)
	}
	return json.Marshal(root)
}

func applyFieldMetadataToOwners(source any, ownerPath []string, fieldName, displaySection, rawSection string, metadata providerconfig.FieldMetadata) {
	if len(ownerPath)==0 {
		attachFieldMetadata(source, fieldName, displaySection, rawSection, metadata)
		return
	}
	part:=ownerPath[0]
	iterate:=strings.HasSuffix(part,"[]")
	key:=strings.TrimSuffix(part,"[]")
	object,ok:=source.(map[string]any); if !ok { return }
	value,exists:=object[key]; if !exists { return }
	if iterate {
		items,ok:=value.([]any); if !ok { return }
		for _,item:=range items { applyFieldMetadataToOwners(item,ownerPath[1:],fieldName,displaySection,rawSection,metadata) }
		return
	}
	applyFieldMetadataToOwners(value,ownerPath[1:],fieldName,displaySection,rawSection,metadata)
}

func attachFieldMetadata(owner any, fieldName, displaySection, rawSection string, metadata providerconfig.FieldMetadata) {
	object,ok:=owner.(map[string]any); if !ok { return }
	display,ok:=object["_display"].(map[string]any)
	if !ok { display=map[string]any{}; object["_display"]=display }
	fields,ok:=display[displaySection].(map[string]any)
	if !ok { fields=map[string]any{}; display[displaySection]=fields }
	raw:=any(nil)
	if rawSection!="" {
		if source,ok:=object[rawSection].(map[string]any); ok { raw=source[fieldName] }
	} else {
		raw=object[fieldName]
	}
	if wrapper,ok:=raw.(map[string]any); ok { if value,exists:=wrapper["value"]; exists { raw=value } }
	entry:=map[string]any{"label":metadata.Label,"type":metadata.Type}
	if metadata.Unit!="" { entry["unit"]=metadata.Unit }
	if metadata.Placement!="" { entry["placement"]=metadata.Placement }
	if metadata.Normalization!="" { entry["normalization"]=metadata.Normalization }
	if items,ok:=raw.([]any); ok {
		displays:=make([]any,len(items)); standards:=make([]any,len(items))
		for i,item:=range items {
			displays[i],standards[i]=item,item
			if key,valid:=displayLabelKey(item); valid {
				if mapped,found:=metadata.Values[key]; found {
					displays[i]=mapped.Label
					if mapped.StandardValue!=nil { standards[i]=mapped.StandardValue }
				}
			}
		}
		entry["display_values"]=displays
		entry["standard_values"]=standards
	} else if key,valid:=displayLabelKey(raw); valid {
		if mapped,found:=metadata.Values[key]; found {
			entry["display_value"]=mapped.Label
			if mapped.StandardValue!=nil { entry["standard_value"]=mapped.StandardValue }
		}
	}
	fields[fieldName]=entry
}

// buildFieldDisplay creates display-only metadata without changing the source value.
// A path segment ending in [] iterates an array (for example offers[].region).
// A terminal array without [] is treated as a scalar-value array and emits parallel labels.
func buildFieldDisplay(source any,path string,values map[string]string)(map[string]any,bool) {
	parts:=strings.Split(path,".")
	metadata,ok:=buildFieldDisplayAt(source,parts,values)
	if !ok { return nil,false }
	result,ok:=metadata.(map[string]any)
	return result,ok
}

func buildFieldDisplayAt(source any,parts []string,values map[string]string)(any,bool) {
	if len(parts)==0 { return nil,false }
	part:=parts[0]
	iterate:=strings.HasSuffix(part,"[]")
	key:=strings.TrimSuffix(part,"[]")
	object,ok:=source.(map[string]any); if !ok { return nil,false }
	value,exists:=object[key]; if !exists { return nil,false }
	if iterate {
		items,ok:=value.([]any); if !ok { return nil,false }
		out:=make([]any,len(items))
		anyFound:=false
		for i,item:=range items {
			var child any; var found bool
			if len(parts)==1 { child,found=fieldLabelMetadata(item,values) } else { child,found=buildFieldDisplayAt(item,parts[1:],values) }
			if found { out[i]=child; anyFound=true }
		}
		if !anyFound { return nil,false }
		return map[string]any{key:out},true
	}
	if len(parts)==1 { metadata,found:=fieldLabelMetadata(value,values); if !found { return nil,false }; return map[string]any{key:metadata},true }
	child,found:=buildFieldDisplayAt(value,parts[1:],values)
	if !found { return nil,false }
	return map[string]any{key:child},true
}

func fieldLabelMetadata(value any,values map[string]string)(any,bool) {
	if items,ok:=value.([]any); ok {
		labels:=make([]any,len(items)); found:=false
		for i,item:=range items {
			key,valid:=displayLabelKey(item); if !valid { labels[i]=item; continue }
			if label,exists:=values[key]; exists { labels[i]=label; found=true } else { labels[i]=item }
		}
		if !found { return nil,false }
		return map[string]any{"labels":labels},true
	}
	key,ok:=displayLabelKey(value); if !ok { return nil,false }
	label,exists:=values[key]; if !exists { return nil,false }
	return map[string]any{"label":label},true
}

func displayLabelKey(value any)(string,bool) {
	switch typed:=value.(type) {
	case string: return typed,true
	case float64: return strconv.FormatFloat(typed,'f',-1,64),true
	case bool: return strconv.FormatBool(typed),true
	default: return "",false
	}
}

func mergeDisplayMetadata(target,source map[string]any) {
	for key,value:=range source {
		if incoming,ok:=value.(map[string]any); ok {
			if existing,ok:=target[key].(map[string]any); ok { mergeDisplayMetadata(existing,incoming); continue }
		}
		if incoming,ok:=value.([]any); ok {
			if existing,ok:=target[key].([]any); ok && len(existing)==len(incoming) {
				for i,item:=range incoming {
					if incomingMap,ok:=item.(map[string]any); ok {
						if existingMap,ok:=existing[i].(map[string]any); ok { mergeDisplayMetadata(existingMap,incomingMap); continue }
					}
					if item!=nil { existing[i]=item }
				}
				target[key]=existing
				continue
			}
		}
		target[key]=value
	}
}

func queryParameters(operation providerconfig.Operation, source any)(map[string]string,error) {
	if len(operation.QueryMapping)==0 { return nil,nil }
	encoded,err:=json.Marshal(source); if err!=nil{return nil,err}
	var decoded any
	if err:=json.Unmarshal(encoded,&decoded); err!=nil{return nil,err}
	values:=make(map[string]string,len(operation.QueryMapping))
	for name,path:=range operation.QueryMapping {
		value,ok:=getPath(decoded,path); if !ok{return nil,fmt.Errorf("query mapping source %q is missing",path)}
		switch typed:=value.(type) {
		case string: values[name]=typed
		case bool: values[name]=strconv.FormatBool(typed)
		case float64: values[name]=strconv.FormatFloat(typed,'f',-1,64)
		default: raw,err:=json.Marshal(typed); if err!=nil{return nil,err}; values[name]=string(raw)
		}
	}
	return values,nil
}

func pathParameters(operation providerconfig.Operation, source any) (map[string]string, error) {
	return mappedStringParameters(operation.PathParameters, source, "path")
}

func headerParameters(operation providerconfig.Operation, source any) (map[string]string, error) {
	return mappedStringParameters(operation.HeaderMapping, source, "header")
}

func mappedStringParameters(mapping map[string]string, source any, kind string) (map[string]string, error) {
	if len(mapping) == 0 { return nil, nil }
	encoded, err := json.Marshal(source)
	if err != nil { return nil, err }
	var decoded any
	if err := json.Unmarshal(encoded, &decoded); err != nil { return nil, err }
	values := make(map[string]string, len(mapping))
	for name, path := range mapping {
		value, ok := getPath(decoded, path)
		if !ok { return nil, fmt.Errorf("%s mapping source %q is missing", kind, path) }
		switch typed := value.(type) {
		case string: values[name] = typed
		case bool: values[name] = strconv.FormatBool(typed)
		case float64: values[name] = strconv.FormatFloat(typed, 'f', -1, 64)
		default:
			raw, err := json.Marshal(typed)
			if err != nil { return nil, err }
			values[name] = string(raw)
		}
	}
	return values, nil
}
