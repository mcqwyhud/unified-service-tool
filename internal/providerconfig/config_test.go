package providerconfig

import (
	"strings"
	"path/filepath"
	"testing"
	"time"
)

const validYAML = `schema_version: "1"
provider:
  id: demo-cloud
  name: Demo Cloud
api:
  base_url: https://api.example.test/v1/
  allowed_hosts:
    - api.example.test
  timeout: 10s
auth_profiles:
  main:
    type: bearer
    credential_ref: main
operations:
  discover:
    effect: read
    method: GET
    path: /v1/products
    auth_profile: main
  purchase:
    effect: write
    method: POST
    path: /v1/orders
    auth_profile: main
    success_status: [200, 201, 202]
    definitive_failure_status: [400, 401, 403]
`

func TestResponseEnrichmentConfigLoadsAndValidates(t *testing.T) {
 yaml:=strings.Replace(validYAML,"    path: /v1/products\n    auth_profile: main",
 "    path: /v1/products\n    auth_profile: main\n    response_enrichments:\n      - method: GET\n        path: /v1/prices\n        for_each: items\n        skip_missing: true\n        query_templates:\n          zone: \"{{input.parameters.zone}}\"\n        response_mapping:\n          price.amount: response.price\n        response_defaults:\n          price.period: hour",1)
 cfg,err:=Load(strings.NewReader(yaml));if err!=nil {t.Fatal(err)}
 e:=cfg.Operations["discover"].ResponseEnrichments
 if len(e)!=1 || e[0].ForEach!="items" || e[0].ResponseDefaults["price.period"]!="hour" {t.Fatalf("unexpected enrichment: %+v",e)}
 bad:=strings.Replace(yaml,"path: /v1/prices","path: /v1/../prices",1)
 if _,err:=Load(strings.NewReader(bad));err==nil {t.Fatal("expected unsafe enrichment path rejection")}
}

func TestLoadValidConfig(t *testing.T) {
	cfg, err := Load(strings.NewReader(validYAML))
	if err != nil { t.Fatal(err) }
	if cfg.Provider.ID != "demo-cloud" || time.Duration(cfg.API.Timeout) != 10*time.Second {
		t.Fatalf("unexpected config: %+v", cfg)
	}
}

func TestLoadRejectsUnknownFields(t *testing.T) {
	_, err := Load(strings.NewReader(strings.Replace(validYAML, "name: Demo Cloud", "name: Demo Cloud\n  unexpected: true", 1)))
	if err == nil { t.Fatal("expected unknown field rejection") }
}

func TestLoadRejectsUnsafeURLAndPath(t *testing.T) {
	badURL := strings.Replace(validYAML, "https://api.example.test/v1/", "http://api.example.test/v1/", 1)
	if _, err := Load(strings.NewReader(badURL)); err == nil { t.Fatal("expected non-loopback HTTP rejection") }
	badPath := strings.Replace(validYAML, "/v1/orders", "/v1/../orders", 1)
	if _, err := Load(strings.NewReader(badPath)); err == nil { t.Fatal("expected path traversal rejection") }
}

func TestLoadRejectsUnknownAuthProfile(t *testing.T) {
	bad := strings.Replace(validYAML, "auth_profile: main\n    success_status", "auth_profile: missing\n    success_status", 1)
	if _, err := Load(strings.NewReader(bad)); err == nil { t.Fatal("expected missing auth profile rejection") }
}

func TestLoadRejectsMultipleDocuments(t *testing.T) {
	if _, err := Load(strings.NewReader(validYAML + "\n---\nother: document\n")); err == nil { t.Fatal("expected multiple document rejection") }
}

func TestRepositoryProviderDirectoryLoads(t *testing.T) {
	configs,err:=LoadDirectory(filepath.Join("..","..","config"))
	if err!=nil { t.Fatal(err) }
	seen:=make(map[string]bool,len(configs))
	for _,cfg:=range configs { seen[cfg.Provider.ID]=true }
	for _,id:=range []string{"example","upcloud","vultr","onesproxy-static","onesproxy-dynamic"} {
		if !seen[id] { t.Fatalf("provider %q was not discovered; loaded: %+v",id,configs) }
	}
}

func TestOptionalRequestMappingLoads(t *testing.T) {
	yaml:=strings.Replace(validYAML,
		"    auth_profile: main\n    success_status:",
		"    auth_profile: main\n    optional_request_mapping:\n      note: request.parameters.note\n    success_status:",1)
	cfg,err:=Load(strings.NewReader(yaml))
	if err!=nil { t.Fatal(err) }
	if cfg.Operations["purchase"].OptionalRequestMapping["note"]!="request.parameters.note" {
		t.Fatalf("optional request mapping not loaded: %+v",cfg.Operations["purchase"].OptionalRequestMapping)
	}
}

func TestResponseCollectionNameRequiresCollectionAndLoads(t *testing.T) {
	yaml := strings.Replace(validYAML,
		"    path: /v1/products\n    auth_profile: main",
		"    path: /v1/products\n    response_collection_path: data.items\n    response_collection_name: resources\n    response_item_mapping:\n      id: id\n    auth_profile: main", 1)
	cfg, err := Load(strings.NewReader(yaml))
	if err != nil { t.Fatal(err) }
	if cfg.Operations["discover"].ResponseCollectionName != "resources" {
		t.Fatalf("response collection name was not loaded: %+v", cfg.Operations["discover"])
	}
	bad := strings.Replace(validYAML,
		"    path: /v1/products\n    auth_profile: main",
		"    path: /v1/products\n    response_collection_name: resources\n    auth_profile: main", 1)
	if _, err := Load(strings.NewReader(bad)); err == nil {
		t.Fatal("expected collection name without collection path to be rejected")
	}
}


