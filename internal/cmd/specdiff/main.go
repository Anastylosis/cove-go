// Command specdiff shows what changed, between two saved Cove OpenAPI
// documents, in the paths and schemas cove-go uses (openapi/used.txt).
//
//	go run ./internal/cmd/specdiff openapi/v1.8.0.json new.json
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
)

type spec struct {
	Info struct {
		Version string `json:"version"`
	} `json:"info"`
	Paths      map[string]map[string]json.RawMessage `json:"paths"`
	Components struct {
		Schemas map[string]schema `json:"schemas"`
	} `json:"components"`
}

type schema struct {
	Required   []string                   `json:"required"`
	Properties map[string]json.RawMessage `json:"properties"`
	Enum       []any                      `json:"enum"`
}

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: specdiff OLD.json NEW.json")
		os.Exit(2)
	}
	oldSpec, newSpec := load(os.Args[1]), load(os.Args[2])
	paths, schemas := used("openapi/used.txt")
	fmt.Printf("Cove %s -> %s\n", oldSpec.Info.Version, newSpec.Info.Version)

	changes := 0
	report := func(format string, args ...any) {
		changes++
		fmt.Printf("  "+format+"\n", args...)
	}
	for _, p := range paths {
		method, path, _ := strings.Cut(p, " ")
		m := strings.ToLower(method)
		o, n := oldSpec.Paths[path][m], newSpec.Paths[path][m]
		switch {
		case n == nil:
			report("GONE      %s", p)
		case !jsonEqual(o, n):
			report("CHANGED   %s", p)
		}
	}
	for _, name := range schemas {
		o, okOld := oldSpec.Components.Schemas[name]
		n, okNew := newSpec.Components.Schemas[name]
		if !okNew {
			report("GONE      schema %s", name)
			continue
		}
		if !okOld {
			continue
		}
		for _, k := range sortedKeys(o.Properties) {
			if _, ok := n.Properties[k]; !ok {
				report("REMOVED   %s.%s", name, k)
			} else if !jsonEqual(o.Properties[k], n.Properties[k]) {
				report("RETYPED   %s.%s: %s -> %s", name, k, compact(o.Properties[k]), compact(n.Properties[k]))
			}
		}
		for _, k := range sortedKeys(n.Properties) {
			if _, ok := o.Properties[k]; !ok {
				report("ADDED     %s.%s %s", name, k, compact(n.Properties[k]))
			}
		}
		if !reflect.DeepEqual(o.Enum, n.Enum) {
			report("ENUM      %s: %v -> %v", name, o.Enum, n.Enum)
		}
		for _, r := range n.Required {
			if !slices.Contains(o.Required, r) {
				report("REQUIRED  %s.%s is now required", name, r)
			}
		}
	}
	if changes == 0 {
		fmt.Println("  nothing cove-go uses changed")
	}
}

func load(path string) spec {
	b, err := os.ReadFile(path)
	if err != nil {
		fail(err)
	}
	var s spec
	if err := json.Unmarshal(b, &s); err != nil {
		fail(fmt.Errorf("%s: %w", path, err))
	}
	return s
}

func used(path string) (paths, schemas []string) {
	f, err := os.Open(path)
	if err != nil {
		fail(err)
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		switch {
		case line == "" || strings.HasPrefix(line, "#"):
		case strings.HasPrefix(line, "schema "):
			schemas = append(schemas, strings.TrimPrefix(line, "schema "))
		default:
			paths = append(paths, line)
		}
	}
	if err := sc.Err(); err != nil {
		fail(err)
	}
	return paths, schemas
}

func jsonEqual(a, b json.RawMessage) bool {
	var x, y any
	_ = json.Unmarshal(a, &x)
	_ = json.Unmarshal(b, &y)
	return reflect.DeepEqual(x, y)
}

func compact(raw json.RawMessage) string {
	var b bytes.Buffer
	if json.Compact(&b, raw) != nil {
		return string(raw)
	}
	return b.String()
}

func sortedKeys(m map[string]json.RawMessage) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "specdiff:", err)
	os.Exit(1)
}
