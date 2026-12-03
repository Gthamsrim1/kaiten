// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"text/tabwriter"
	"text/template"
)

var templateFuncs = template.FuncMap{
	"json": func(v any) string {
		b, _ := json.Marshal(v)
		return string(b)
	},
	"join":  strings.Join,
	"split": strings.Split,
	"lower": strings.ToLower,
	"upper": strings.ToUpper,
	"title": func(s string) string {
		if s == "" {
			return s
		}
		return strings.ToUpper(s[:1]) + s[1:]
	},
	"truncate": func(s string, n int) string {
		if len(s) > n {
			return s[:n]
		}
		return s
	},
}

var fieldRef = regexp.MustCompile(`\{\{\s*\.(\w+)\s*\}\}`)

func printFormatted(format string, items []any, headers map[string]string) {
	table := strings.HasPrefix(format, "table")
	body := strings.TrimSpace(strings.TrimPrefix(format, "table"))
	if body == "" {
		body = "{{json .}}"
	}
	body = strings.NewReplacer(`\t`, "\t", `\n`, "\n").Replace(body)
	tmpl, err := template.New("format").Funcs(templateFuncs).Parse(body)
	if err != nil {
		fatalf("invalid --format: %v", err)
	}
	var out bytes.Buffer
	if table {
		out.WriteString(fieldRef.ReplaceAllStringFunc(body, func(m string) string {
			name := fieldRef.FindStringSubmatch(m)[1]
			if h, ok := headers[name]; ok {
				return h
			}
			return strings.ToUpper(name)
		}) + "\n")
	}
	for _, it := range items {
		if err := tmpl.Execute(&out, it); err != nil {
			fatalf("--format: %v", err)
		}
		out.WriteByte('\n')
	}
	if !table {
		os.Stdout.Write(out.Bytes())
		return
	}
	w := tabwriter.NewWriter(os.Stdout, 0, 4, 3, ' ', 0)
	w.Write(out.Bytes())
	w.Flush()
}

type filters map[string][]string

func parseFilters(list []string) filters {
	f := filters{}
	for _, kv := range list {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			fatalf("invalid --filter %q (want KEY=VALUE)", kv)
		}
		f[k] = append(f[k], v)
	}
	return f
}

func (f filters) check(known ...string) {
	for k := range f {
		ok := false
		for _, n := range known {
			ok = ok || k == n
		}
		if !ok {
			fatalf("unsupported filter %q (supported: %s)", k, strings.Join(known, ", "))
		}
	}
}

func (f filters) any(key string, match func(v string) bool) bool {
	vals, ok := f[key]
	if !ok {
		return true
	}
	for _, v := range vals {
		if match(v) {
			return true
		}
	}
	return false
}

func labelMatch(labels map[string]string, spec string) bool {
	k, v, hasValue := strings.Cut(spec, "=")
	got, ok := labels[k]
	return ok && (!hasValue || got == v)
}