func TestResponseValueMappingsConfigValidation(t *testing.T) {
	yaml:=strings.Replace(validYAML,
		"    path: /v1/products\n    auth_profile: main",
		"    path: /v1/products\n    auth_profile: main\n    response_mapping:\n      status: data.status\n    response_value_mappings:\n      status:\n        \"1\": active",1)
	cfg,err:=Load(strings.NewReader(yaml))
	if err!=nil { t.Fatal(err) }
	if cfg.Operations["discover"].ResponseValueMappings["status"]["1"]!="active" {
		t.Fatalf("response value mappings not loaded: %+v",cfg.Operations["discover"].ResponseValueMappings)
	}
	bad:=strings.Replace(yaml,"status:\n        \"1\": active","other:\n        \"1\": active",1)
	if _,err:=Load(strings.NewReader(bad)); err==nil { t.Fatal("expected unmapped response value target rejection") }
}


func TestResponseUnixTimestampFieldsConfigValidation(t *testing.T) {
	yaml:=strings.Replace(validYAML,
		"    path: /v1/products\n    auth_profile: main",
		"    path: /v1/products\n    auth_profile: main\n    response_mapping:\n      expires_at: data.expiry\n    response_unix_timestamp_fields: [expires_at]",1)
	cfg,err:=Load(strings.NewReader(yaml))
	if err!=nil { t.Fatal(err) }
	if len(cfg.Operations["discover"].ResponseUnixTimestampFields)!=1 || cfg.Operations["discover"].ResponseUnixTimestampFields[0]!="expires_at" {
		t.Fatalf("unix timestamp fields not loaded: %+v",cfg.Operations["discover"].ResponseUnixTimestampFields)
	}
	bad:=strings.Replace(yaml,"response_unix_timestamp_fields: [expires_at]","response_unix_timestamp_fields: [missing]",1)
	if _,err:=Load(strings.NewReader(bad)); err==nil { t.Fatal("expected unmapped unix timestamp target rejection") }
}


func TestFieldLabelsConfigLoadsAndValidatesArrayPaths(t *testing.T) {
	yaml:=strings.Replace(validYAML,
		"    path: /v1/products\n    auth_profile: main",
		"    path: /v1/products\n    auth_profile: main\n    field_labels:\n      offers[].region:\n        us-west-1: 美国西部\n      network.regions[].id:\n        eu-west-1: 欧洲西部",1)
	cfg,err:=Load(strings.NewReader(yaml))
	if err!=nil { t.Fatal(err) }
	labels:=cfg.Operations["discover"].FieldLabels
	if labels["offers[].region"]["us-west-1"]!="美国西部" || labels["network.regions[].id"]["eu-west-1"]!="欧洲西部" {
		t.Fatalf("field labels were not loaded: %#v",labels)
	}
	bad:=strings.Replace(yaml,"offers[].region","offers..[].region",1)
	if _,err:=Load(strings.NewReader(bad));err==nil { t.Fatal("expected invalid field label path rejection") }
}


func TestPaginationConfigLoadsAndValidates(t *testing.T) {
	yaml := strings.Replace(validYAML,
		"    path: /v1/products\n    auth_profile: main",
		"    path: /v1/products\n    auth_profile: main\n    response_collection_path: data.items\n    response_item_mapping:\n      id: id\n    pagination:\n      strategy: next_token\n      request_parameter: NextToken\n      next_token_path: NextToken\n      page_size_parameter: MaxResults\n      page_size: 100\n      response_collection_path: data.items\n      max_pages: 100\n      max_items: 10000\n      max_total_response_bytes: 33554432", 1)
	cfg, err := Load(strings.NewReader(yaml))
	if err != nil { t.Fatal(err) }
	p := cfg.Operations["discover"].Pagination
	if p == nil || p.Strategy != "next_token" || p.PageSize != 100 || p.MaxPages != 100 { t.Fatalf("pagination config not loaded: %+v", p) }
	bad := strings.Replace(yaml, "max_pages: 100", "max_pages: 0", 1)
	if _, err := Load(strings.NewReader(bad)); err == nil { t.Fatal("expected unbounded pagination to be rejected") }
}


func TestRootResponseMappingCanBeCombinedWithCollection(t *testing.T) {
	yaml := strings.Replace(validYAML,
		"    path: /v1/products\\n    auth_profile: main",
		"    path: /v1/products\\n    auth_profile: main\\n    response_mapping:\\n      currency: currency\\n      prices: prices\\n    response_collection_path: data.items\\n    response_collection_name: offers\\n    response_item_mapping:\\n      id: id", 1)
	cfg, err := Load(strings.NewReader(yaml))
	if err != nil { t.Fatal(err) }
	op := cfg.Operations["discover"]
	if op.ResponseMapping["prices"] != "prices" || op.ResponseCollectionName != "offers" { t.Fatalf("combined response mapping was not loaded: %+v", op) }
	bad := strings.Replace(yaml, "      prices: prices", "      offers: data.items", 1)
	if _, err := Load(strings.NewReader(bad)); err == nil { t.Fatal("expected root mapping/collection path conflict rejection") }
}
