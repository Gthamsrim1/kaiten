// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package build

import (
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/layer"
	"github.com/Gthamsrim1/kaiten/internal/project"
)

func context(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "src/pkg"), 0o755)
	os.MkdirAll(filepath.Join(dir, "node_modules/x"), 0o755)
	os.WriteFile(filepath.Join(dir, "src/main.py"), []byte("print(1)"), 0o644)
	os.WriteFile(filepath.Join(dir, "src/pkg/mod.py"), []byte("x = 1"), 0o600)
	os.WriteFile(filepath.Join(dir, "src/debug.log"), []byte("noise"), 0o644)
	os.WriteFile(filepath.Join(dir, "node_modules/x/i.js"), []byte("big"), 0o644)
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a"), 0o644)
	os.WriteFile(filepath.Join(dir, "b.txt"), []byte("b"), 0o644)
	os.WriteFile(filepath.Join(dir, ".kaitenignore"), []byte("node_modules\n*.log\n**/debug.log\n"), 0o644)
	return dir
}

func builder(t *testing.T, dir string, recipes map[string]*project.Recipe) *Builder {
	t.Helper()
	t.Setenv("KAITEN_ROOT", t.TempDir())
	return &Builder{Dir: dir, Recipes: recipes, Tag: func(n string) string { return "t-" + n + ":latest" },
		Network: "none", Pull: "never", Out: io.Discard}
}

