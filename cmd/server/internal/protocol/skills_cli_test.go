package protocol

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestSkillsCLIContract(t *testing.T) {
	if os.Getenv("SKILL_HUB_SKILLS_CLI") != "1" {
		t.Skip("set SKILL_HUB_SKILLS_CLI=1 to run skills@1.10.1 (requires node and network)")
	}
	for _, name := range []string{"node", "npx"} {
		if _, err := exec.LookPath(name); err != nil {
			t.Skipf("%s unavailable: %v", name, err)
		}
	}
	f := newFake(t)
	d := NewDiscovery(f, Hub{Name: "CLI contract"})
	const prefix = "/feed/contract-token"
	var base string
	var mu sync.Mutex
	checks, downloads := 0, 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		path, ok := strings.CutPrefix(r.URL.Path, prefix)
		if !ok {
			http.NotFound(w, r)
			return
		}
		if _, ok := r.Header[http.CanonicalHeaderKey("X-Skills-Update-Check")]; ok {
			checks++
		}
		if strings.HasSuffix(path, ".tar.gz") {
			downloads++
		}
		d.Serve(w, r, testMount(base, false), path)
	}))
	defer server.Close()
	base = server.URL + prefix
	script, err := filepath.Abs("../../../../hack/skills-cli-contract.sh")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "bash", script, base, "demo")
	output, err := command.CombinedOutput()
	t.Logf("skills CLI output:\n%s", output)
	if err != nil {
		t.Fatalf("skills CLI: %v", err)
	}
	text := string(output)
	installedSkill, executable := false, false
	for _, line := range strings.Split(text, "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			continue
		}
		mode, err := strconv.ParseUint(fields[0], 8, 32)
		if err != nil {
			continue
		}
		switch fields[1] {
		case "SKILL.md":
			installedSkill = mode&0400 != 0
		case "scripts/run.sh":
			executable = mode&0100 != 0
		}
	}
	if !installedSkill || !executable {
		t.Fatal("installed file list did not retain the executable bit")
	}
	if strings.Contains(text, "contract-token") {
		t.Fatal("script leaked the feed path credential")
	}
	mu.Lock()
	defer mu.Unlock()
	if downloads == 0 || checks == 0 {
		t.Fatalf("downloads=%d, update-check requests=%d", downloads, checks)
	}
}
