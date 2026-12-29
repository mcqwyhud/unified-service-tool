package providerhttp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mcqwyhud/unified-service-tool/internal/providerconfig"
	"github.com/mcqwyhud/unified-service-tool/internal/providerruntime"
)

func TestRunOperationSupportsBoundedPaginationStrategies(t *testing.T) {
	cases := []struct {
		name, strategy, requestParameter, nextTokenPath, nextLinkPath, hasMorePath string
		start int
	}{
		{name:"next-token", strategy:"next_token", requestParameter:"NextToken", nextTokenPath:"next"},
		{name:"cursor", strategy:"cursor", requestParameter:"cursor", nextTokenPath:"next_cursor"},
		{name:"next-link", strategy:"next_link", requestParameter:"cursor", nextLinkPath:"meta.links.next"},
		{name:"page", strategy:"page", requestParameter:"page", hasMorePath:"has_more", start:1},
		{name:"offset", strategy:"offset", requestParameter:"offset", hasMorePath:"has_more", start:0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			requests := make([]string, 0, 2)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				value := r.URL.Query().Get(tc.requestParameter)
				requests = append(requests, value)
				page := 1
				if tc.strategy == "next_token" || tc.strategy == "cursor" || tc.strategy == "next_link" {
					if value != "" { page = 2 }
				} else if tc.strategy == "page" {
					if value == "2" { page = 2 }
				} else if value == "1" {
					page = 2
				}
				w.Header().Set("Content-Type", "application/json")
				if page == 1 {
					if tc.strategy == "next_token" { fmt.Fprint(w, `{"items":[{"id":"a"}],"next":"token-2"}`); return }
					if tc.strategy == "cursor" { fmt.Fprint(w, `{"items":[{"id":"a"}],"next_cursor":"cursor-2"}`); return }
					if tc.strategy == "next_link" { fmt.Fprintf(w, `{"items":[{"id":"a"}],"meta":{"links":{"next":"http://%s/items?cursor=cursor-2"}}}`, r.Host); return }
					fmt.Fprint(w, `{"items":[{"id":"a"}],"has_more":true}`)
					return
				}
				fmt.Fprint(w, `{"items":[{"id":"b"}],"has_more":false}`)
			}))
			defer server.Close()
			host := strings.TrimPrefix(server.URL, "http://")
			pagination := &providerconfig.PaginationConfig{
				Strategy:tc.strategy, RequestParameter:tc.requestParameter,
				NextTokenPath:tc.nextTokenPath, NextLinkPath:tc.nextLinkPath, HasMorePath:tc.hasMorePath,
				PageSizeParameter:"limit", PageSize:1, Start:tc.start,
				ResponseCollectionPath:"items", MaxPages:3, MaxItems:10, MaxTotalResponseBytes:1<<20,
			}
			cfg := providerconfig.Config{
				SchemaVersion:"1",
				Provider:providerconfig.Provider{ID:"demo",Name:"Demo"},
				API:providerconfig.API{BaseURL:server.URL,AllowedHosts:[]string{strings.Split(host, ":")[0]},Timeout:providerconfig.Duration(5*time.Second)},
				Operations:map[string]providerconfig.Operation{
					"discover":{Effect:"read",Method:"GET",Path:"/items",ResponseCollectionPath:"items",ResponseCollectionName:"offers",ResponseItemMapping:map[string]string{"id":"id"},Pagination:pagination},
				},
			}
			provider, err := New(cfg, providerruntime.New(server.Client()))
			if err != nil { t.Fatal(err) }
			result, err := provider.RunOperation(context.Background(), "discover", json.RawMessage(`{}`))
			if err != nil { t.Fatal(err) }
			var output struct { Offers []map[string]any `json:"offers"` }
			if err := json.Unmarshal(result, &output); err != nil { t.Fatal(err) }
			if len(output.Offers) != 2 || output.Offers[0]["id"] != "a" || output.Offers[1]["id"] != "b" {
				t.Fatalf("expected merged pages, got %s", result)
			}
			if len(requests) != 2 { t.Fatalf("expected exactly two page requests, got %v", requests) }
		})
	}
}

