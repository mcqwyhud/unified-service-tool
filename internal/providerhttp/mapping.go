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
var durationDaysPattern = regexp.MustCompile(`^P([1-9][0-9]*)(D|W)package providerhttp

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
)

// durationToDays converts only fixed whole-day ISO 8601 durations. Calendar
// months/years and time components cannot be represented by supplier APIs that
// accept a fixed integer day count, so they fail closed instead of being guessed.
func durationToDays(value string) (int, error) {
    match := durationDaysPattern.FindStringSubmatch(value)
    if match == nil {
        return 0, fmt.Errorf("duration %q cannot be represented as a whole number of supplier days", value)
    }
    count, err := strconv.ParseInt(match[1], 10, 64)
    if err != nil || count <= 0 {
        return 0, fmt.Errorf("duration %q has an invalid day count", value)
    }
    multiplier := int64(1)
    if match[2] == "W" { multiplier = 7 }
    maxInt := int64(^uint(0) >> 1)
    if count > maxInt/multiplier {
        return 0, fmt.Errorf("duration %q exceeds the supported supplier day count", value)
    }
    return int(count * multiplier), nil
}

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
        if raw, ok := typed["$duration_days"]; ok {
            if len(typed) != 1 {
                return nil, errors.New("$duration_days must be the only key in its template object")
            }
            rendered, err := renderTemplateValue(raw, source, false)
            if err != nil { return nil, err }
            text, ok := rendered.(string)
            if !ok { return nil, errors.New("$duration_days requires an ISO 8601 duration string") }
            days, err := durationToDays(text)
            if err != nil { return nil, err }
            return days, nil
        }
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
		result:=map[string]any{}
		if len(operation.ResponseMapping)>0 {
			root,err:=mapFields(decoded,operation.ResponseMapping); if err!=nil{return nil,err}
			for target,defaultValue:=range operation.ResponseDefaults {
				if _,exists:=getPath(root,target); !exists { if err:=setPath(root,target,defaultValue); err!=nil{return nil,err} }
			}
			result=root
		}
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
		if err:=setPath(result,collectionName,mapped); err!=nil{return nil,err}
		return json.Marshal(result)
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
	if len(operation.ResponseValueMappings)>0 || len(operation.ResponseUnixTimestampFields)>0 {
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

		mapped,err=json.Marshal(root); if err!=nil{return nil,err}
	}
	if !json.Valid(mapped){return nil,errors.New("mapped provider response is not valid JSON")}
	return mapped,nil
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
