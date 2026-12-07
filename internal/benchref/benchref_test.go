package benchref

import "testing"

func TestParse(t *testing.T) {
	tests := []struct {
		arg     string
		kind    Kind
		name    string
		version string
		wantErr bool
	}{
		{"./benchmarks/apex", Path, "./benchmarks/apex", "", false},
		{"./benchmarks/apex@1.1.0", Path, "./benchmarks/apex", "1.1.0", false},
		{"./benchmarks/apex@v1.1.0", Path, "./benchmarks/apex", "1.1.0", false},
		{"./dir@name", Path, "./dir@name", "", false},
		{"./dir@latest", Path, "", "", true},
		{"/abs/apex@2.0.0", Path, "/abs/apex", "2.0.0", false},
		{"benchmarks/apex@1.0.9", Repo, "benchmarks/apex", "1.0.9", false},
		{"benchmarks/apex", Repo, "benchmarks/apex", "", true},
		{"benchmarks/apex@1.1", Repo, "", "", true},
		{"benchmarks/apex@latest", Repo, "", "", true},
		{"benchmarks/apex/extra@1.0.0", Repo, "", "", true},
		{"apex", Repo, "", "", true},
		{"", Repo, "", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.arg, func(t *testing.T) {
			ref, err := Parse(tt.arg)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("Parse(%q) succeeded, want error", tt.arg)
				}
				return
			}
			if err != nil {
				t.Fatalf("Parse(%q): %v", tt.arg, err)
			}
			if ref.Kind != tt.kind || ref.Version != tt.version {
				t.Fatalf("Parse(%q) = %+v, want kind=%s version=%s", tt.arg, ref, tt.kind, tt.version)
			}
			name := ref.Path
			if ref.Kind == Repo {
				name = ref.Repo
			}
			if name != tt.name {
				t.Fatalf("Parse(%q) name = %q, want %q", tt.arg, name, tt.name)
			}
		})
	}
}
