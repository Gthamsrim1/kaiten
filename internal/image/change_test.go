// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package image

import (
	"slices"
	"testing"
)

func TestApplyChange(t *testing.T) {
	cfg := Config{Env: []string{"PATH=/bin", "A=old"}, Cmd: []string{"sh"}}
	for _, l := range []string{`CMD ["serve", "--port", "80"]`, `ENV A=new B="two words"`, "ENV C three", "EXPOSE 80 53/udp",
		`LABEL team=a "x"=y`, "USER app", "WORKDIR /srv", `VOLUME ["/data"]`, "STOPSIGNAL SIGINT"} {
		if err := ApplyChange(&cfg, l); err != nil {
			t.Fatalf("%s: %v", l, err)
		}
	}
	if !slices.Equal(cfg.Cmd, []string{"serve", "--port", "80"}) || !slices.Equal(cfg.Env, []string{"PATH=/bin", "A=new", "B=two words", "C=three"}) {
		t.Errorf("cmd %q env %q", cfg.Cmd, cfg.Env)
	}
	if _, ok := cfg.ExposedPorts["80/tcp"]; !ok || cfg.Labels["team"] != "a" || cfg.User != "app" || cfg.WorkingDir != "/srv" || cfg.StopSignal != "SIGINT" {
		t.Errorf("config %+v", cfg)
	}
	if _, ok := cfg.Volumes["/data"]; !ok {
		t.Error("volume not added")
	}
	if ApplyChange(&cfg, "ENTRYPOINT tini") != nil || cfg.Cmd != nil || !slices.Equal(cfg.Entrypoint, []string{"/bin/sh", "-c", "tini"}) {
		t.Errorf("entrypoint %q cmd %q", cfg.Entrypoint, cfg.Cmd)
	}
	for _, bad := range []string{"RUN rm -rf /", "CMD", `ENV A="unterminated`, "ENV =x"} {
		if ApplyChange(&cfg, bad) == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}
