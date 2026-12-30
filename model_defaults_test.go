package envai

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestListModelsNullableDefaultsCompatibility(t *testing.T) {
	for _, strict := range []bool{false, true} {
		for _, tc := range []struct {
			name, defaults         string
			valid                  bool
			orchestrator, subagent string
		}{
			{"both_null", `{"orchestrator":null,"subagent":null,"future":{"number":9007199254740993}}`, true, "null", "null"},
			{"mixed", `{"orchestrator":"vendor/model","subagent":null}`, true, `"vendor/model"`, "null"},
			{"string_empty_is_distinct", `{"orchestrator":"","subagent":"vendor/sub"}`, true, `""`, `"vendor/sub"`},
			{"missing_role", `{"orchestrator":null}`, false, "", ""},
			{"missing_both", `{}`, false, "", ""},
			{"invalid_role", `{"orchestrator":1,"subagent":null}`, false, "", ""},
			{"invalid_subagent", `{"orchestrator":null,"subagent":[]}`, false, "", ""},
			{"invalid_defaults", `null`, false, "", ""},
			{"alias_cannot_satisfy", `{"Orchestrator":null,"subagent":null}`, false, "", ""},
			{"alias_cannot_override", `{"orchestrator":null,"Orchestrator":"wrong","subagent":null}`, true, "null", "null"},
		} {
			t.Run(fmt.Sprintf("strict=%v/%s", strict, tc.name), func(t *testing.T) {
				c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
					fmt.Fprintf(w, `{"object":"list","data":[],"defaults":%s}`, tc.defaults)
				})
				c.config.StrictValidation = strict
				list, err := c.ListModels(context.Background(), ListModelsParams{})
				if !tc.valid {
					if err == nil {
						t.Fatal("malformed model defaults accepted")
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				if (list.Defaults.Orchestrator == nil) != (tc.orchestrator == "null") || (list.Defaults.Subagent == nil) != (tc.subagent == "null") {
					t.Fatal("nullable typed role lost")
				}
				if tc.name == "string_empty_is_distinct" && *list.Defaults.Orchestrator != "" {
					t.Fatal("empty string changed")
				}
				if tc.name == "alias_cannot_override" && string(list.Defaults.Extra["Orchestrator"]) != `"wrong"` {
					t.Fatal("case-variant extension lost")
				}
				encoded, err := json.Marshal(list.Defaults)
				if err != nil {
					t.Fatal(err)
				}
				var fields map[string]json.RawMessage
				if err = json.Unmarshal(encoded, &fields); err != nil {
					t.Fatal(err)
				}
				if string(fields["orchestrator"]) != tc.orchestrator || string(fields["subagent"]) != tc.subagent {
					t.Fatalf("default values changed: %s", encoded)
				}
				if tc.name == "both_null" && !strings.Contains(string(encoded), `9007199254740993`) {
					t.Fatal("opaque extension lost")
				}
			})
		}
	}
}

func TestListModelsDefaultsRequiredAndStrictOtherFields(t *testing.T) {
	for _, strict := range []bool{false, true} {
		c := testClient(t, func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, `{"object":"list","data":[]}`) })
		c.config.StrictValidation = strict
		if _, err := c.ListModels(context.Background(), ListModelsParams{}); err == nil {
			t.Fatal("missing defaults accepted")
		}
	}
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"object":"wrong","data":[],"defaults":{"orchestrator":null,"subagent":null}}`)
	})
	c.config.StrictValidation = true
	if _, err := c.ListModels(context.Background(), ListModelsParams{}); err == nil {
		t.Fatal("compatibility overlay bypassed unrelated strict schema")
	}
}

func TestModelDefaultsDirectDecodeAndOuterAlias(t *testing.T) {
	value := "vendor/old"
	role := ModelDefaults{Orchestrator: &value, Subagent: &value}
	if err := json.Unmarshal([]byte(`{"orchestrator":null,"subagent":"vendor/new"}`), &role); err != nil || role.Orchestrator != nil || role.Subagent == nil || *role.Subagent != "vendor/new" {
		t.Fatal("typed decode did not replace prior values", err)
	}
	var list ModelList
	if err := json.Unmarshal([]byte(`{"object":"list","data":[],"defaults":{"orchestrator":null,"subagent":null},"Defaults":{"orchestrator":"wrong","subagent":"wrong"}}`), &list); err != nil || list.Defaults.Orchestrator != nil || list.Defaults.Subagent != nil || len(list.Extra["Defaults"]) == 0 {
		t.Fatal("outer defaults alias overrode canonical object", err)
	}
	if err := json.Unmarshal([]byte(`{"object":"list","data":[],"Defaults":{"orchestrator":null,"subagent":null}}`), &list); err == nil {
		t.Fatal("outer alias satisfied missing required defaults")
	}
}
