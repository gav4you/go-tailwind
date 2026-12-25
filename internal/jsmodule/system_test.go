package jsmodule

import "testing"

func TestSystem(t *testing.T) {
	for goos, want := range map[string]string{"linux": "linux", "darwin": "darwin", "windows": "win32", "illumos": "sunos"} {
		if got := platform(goos); got != want {
			t.Errorf("platform(%q) = %q, want %q", goos, got, want)
		}
	}
	for goarch, want := range map[string]string{"amd64": "x64", "arm64": "arm64", "386": "ia32", "ppc64le": "ppc64"} {
		if got := arch(goarch); got != want {
			t.Errorf("arch(%q) = %q, want %q", goarch, got, want)
		}
	}
}
