package shim

import (
	"errors"
	"strings"
	"testing"
)

func TestParseSidecar(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		want    Sidecar
		wantErr error
	}{
		{
			name: "path only",
			body: `path = "C:\Users\me\scoop\apps\git\current\bin\git.exe"`,
			want: Sidecar{Path: `C:\Users\me\scoop\apps\git\current\bin\git.exe`},
		},
		{
			name: "path and args",
			body: "path = \"C:\\tools\\java.exe\"\nargs = \"-jar app.jar\"\n",
			want: Sidecar{Path: `C:\tools\java.exe`, Args: "-jar app.jar"},
		},
		{
			name: "blank lines and comments ignored",
			body: "\n# comment\npath = \"C:\\a.exe\"\n\n",
			want: Sidecar{Path: `C:\a.exe`},
		},
		{
			name: "unquoted value tolerated",
			body: `path = C:\a.exe`,
			want: Sidecar{Path: `C:\a.exe`},
		},
		{
			name:    "missing path",
			body:    `args = "-x"`,
			wantErr: ErrSidecarMissingPath,
		},
		{
			name:    "empty file",
			body:    ``,
			wantErr: ErrSidecarMissingPath,
		},
		{
			name:    "malformed line",
			body:    "not-an-assignment",
			wantErr: nil, // just check it's non-nil below
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseSidecar(strings.NewReader(tt.body))
			if tt.name == "malformed line" {
				if err == nil {
					t.Fatalf("expected error for malformed line, got nil")
				}
				return
			}
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("got err %v, want %v", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestSidecarPath(t *testing.T) {
	tests := map[string]string{
		`C:\shims\git.exe`:   `C:\shims\git.shim`,
		`C:\shims\node`:      `C:\shims\node.shim`,
		`C:\shims\a.b.c.exe`: `C:\shims\a.b.c.shim`,
		`git.exe`:            `git.shim`,
		`C:\dir.with.dots\x`: `C:\dir.with.dots\x.shim`,
	}
	for in, want := range tests {
		if got := SidecarPath(in); got != want {
			t.Errorf("SidecarPath(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestParseSidecar_BothDialects pins how the two spellings that exist
// in the wild are read.
//
// A shims directory can be shared with Scoop, which writes the path
// verbatim between quotes. goop used to write it through %q, escaping
// every separator, and never undid that on the way back. Windows
// collapses repeated separators so the shims kept working, and the
// doubling surfaced only where the path was displayed.
//
// The two cannot be told apart by looking for backslashes, because a
// literal Scoop path like C:\temp\new unquotes "successfully" into a
// tab and a newline. A Windows path cannot contain a control character,
// so that is the signal the value was never escaped.
func TestParseSidecar_BothDialects(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{
			name: "scoop writes the path verbatim",
			body: `path = "C:\Users\me\scoop\apps\jq\current\jq.exe"`,
			want: `C:\Users\me\scoop\apps\jq\current\jq.exe`,
		},
		{
			name: "older goop escaped every separator",
			body: `path = "C:\\Users\\me\\goop\\apps\\jq\\current\\jq.exe"`,
			want: `C:\Users\me\goop\apps\jq\current\jq.exe`,
		},
		{
			name: "verbatim path whose segments look like escapes",
			body: `path = "C:\temp\new\apps\back\forms\very.exe"`,
			want: `C:\temp\new\apps\back\forms\very.exe`,
		},
		{
			name: "escaped path whose segments look like escapes",
			body: `path = "C:\\temp\\new\\apps\\back\\forms\\very.exe"`,
			want: `C:\temp\new\apps\back\forms\very.exe`,
		},
		{
			name: "verbatim UNC path",
			body: `path = "\\server\share\tools\jq.exe"`,
			want: `\\server\share\tools\jq.exe`,
		},
		{
			name: "unquoted, as a hand-edited file may be",
			body: `path = C:\tools\jq.exe`,
			want: `C:\tools\jq.exe`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sc, err := ParseSidecar(strings.NewReader(tt.body))
			if err != nil {
				t.Fatalf("ParseSidecar: %v", err)
			}
			if sc.Path != tt.want {
				t.Errorf("path = %q, want %q", sc.Path, tt.want)
			}
			for _, r := range sc.Path {
				if r < 0x20 {
					t.Fatalf("path contains a control character (%q): an escape was applied to a verbatim path", sc.Path)
				}
			}
		})
	}
}
