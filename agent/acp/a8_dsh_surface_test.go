package acp

import (
	"fmt"
	"strings"
	"testing"
)

func TestA8DSHSurfaceProjection(t *testing.T) {
	work := t.TempDir()
	header := fmt.Sprintf(`{"type":"session","version":4,"id":"main","cwd":%q,"isSeeded":false,"createdAt":1,"delegationDepth":0}`+"\n", work)
	pre := header + `{"type":"user/message","seq":0,"time":1,"surfaceOp":"append","data":{"role":"user","source":{"kind":"user"},"content":[{"type":"text","text":"obsolete"}]}}
{"type":"assistant/message","seq":1,"time":2,"surfaceOp":"append","data":{"message":{"role":"assistant","source":{"kind":"model"},"content":[{"type":"text","text":"old"}]}}}
{"type":"user/message","seq":2,"time":3,"surfaceOp":"append","data":{"role":"user","source":{"kind":"user"},"content":[{"type":"text","text":"next"}]}}
{"type":"tool/result","seq":3,"time":4,"surfaceOp":"append","data":{}}
`
	prune := `{"type":"tool/result","seq":4,"time":5,"sourceEventSeqs":[3],"surfaceOp":{"op":"replace","startSeq":3,"endSeq":3},"data":{}}
`
	compact := `{"type":"user/message","seq":5,"time":6,"sourceEventSeqs":[0,1],"surfaceOp":{"op":"replace","startSeq":0,"endSeq":1},"data":{"role":"user","source":{"kind":"user"},"content":[{"type":"text","text":"summary"}]}}
`
	// The current surface is [5, 2, 4], not [2, 4, 5].
	recompact := `{"type":"user/message","seq":6,"time":7,"sourceEventSeqs":[5,2],"surfaceOp":{"op":"replace","startSeq":5,"endSeq":2},"data":{"role":"user","source":{"kind":"user"},"content":[{"type":"text","text":"second summary"}]}}
`
	post := `{"type":"assistant/message","seq":7,"time":8,"surfaceOp":"append","data":{"message":{"role":"assistant","source":{"kind":"model"},"content":[{"type":"text","text":"recent"}]}}}
{"type":"turn/end","seq":8,"time":9,"data":{"reason":{"kind":"completed"}}}
`
	check := func(rows, want, status string) {
		t.Helper()
		got, phase, err := dshReadSnapshot(t.Context(), strings.NewReader(rows), work, "main")
		var text []string
		for _, entry := range got {
			text = append(text, entry.Content)
		}
		if err != nil || phase != status || strings.Join(text, "/") != want {
			t.Fatal(got, phase, err)
		}
	}
	check(pre+prune, "obsolete/old/next", "")
	check(pre+prune+compact, "next", "")
	check(pre+prune+compact+recompact, "", "")
	check(pre+prune+compact+recompact+post, "recent", "task_complete")
	for _, bad := range []string{
		strings.Replace(compact, "replace", "unknown", 1),
		strings.Replace(compact, "[0,1]", "[0]", 1),
		strings.Replace(compact, "[0,1]", "[0,0,1]", 1),
		strings.Replace(compact, `"endSeq":1`, `"endSeq":null`, 1),
		strings.Replace(compact, `"endSeq":1`, `"endSeq":5`, 1),
		compact + strings.Replace(recompact, `"startSeq":5`, `"startSeq":0`, 1),
		compact + strings.Replace(recompact, `"startSeq":5,"endSeq":2`, `"startSeq":2,"endSeq":5`, 1),
	} {
		if got, _, err := dshReadSnapshot(t.Context(), strings.NewReader(pre+prune+bad), work, "main"); err == nil || len(got) != 0 {
			t.Fatalf("invalid replacement exposed old messages: %s", bad)
		}
	}
}