func tree(t *testing.T, img *image.Image) *layer.Node {
	t.Helper()
	root, err := image.Tree(img)
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func TestCopyFromContext(t *testing.T) {
	dir := context(t)
	r := &project.Recipe{From: "scratch", Workdir: "/app", Steps: []project.Step{
		{Copy: "src/ ./"},
		{Copy: "*.txt /docs/"},
		{Copy: "--chown=1000:50 --chmod=4711 a.txt /owned"},
		{Copy: "a.txt rel/renamed.txt"},
		{Copy: "a.txt ."},
		{Copy: "b.txt rel/.."},
	}, Cmd: project.Strings{"python", "main.py"}, Expose: []string{"8000"}, Labels: map[string]string{"k": "v"}}
	b := builder(t, dir, map[string]*project.Recipe{"app": r})
	img, err := b.Build("app")
	if err != nil {
		t.Fatal(err)
	}
	root := tree(t, img)
	for _, p := range []string{"app/main.py", "app/pkg/mod.py", "docs/a.txt", "docs/b.txt", "owned", "app/rel/renamed.txt", "app/a.txt", "app/b.txt"} {
		if layer.Lookup(root, p) == nil {
			t.Errorf("missing %s", p)
		}
	}
	for _, p := range []string{"app/debug.log", "app/node_modules", "node_modules"} {
		if layer.Lookup(root, p) != nil {
			t.Errorf("ignored file %s was copied", p)
		}
	}
	mod := layer.Lookup(root, "app/pkg/mod.py").Entry
	if mod.UID != 0 || mod.GID != 0 || mod.Mode != 0o600 || mod.Mtime != 0 {
		t.Errorf("mod.py: uid %d gid %d mode %o mtime %d", mod.UID, mod.GID, mod.Mode, mod.Mtime)
	}
	if o := layer.Lookup(root, "owned").Entry; o.UID != 1000 || o.GID != 50 {
		t.Errorf("--chown: %d:%d", o.UID, o.GID)
	}
	if m := layer.Lookup(root, "owned").Entry.Mode; m != 0o4711 {
		t.Errorf("--chmod: %o", m)
	}
	cfg := img.Config
	if cfg.WorkingDir != "/app" || !reflect.DeepEqual(cfg.Cmd, []string{"python", "main.py"}) || cfg.Labels["k"] != "v" {
		t.Errorf("config %+v", cfg)
	}
	if _, ok := cfg.ExposedPorts["8000/tcp"]; !ok {
		t.Errorf("expose %v", cfg.ExposedPorts)
	}
	if got, err := image.Get("t-app:latest"); err != nil || got.ID != img.ID || got.Intermediate {
		t.Errorf("final image not tagged: %v", err)
	}
}

var time0 = time.Unix(12345, 0)

func TestBuildsAreReproducible(t *testing.T) {
	dir := context(t)
	recipe := func() map[string]*project.Recipe {
		return map[string]*project.Recipe{"app": {From: "scratch", Steps: []project.Step{{Copy: "src /src"}}}}
	}
	b := builder(t, dir, recipe())
	first, _ := b.Build("app")
	os.Chtimes(filepath.Join(dir, "src/main.py"), time0, time0)
	second, _ := (&Builder{Dir: dir, Recipes: recipe(), Out: io.Discard, Pull: "never"}).Build("app")
	if first.ID != second.ID {
		t.Error("touching a file changed the image")
	}
	os.WriteFile(filepath.Join(dir, "src/main.py"), []byte("print(2)"), 0o644)
	third, _ := (&Builder{Dir: dir, Recipes: recipe(), Out: io.Discard, Pull: "never"}).Build("app")
	if third.ID == first.ID {
		t.Error("changing a file did not change the image")
	}
}

func TestStepsAndStages(t *testing.T) {
	dir := context(t)
	recipes := map[string]*project.Recipe{
		"base": {From: "scratch", Env: map[string]string{"A": "1"}, Steps: []project.Step{
			{Copy: "a.txt /out/a"},
			{Env: map[string]string{"B": "2", "A": "override"}},
			{Workdir: "/srv"}, {Workdir: "sub"}, {User: "nobody"},
		}, Entrypoint: project.Strings{"/bin/app"}, StopSignal: "SIGINT"},
		"final": {From: "base", Steps: []project.Step{{Copy: "--from=base /out/a /copied"}}},
	}
	b := builder(t, dir, recipes)
	img, err := b.Build("final")
	if err != nil {
		t.Fatal(err)
	}
	cfg := img.Config
	if !reflect.DeepEqual(cfg.Env, []string{"A=override", "B=2"}) || cfg.WorkingDir != "/srv/sub" || cfg.User != "nobody" {
		t.Errorf("config %+v", cfg)
	}
	if cfg.Entrypoint[0] != "/bin/app" || cfg.StopSignal != "SIGINT" {
		t.Errorf("base runtime settings not inherited: %+v", cfg)
	}
	root := tree(t, img)
	if layer.Lookup(root, "copied") == nil || layer.Lookup(root, "out/a") == nil {
		t.Error("stage copy failed")
	}
	if _, err := image.Get("t-base:latest"); err != nil {
		t.Error("dependency recipe not built and tagged")
	}
}

func TestBuildErrors(t *testing.T) {
	dir := context(t)
	for name, r := range map[string]*project.Recipe{
		"run on scratch":   {From: "scratch", Steps: []project.Step{{Run: "echo hi"}}},
		"bad --chmod":      {From: "scratch", Steps: []project.Step{{Copy: "--chmod=u+x a.txt /x"}}},
		"missing source":   {From: "scratch", Steps: []project.Step{{Copy: "nope.txt /"}}},
		"no destination":   {From: "scratch", Steps: []project.Step{{Copy: "a.txt"}}},
		"missing --from":   {From: "scratch", Steps: []project.Step{{Copy: "--from=ghost /x /y"}}},
		"empty step":       {From: "scratch", Steps: []project.Step{{}}},
		"missing base":     {From: "never-pulled:1"},
		"from path absent": {From: "scratch", Steps: []project.Step{{Copy: "--from=other /missing /y"}}},
	} {
		recipes := map[string]*project.Recipe{"x": r, "other": {From: "scratch"}}
		if _, err := builder(t, dir, recipes).Build("x"); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if _, err := builder(t, dir, nil).Build("unknown"); err == nil {
		t.Error("unknown recipe built")
	}
}

func TestDockerfileWithoutRun(t *testing.T) {
	dir := context(t)
	os.WriteFile(filepath.Join(dir, "Dockerfile"), []byte("FROM scratch AS files\nCOPY a.txt /a\nFROM scratch\nCOPY --from=files /a /b\nLABEL x=y\nCMD [\"/b\"]\n"), 0o644)
	b := builder(t, dir, map[string]*project.Recipe{"img": {Dockerfile: filepath.Join(dir, "Dockerfile")}})
	img, err := b.Build("img")
	if err != nil {
		t.Fatal(err)
	}
	if layer.Lookup(tree(t, img), "b") == nil || img.Config.Labels["x"] != "y" || img.Config.Cmd[0] != "/b" {
		t.Errorf("dockerfile image %+v", img.Config)
	}
}

func TestCacheHelpers(t *testing.T) {
	t.Setenv("KAITEN_ROOT", t.TempDir())
	st := &state{img: &image.Image{ID: "sha256:p"}, cfg: image.Config{Env: []string{"A=1"}}}
	k1 := cacheKey(st, project.Step{Run: "make"}, "")
	if k1 != cacheKey(st, project.Step{Run: "make"}, "") || k1 == cacheKey(st, project.Step{Run: "make all"}, "") {
		t.Error("cache key not stable or not specific")
	}
	st.cfg.Env = []string{"A=2"}
	if k1 == cacheKey(st, project.Step{Run: "make"}, "") {
		t.Error("env change did not change the cache key")
	}
	if _, err := cacheGet(k1); err == nil {
		t.Error("empty cache hit")
	}
	img, _ := image.NewLocal(nil, nil, image.Config{})
	cachePut(k1, img.ID)
	if got, err := cacheGet(k1); err != nil || got.ID != img.ID {
		t.Errorf("cache round trip: %v", err)
	}
	if v := cacheVolume("/root/.cache/pip/"); v != "kaiten-cache-root-cache-pip" {
		t.Errorf("cache volume %q", v)
	}
	if d := describe(project.Step{Run: "a\nb"}); d != "RUN a b" {
		t.Errorf("describe %q", d)
	}
}

func TestCopyChownNames(t *testing.T) {
	dir := context(t)
	os.MkdirAll(filepath.Join(dir, "etc"), 0o755)
	os.WriteFile(filepath.Join(dir, "etc/passwd"), []byte("root:x:0:0:root:/root:/bin/sh\napp:x:1001:1002::/home/app:/bin/sh\nsolo:x:1500:1500::/:/bin/sh\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "etc/group"), []byte("root:x:0:\napp:x:1003:\nstaff:x:50:app\n"), 0o644)
	recipes := map[string]*project.Recipe{
		"base": {From: "scratch", Steps: []project.Step{{Copy: "etc/passwd /etc/passwd"}, {Copy: "etc/group /etc/group"}}},
		"img": {From: "base", Steps: []project.Step{
			{Copy: "--chown=app:app a.txt /both"},
			{Copy: "--chown=app a.txt /user-only"},
			{Copy: "--chown=app:staff a.txt /named-group"},
			{Copy: "--chown=solo a.txt /no-same-group"},
			{Copy: "--chown=1000:50 a.txt /numeric"},
			{Copy: "--chown=33 a.txt /numeric-user"},
		}},
	}
	img, err := builder(t, dir, recipes).Build("img")
	if err != nil {
		t.Fatal(err)
	}
	root := tree(t, img)
	for p, want := range map[string][2]uint32{
		"both": {1001, 1003}, "user-only": {1001, 1003}, "named-group": {1001, 50},
		"no-same-group": {1500, 1500}, "numeric": {1000, 50}, "numeric-user": {33, 33},
	} {
		e := layer.Lookup(root, p).Entry
		if e.UID != want[0] || e.GID != want[1] {
			t.Errorf("%s owned by %d:%d, want %d:%d", p, e.UID, e.GID, want[0], want[1])
		}
	}

	for name, step := range map[string]string{
		"unknown user":  "--chown=ghost a.txt /x",
		"unknown group": "--chown=app:ghosts a.txt /x",
	} {
		bad := map[string]*project.Recipe{"base": recipes["base"], "x": {From: "base", Steps: []project.Step{{Copy: step}}}}
		if _, err := builder(t, dir, bad).Build("x"); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	scratch := map[string]*project.Recipe{"x": {From: "scratch", Steps: []project.Step{{Copy: "--chown=app a.txt /x"}}}}
	if _, err := builder(t, dir, scratch).Build("x"); err == nil || !strings.Contains(err.Error(), "/etc/passwd") {
		t.Errorf("name on scratch: %v", err)
	}
}

func TestDescribe(t *testing.T) {
	for step, want := range map[*project.Step]string{
		{Copy: "--from=@app/deps /a /b"}:             "COPY --from=deps /a /b",
		{Copy: "--from=@app/0 /a /b"}:                "COPY --from=stage-0 /a /b",
		{Workdir: "/app"}:                            "WORKDIR /app",
		{Env: map[string]string{"B": "2", "A": "1"}}: "ENV A=1 B=2",
	} {
		if got := describe(*step); got != want {
			t.Errorf("describe = %q, want %q", got, want)
		}
	}
	if stageLabel("image") != "" || stageLabel("@x/builder") != "builder " || fromName("alpine") != "docker.io/library/alpine:latest" {
		t.Error("stage labels")
	}
}

func TestCopyStaysInsideTheContext(t *testing.T) {
	dir := context(t)
	outside := t.TempDir()
	os.WriteFile(filepath.Join(outside, "secret"), []byte("TOPSECRET"), 0o600)
	os.Symlink(outside, filepath.Join(dir, "escape"))
	os.Symlink(filepath.Join(outside, "secret"), filepath.Join(dir, "filelink"))
	rel, _ := filepath.Rel(dir, filepath.Join(outside, "secret"))
	for name, spec := range map[string]string{
		"dot-dot":         rel + " /x",
		"symlinked dir":   "escape/secret /x",
		"glob through it": "escape/* /x/",
	} {
		recipes := map[string]*project.Recipe{"x": {From: "scratch", Steps: []project.Step{{Copy: spec}}}}
		if _, err := builder(t, dir, recipes).Build("x"); err == nil || !strings.Contains(err.Error(), "outside the build context") {
			t.Errorf("%s: %v", name, err)
		}
	}
	recipes := map[string]*project.Recipe{"x": {From: "scratch", Steps: []project.Step{{Copy: "filelink /x"}}}}
	img, err := builder(t, dir, recipes).Build("x")
	if err != nil {
		t.Fatal(err)
	}
	tree, _ := image.Tree(img)
	if n := layer.Lookup(tree, "x"); n == nil || n.Entry.Kind != layer.Symlink {
		t.Error("a symlink source was not copied as a symlink")
	}
	for _, src := range []string{".", "./"} {
		recipes = map[string]*project.Recipe{"x": {From: "scratch", Steps: []project.Step{{Copy: src + " /app"}}}}
		img, err = builder(t, dir, recipes).Build("x")
		if err != nil {
			t.Fatalf("COPY %s: %v", src, err)
		}
		tree, _ = image.Tree(img)
		if n := layer.Lookup(tree, "app/escape"); n == nil || n.Entry.Kind != layer.Symlink {
			t.Errorf("COPY %s did not keep the outward link as a symlink", src)
		}
	}
}
