package gateway

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	miniredis "github.com/alicebob/miniredis/v2"
	"github.com/cordum/cordum/core/controlplane/gateway/auth"
	"github.com/cordum/cordum/core/infra/schema"
	"github.com/cordum/cordum/core/internal/testredis"
)

func TestSchemaRoutesRejectBraceIDs(t *testing.T) {
	for _, bound := range []bool{true, false} {
		for _, id := range []string{"a{b}", "a}b"} {
			for _, method := range []string{http.MethodPost, http.MethodGet, http.MethodDelete} {
				t.Run(fmt.Sprintf("%t/%s/%s", bound, id, method), func(t *testing.T) {
					s, mr := schemaBraceServer(t)
					if err := mr.Set("schema:"+id, `{"description":"private-marker"}`); err != nil {
						t.Fatal(err)
					}
					if err := mr.Set("cordum:schema:owner:{schema:"+id+"}", "other"); err != nil {
						t.Fatal(err)
					}
					if _, err := mr.ZAdd("schema:index", 1, id); err != nil {
						t.Fatal(err)
					}
					before := mr.Dump()
					ac := &auth.AuthContext{Role: "admin", Tenant: "a", AllowCrossTenant: !bound}
					handler := map[string]http.HandlerFunc{http.MethodPost: s.handleRegisterSchema, http.MethodGet: s.handleGetSchema, http.MethodDelete: s.handleDeleteSchema}[method]
					rr := schemaTenantDirect(handler, ac, method, "/api/v1/schemas/"+id, id, schemaTenantBody(id, "replacement"))
					if rr.Code != http.StatusBadRequest || !strings.Contains(rr.Body.String(), errorCodeConfigSchemaViolation) || !strings.Contains(rr.Body.String(), "invalid schema id") {
						t.Fatalf("answer = %d %s, want invalid schema id 400", rr.Code, rr.Body.String())
					}
					if strings.Contains(rr.Body.String(), "private-marker") || mr.Dump() != before {
						t.Fatal("rejected id returned stored bytes or changed Redis")
					}
				})
			}
		}
	}
}

func TestSchemaListSkipsBraceIDs(t *testing.T) {
	s, mr := schemaBraceServer(t)
	for i, id := range []string{"plain", "a{b}", "a}b"} {
		if err := mr.Set("schema:"+id, `{"type":"object"}`); err != nil {
			t.Fatal(err)
		}
		if _, err := mr.ZAdd("schema:index", float64(i), id); err != nil {
			t.Fatal(err)
		}
	}
	before := mr.Dump()
	rr := schemaTenantDirect(s.handleListSchemas, &auth.AuthContext{Role: "admin", Tenant: "a"}, http.MethodGet, "/api/v1/schemas?limit=1", "", "")
	if rr.Code != http.StatusOK || strings.TrimSpace(rr.Body.String()) != `{"schemas":["plain"]}` {
		t.Fatalf("list = %d %s", rr.Code, rr.Body.String())
	}
	if mr.Dump() != before {
		t.Fatal("list changed Redis")
	}
}

func schemaBraceServer(t *testing.T) (*server, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	s := &server{schemaRegistry: schema.NewRegistryFromClient(testredis.NewClient(t, mr.Addr()))}
	s.auth = newBasicAuthForTest(t, map[string]string{"CORDUM_API_KEY": "schema-brace-test-key"})
	return s, mr
}
