// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package e2e

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestDockerFormatsAndFilters(t *testing.T) {
	setup(t)
	ok(t, "run", "-d", "--init", "--name", "fmtup", "--restart", "always", "-l", "team=a", "--network", "none", image, "sleep", "600")
	k(t, "", "run", "--name", "fmtdone", "-l", "team=b", "--network", "none", image, "sh", "-c", "exit 3")
	defer k(t, "", "rm", "-f", "fmtup", "fmtdone")

	if out := ok(t, "inspect", "-f", "{{.State.Running}} {{.Name}} {{.HostConfig.RestartPolicy.Name}} {{index .Config.Labels \"team\"}}", "fmtup"); out != "true /fmtup always a\n" {
		t.Errorf("inspect -f = %q", out)
	}
	if out := ok(t, "inspect", "--format", "{{json .State.ExitCode}}", "fmtdone"); out != "3\n" {
		t.Errorf("inspect json = %q", out)
	}
	if r := k(t, "", "inspect", "--type", "image", "fmtup"); r.code == 0 {
		t.Error("--type image matched a container")
	}
	if out := ok(t, "inspect", "--type", "image", "-f", "{{.Os}}", image); out != "linux\n" {
		t.Errorf("image inspect = %q", out)
	}

	if out := ok(t, "ps", "--format", "{{.Names}}|{{.State}}", "--filter", "name=fmt"); out != "fmtup|running\n" {
		t.Errorf("ps format = %q", out)
	}
	if out := ok(t, "ps", "-a", "--format", "{{.Names}} {{.Label \"team\"}}", "--filter", "label=team=b"); out != "fmtdone b\n" {
		t.Errorf("ps label filter = %q", out)
	}
	if out := ok(t, "ps", "--format", "{{.Names}}", "--filter", "status=exited", "--filter", "exited=3"); !strings.Contains(out, "fmtdone") || strings.Contains(out, "fmtup") {
		t.Errorf("ps status filter = %q", out)
	}
	table := ok(t, "ps", "--format", "table {{.Names}}\t{{.Status}}", "--filter", "name=fmtup")
	if lines := strings.Split(strings.TrimSpace(table), "\n"); len(lines) != 2 || !strings.HasPrefix(lines[0], "NAMES") || !strings.Contains(lines[1], "Up ") {
		t.Errorf("ps table = %q", table)
	}
	if out := strings.TrimSpace(ok(t, "ps", "-q", "--no-trunc", "--filter", "name=fmtup")); len(out) != 64 {
		t.Errorf("--no-trunc id %q", out)
	}
	if out := ok(t, "ps", "-l", "--format", "{{.Names}}"); out != "fmtdone\n" {
		t.Errorf("ps -l = %q", out)
	}

	if out := ok(t, "images", "--format", "{{.Repository}}:{{.Tag}}", "--filter", "reference=e2e*"); !strings.Contains(out, "e2e:latest") {
		t.Errorf("images format = %q", out)
	}
	if out := ok(t, "images", "-q", "--filter", "reference=nothing-matches"); out != "" {
		t.Errorf("images reference filter = %q", out)
	}
	var st struct{ Name, CPUPerc, MemUsage, NetIO, BlockIO, PIDs string }
	if err := json.Unmarshal([]byte(ok(t, "stats", "--no-stream", "--format", "json", "fmtup")), &st); err != nil || st.Name != "fmtup" || !strings.Contains(st.NetIO, " / ") {
		t.Errorf("stats json %+v %v", st, err)
	}
	ok(t, "volume", "create", "-l", "team=a", "fmtvol")
	defer k(t, "", "volume", "rm", "fmtvol")
	if out := ok(t, "volume", "ls", "-q", "--filter", "label=team=a"); out != "fmtvol\n" {
		t.Errorf("volume ls filter = %q", out)
	}
}
