package envai

import (
	"context"
	"fmt"
	"net/http"
	"testing"
)

func TestImageArtifactStreamDecodesAlphaMetadata(t *testing.T) {
	const envelope = `{"v":3,"id":"evt_00000000000000000000000000","seq":2,"ts":"2026-12-01T10:00:00Z","chat_id":"cht_00000000000000000000000000","turn_id":"cmpl_00000000000000000000000000","agent":{"instance_id":"ag_00000000000000000000000000","name":"assistant","role":"orchestrator","parent_id":null},"type":"agent.artifact","data":`
	for _, payload := range []struct {
		metadata string
		path     string
	}{
		{"", ""},
		{`,"path":"/artifact/image.png","generation_id":"gen_1","expires_at":"2027-01-01T10:00:00Z"`, "/artifact/image.png"},
	} {
		raw := []byte(envelope + `{"artifact_id":"artifact_1","name":"image.png","media_type":"image/png","size":128` + payload.metadata + `}}`)
		event, err := DecodeEvent(raw)
		if err != nil {
			t.Fatal(err)
		}
		value, err := event.TypedPayload()
		data, ok := value.(ATPAgentArtifact)
		if err != nil || !ok || data.ArtifactID != "artifact_1" || data.Path.Value != payload.path ||
			data.Path.Set != (payload.path != "") || data.GenerationID.Set != data.Path.Set || data.ExpiresAt.Set != data.Path.Set {
			t.Fatalf("unexpected artifact payload: %#v %v", value, err)
		}
		if data.Path.Set && (data.GenerationID.Value != "gen_1" || data.ExpiresAt.Value != "2027-01-01T10:00:00Z") {
			t.Fatal("artifact detail lost")
		}
	}
}

func TestWorkspaceFileReadsTypedWikiMetadata(t *testing.T) {
	c := negotiatedTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"data":{"path":"/wiki","name":"wiki","type":"directory","size":0,"modified_at":null,"mime_type":null,"entries":[{"path":"/wiki/index.md","name":"index.md","type":"file","size":1,"modified_at":null,"mime_type":"text/markdown","wiki":{"kind":"artifact","id":"artifact-1","revision":2,"status":"live"}}],"wiki_sources":[]}}`)
	})
	c.config.StrictValidation = true
	result, err := c.IndexWorkspaceFiles(context.Background(), IndexWorkspaceFilesParams{
		WorkspaceID: "wsp_01j5abcdefghjkmnpqrstvwxyz", Path: "/wiki",
	})
	if err != nil || !result.WikiSources.Set || len(result.Entries.Value) != 1 {
		t.Fatalf("unexpected listing: %+v %v", result, err)
	}
	wiki := result.Entries.Value[0].Wiki
	if !wiki.Set || wiki.Value.Kind != "artifact" || wiki.Value.Revision != 2 || wiki.Value.ID != "artifact-1" {
		t.Fatalf("wiki metadata not retained: %+v", wiki)
	}
}
