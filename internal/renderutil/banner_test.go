package renderutil

import (
	"bytes"
	"testing"

	"github.com/HarshK97/diffmantic/internal/pipeline"
	"github.com/HarshK97/diffmantic/internal/serialize"
)

func TestRenderFileBanner(t *testing.T) {
	tests := []struct {
		name       string
		path       string
		insertions int
		deletions  int
		updates    int
		annotation string
		colorMode  bool
		want       string
	}{
		{
			name:       "with updates",
			path:       "pkg/auth/token.go",
			insertions: 12,
			deletions:  4,
			updates:    3,
			want:       "pkg/auth/token.go  [+12 -4 ~3]\n",
		},
		{
			name:       "without updates",
			path:       "pkg/auth/token.go",
			insertions: 28,
			deletions:  0,
			updates:    0,
			want:       "pkg/auth/token.go  [+28 -0]\n",
		},
		{
			name:       "binary files differ",
			path:       "pkg/auth/token.go",
			insertions: 0,
			deletions:  0,
			updates:    0,
			want:       "pkg/auth/token.go  [Binary files differ]\n",
		},
		{
			name:       "color mode",
			path:       "pkg/auth/token.go",
			insertions: 1,
			deletions:  2,
			updates:    0,
			colorMode:  true,
			want:       "\x1b[1m\x1b[1;94mpkg/auth/token.go\x1b[0m  [\x1b[32m+1\x1b[0m \x1b[31m-2\x1b[0m]\x1b[0m\n",
		},
		{
			name:       "with fallback annotation plain text",
			path:       "pkg/auth/token.go",
			insertions: 1,
			deletions:  2,
			updates:    0,
			annotation: serialize.FallbackAnnotationParseError,
			want:       "pkg/auth/token.go  [+1 -2]  [parse error, falling back to line diff]\n",
		},
		{
			name:       "with fallback annotation color mode",
			path:       "pkg/auth/token.go",
			insertions: 1,
			deletions:  2,
			updates:    0,
			annotation: serialize.FallbackAnnotationParseError,
			colorMode:  true,
			want:       "\x1b[1m\x1b[1;94mpkg/auth/token.go\x1b[0m  [\x1b[32m+1\x1b[0m \x1b[31m-2\x1b[0m]  \x1b[33m[parse error, falling back to line diff]\x1b[0m\x1b[0m\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			err := RenderFileBanner(tt.path, tt.insertions, tt.deletions, tt.updates, tt.annotation, tt.colorMode, &buf)
			if err != nil {
				t.Fatalf("RenderFileBanner() error = %v", err)
			}
			if got := buf.String(); got != tt.want {
				t.Errorf("RenderFileBanner() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCountLineStats(t *testing.T) {
	src := "package main\n\nfunc A() int {\n\treturn 1\n}\n"
	dst := "package main\n\nfunc A() int {\n\treturn 2\n}\n\nfunc B() {}\n"

	dr, err := pipeline.Run([]byte(src), []byte(dst), "a.go", "b.go", pipeline.DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{
			IncludeActions:    true,
			IncludeAlignment:  true,
			IncludeHighlights: true,
		},
	})
	if err != nil {
		t.Fatalf("pipeline.Run failed: %v", err)
	}

	ins, del, upd := CountLineStats([]byte(src), []byte(dst), dr.Envelope, false, false)
	if ins == 0 && upd == 0 {
		t.Errorf("CountLineStats expected insertions and updates, got ins=%d, del=%d, upd=%d", ins, del, upd)
	}

	// Whitespace-only changes
	srcWS := "package main\n\nfunc A() {\n\tx  :=  1\n}\n"
	dstWS := "package main\n\nfunc A() {\n\tx := 1\n}\n"
	drWS, err := pipeline.Run([]byte(srcWS), []byte(dstWS), "a.go", "b.go", pipeline.DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{
			IncludeActions:    true,
			IncludeAlignment:  true,
			IncludeHighlights: true,
		},
	})
	if err != nil {
		t.Fatalf("pipeline.Run failed: %v", err)
	}

	_, _, updSuppressed := CountLineStats([]byte(srcWS), []byte(dstWS), drWS.Envelope, false, false)
	if updSuppressed != 0 {
		t.Errorf("CountLineStats with showStyleChanges=false expected upd=0, got %d", updSuppressed)
	}

	_, _, updShown := CountLineStats([]byte(srcWS), []byte(dstWS), drWS.Envelope, true, false)
	if updShown == 0 {
		t.Errorf("CountLineStats with showStyleChanges=true expected upd > 0, got %d", updShown)
	}

	// Nil envelope safety
	ins0, del0, upd0 := CountLineStats(nil, nil, nil, false, false)
	if ins0 != 0 || del0 != 0 || upd0 != 0 {
		t.Errorf("CountLineStats on nil: got (%d, %d, %d), want (0, 0, 0)", ins0, del0, upd0)
	}
}
