// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package project

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const sample = `
name: shop
images:
  api:
    from: python:3.12-alpine
    workdir: /app
    steps:
      - copy: requirements.txt /app/
      - run: pip install -r requirements.txt
        cache: /root/.cache/pip
      - copy: . /app
    cmd: [python, app.py]
services:
  db:
    image: postgres:16-alpine
    env: {POSTGRES_PASSWORD: "${DB_PASS:-secret}"}
    volumes: [pgdata:/var/lib/postgresql/data]
    ready: pg_isready -U postgres
  api:
    image: api
    after: [db]
    ports: ["${API_PORT}:8000"]
    command: python app.py --port 8000
`

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "kaiten.yml"), []byte(sample), 0o644)
	os.WriteFile(filepath.Join(dir, ".env"), []byte("API_PORT=9000\n"), 0o644)

	f, err := Load(filepath.Join(dir, "kaiten.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if f.Services["db"].Env["POSTGRES_PASSWORD"] != "secret" {
		t.Error("default interpolation failed")
	}
	if f.Services["api"].Ports[0] != "9000:8000" {
		t.Errorf(".env interpolation failed: %v", f.Services["api"].Ports)
	}
	if got := f.Services["api"].Command; !reflect.DeepEqual(got, Strings{"python", "app.py", "--port", "8000"}) {
		t.Errorf("string command = %q", got)
	}
	if steps := f.Images["api"].Steps; len(steps) != 3 || steps[1].Cache[0] != "/root/.cache/pip" {
		t.Errorf("steps = %+v", steps)
	}
	order, _ := f.Order()
	if !reflect.DeepEqual(order, []string{"db", "api"}) {
		t.Errorf("order = %v", order)
	}
	if f.ImageTag("api") != "shop-api:latest" {
		t.Errorf("tag = %s", f.ImageTag("api"))
	}
}

func TestValidate(t *testing.T) {
	for _, bad := range []string{
		"services: {a: {image: x, after: [b]}}",
		"services: {a: {image: x, after: [b]}, b: {image: y, after: [a]}}",
		"services: {a: {}}",
		"images: {a: {}}",
		"services: {a: {image: x, typo: 1}}",
		"services: {a: {image: x, volumes: [\"x/../../..:/data\"]}}",
		"services: {a: {image: x, volumes: [\"a/b:/data\"]}}",
		"name: ../../x\nservices: {a: {image: x, volumes: [\"data:/data\"]}}",
		"name: Shop\nservices: {a: {image: x}}",
	} {
		dir := t.TempDir()
		os.WriteFile(filepath.Join(dir, "kaiten.yml"), []byte(bad), 0o644)
		if _, err := Load(filepath.Join(dir, "kaiten.yml")); err == nil {
			t.Errorf("accepted invalid file: %s", strings.TrimSpace(bad))
		}
	}
}

func TestSplit(t *testing.T) {
	got := Split(`sh -c "echo 'hi there'" a\ b ''`)
	want := []string{"sh", "-c", "echo 'hi there'", "a b", ""}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q", got)
	}
}