func TestRunOperationPaginationFailsInsteadOfReturningPartialResults(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"items":[{"id":"a"}],"next":"same-token"}`)
	}))
	defer server.Close()
	host := strings.Split(strings.TrimPrefix(server.URL, "http://"), ":")[0]
	cfg := providerconfig.Config{
		SchemaVersion:"1", Provider:providerconfig.Provider{ID:"demo",Name:"Demo"},
		API:providerconfig.API{BaseURL:server.URL,AllowedHosts:[]string{host},Timeout:providerconfig.Duration(5*time.Second)},
		Operations:map[string]providerconfig.Operation{
			"discover":{Effect:"read",Method:"GET",Path:"/items",ResponseCollectionPath:"items",ResponseItemMapping:map[string]string{"id":"id"},Pagination:&providerconfig.PaginationConfig{
				Strategy:"next_token",RequestParameter:"NextToken",NextTokenPath:"next",PageSize:1,ResponseCollectionPath:"items",MaxPages:5,MaxItems:10,MaxTotalResponseBytes:1<<20,
			}},
		},
	}
	provider, err := New(cfg, providerruntime.New(server.Client()))
	if err != nil { t.Fatal(err) }
	if _, err := provider.RunOperation(context.Background(),"discover",json.RawMessage(`{}`)); err == nil || !strings.Contains(err.Error(),"repeated token") {
		t.Fatalf("expected repeated token to fail pagination, got %v",err)
	}
}


func TestRunOperationSupportsBodyPaginationWithoutLosingBasePayload(t *testing.T) {
	requests := make([]map[string]any, 0, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil { t.Error(err); return }
		requests = append(requests, body)
		w.Header().Set("Content-Type", "application/json")
		if body["cursor"] == nil { fmt.Fprint(w, `{"items":[{"id":"a"}],"next":"token-2"}`); return }
		fmt.Fprint(w, `{"items":[{"id":"b"}],"next":""}`)
	}))
	defer server.Close()
	host := strings.Split(strings.TrimPrefix(server.URL, "http://"), ":")[0]
	cfg := providerconfig.Config{
		SchemaVersion:"1", Provider:providerconfig.Provider{ID:"demo",Name:"Demo"},
		API:providerconfig.API{BaseURL:server.URL,AllowedHosts:[]string{host},Timeout:providerconfig.Duration(5*time.Second)},
		Operations:map[string]providerconfig.Operation{
			"discover":{
				Effect:"read",Method:"POST",Path:"/items",RequestFormat:"json",
				RequestMapping:map[string]string{"base":"input.base"},
				ResponseCollectionPath:"items",ResponseCollectionName:"offers",
				ResponseItemMapping:map[string]string{"id":"id"},
				Pagination:&providerconfig.PaginationConfig{
					Strategy:"next_token",RequestLocation:"body",RequestParameter:"cursor",NextTokenPath:"next",
					PageSizeParameter:"limit",PageSize:1,ResponseCollectionPath:"items",
					MaxPages:3,MaxItems:10,MaxTotalResponseBytes:1<<20,
				},
			},
		},
	}
	provider, err := New(cfg, providerruntime.New(server.Client()))
	if err != nil { t.Fatal(err) }
	result, err := provider.RunOperation(context.Background(),"discover",json.RawMessage(`{"base":"origin"}`))
	if err != nil { t.Fatal(err) }
	if len(requests) != 2 { t.Fatalf("expected two page requests, got %#v",requests) }
	if requests[0]["base"] != "origin" || requests[0]["limit"] != float64(1) || requests[0]["cursor"] != nil {
		t.Fatalf("first page should retain base payload and omit initial cursor: %#v",requests[0])
	}
	if requests[1]["base"] != "origin" || requests[1]["limit"] != float64(1) || requests[1]["cursor"] != "token-2" {
		t.Fatalf("next page should retain base payload and add cursor: %#v",requests[1])
	}
	var output struct { Offers []map[string]any `json:"offers"` }
	if err := json.Unmarshal(result,&output); err != nil { t.Fatal(err) }
	if len(output.Offers) != 2 { t.Fatalf("expected both pages in output, got %s",result) }
}
