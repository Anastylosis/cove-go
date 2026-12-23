package cove

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// See docs/testing.md: every request a test sends is checked against the
// OpenAPI document of the Cove release this module targets.

const (
	targetSpec = "openapi/v1.9.0.json"
	usedList   = "openapi/used.txt"
)

// specIgnoredQuery are query keys Cove ignores on purpose: the cache nonce.
var specIgnoredQuery = map[string]bool{"_cg": true}

type specOp struct {
	key      string // "POST /api/videos/find"
	re       *regexp.Regexp
	groups   []string // path parameter name per capture group
	literals int
	params   map[string]specParam // "query:name", "path:name"
	body     map[string]*jsonschema.Schema
	bodyReq  bool
	multi    map[string]bool // multipart field names, nil if no multipart body
}

type specParam struct {
	required bool
	array    bool
	schema   *jsonschema.Schema
}

var (
	specOps      []*specOp
	specDoc      map[string]any
	specUsed     map[string]bool // operation → listed as called by tests only
	specSkipped  map[string]bool // listed as not wrapped, with a reason
	specMu       sync.Mutex
	specFailures = map[string]string{}
	specSent     = map[string]bool{}
)

func TestMain(m *testing.M) {
	if _, err := os.Stat(filepath.Dir(targetSpec)); errors.Is(err, fs.ErrNotExist) {
		fmt.Println("the tests need Cove's OpenAPI document, which is in the repository and not in the module: skipped")
		os.Exit(0)
	}
	if err := loadSpec(targetSpec, usedList); err != nil {
		fmt.Fprintln(os.Stderr, "loading OpenAPI document:", err)
		os.Exit(2)
	}
	http.DefaultTransport = specCheckingTransport{next: http.DefaultTransport}
	code := m.Run()
	// A whole run must send every operation the client uses at least once.
	if code == 0 && flag.Lookup("test.run").Value.String() == "" {
		var unsent []string
		for k, testOnly := range specUsed {
			if !testOnly && !specSent[k] {
				unsent = append(unsent, k)
			}
		}
		sort.Strings(unsent)
		if len(unsent) > 0 {
			fmt.Fprintf(os.Stderr, "\n%d operation(s) in %s that no test sends:\n  %s\n", len(unsent), usedList, strings.Join(unsent, "\n  "))
			code = 1
		}
	}
	if code == 0 && len(specFailures) > 0 {
		keys := make([]string, 0, len(specFailures))
		for k := range specFailures {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		fmt.Fprintf(os.Stderr, "\n%d request(s) do not validate against %s:\n", len(keys), targetSpec)
		for _, k := range keys {
			fmt.Fprintf(os.Stderr, "\n--- %s\n%s\n", k, specFailures[k])
		}
		code = 1
	}
	os.Exit(code)
}

func loadSpec(specPath, usedPath string) error {
	f, err := os.Open(specPath)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	raw, err := jsonschema.UnmarshalJSON(f)
	if err != nil {
		return err
	}
	doc, ok := raw.(map[string]any)
	if !ok {
		return fmt.Errorf("%s: not an object", specPath)
	}
	paths, _ := doc["paths"].(map[string]any)
	adjustSchemas(doc, doc)
	specDoc = doc

	// Inline schemas are copied under x-cg so that each compiles with the
	// document as its resource and its #/components refs resolve.
	var pending []func(*jsonschema.Compiler) error
	slots := []any{}
	slot := func(s any, set func(*jsonschema.Schema)) {
		n := len(slots)
		slots = append(slots, s)
		pending = append(pending, func(c *jsonschema.Compiler) error {
			sch, err := c.Compile("cove.json#/x-cg/" + strconv.Itoa(n))
			if err != nil {
				return err
			}
			set(sch)
			return nil
		})
	}

	for p, item := range paths {
		pi, _ := item.(map[string]any)
		shared, _ := pi["parameters"].([]any)
		for method, o := range pi {
			if method == "parameters" {
				continue
			}
			op, _ := o.(map[string]any)
			so := &specOp{
				key:    strings.ToUpper(method) + " " + p,
				params: map[string]specParam{},
				body:   map[string]*jsonschema.Schema{},
			}
			so.re, so.groups, so.literals = templateRegexp(p)
			params, _ := op["parameters"].([]any)
			for _, prm := range append(append([]any{}, shared...), params...) {
				pm := resolveRef(doc, prm)
				name, _ := pm["name"].(string)
				in, _ := pm["in"].(string)
				req, _ := pm["required"].(bool)
				schema, _ := pm["schema"].(map[string]any)
				k := in + ":" + name
				sp := specParam{required: req || in == "path", array: schemaIsArray(doc, schema)}
				so.params[k] = sp
				if schema != nil {
					slot(schema, func(s *jsonschema.Schema) {
						v := so.params[k]
						v.schema = s
						so.params[k] = v
					})
				}
			}
			if rb := resolveRef(doc, op["requestBody"]); rb != nil {
				so.bodyReq, _ = rb["required"].(bool)
				content, _ := rb["content"].(map[string]any)
				for ct, media := range content {
					schema, _ := media.(map[string]any)["schema"].(map[string]any)
					if schema == nil {
						continue
					}
					switch ct {
					case "multipart/form-data":
						so.multi = map[string]bool{}
						for name := range resolveRef(doc, schema)["properties"].(map[string]any) {
							so.multi[name] = true
						}
					case "application/x-www-form-urlencoded":
						// Cove documents some uploads as this, with the file's own
						// properties; they are multipart with a "file" field.
						so.multi = map[string]bool{"file": true}
						all, _ := schema["allOf"].([]any)
						for _, part := range all[min(1, len(all)):] { // the fields beside the file
							for name := range resolveRef(doc, part)["properties"].(map[string]any) {
								so.multi[name] = true
							}
						}
					default:
						slot(schema, func(s *jsonschema.Schema) { so.body[ct] = s })
					}
				}
			}
			specOps = append(specOps, so)
		}
	}
	doc["x-cg"] = slots

	c := jsonschema.NewCompiler()
	c.DefaultDraft(jsonschema.Draft2020)
	c.AssertFormat()
	if err := c.AddResource("cove.json", doc); err != nil {
		return err
	}
	for _, fn := range pending {
		if err := fn(c); err != nil {
			return err
		}
	}
	// Most specific template first: /api/videos/find before /api/videos/{id}.
	sort.Slice(specOps, func(i, j int) bool {
		if specOps[i].literals != specOps[j].literals {
			return specOps[i].literals > specOps[j].literals
		}
		return specOps[i].key < specOps[j].key
	})

	return loadUsed(usedPath)
}

// adjustSchemas drops nullable properties from every required list: Cove's
// DTOs are positional records, documented with each constructor parameter
// required, but its JSON reader fills a missing one with its default, so
// leaving a nullable property out means null. It also closes every object
// to unknown properties, which Cove silently ignores, and reads "null or
// anything" as a choice, since null is both.
func adjustSchemas(doc map[string]any, v any) {
	switch x := v.(type) {
	case map[string]any:
		if _, ok := x["properties"].(map[string]any); ok {
			if _, set := x["additionalProperties"]; !set {
				x["additionalProperties"] = false
			}
		}
		if alts, ok := x["oneOf"].([]any); ok && schemaIsNullable(doc, x) {
			delete(x, "oneOf")
			x["anyOf"] = alts
		}
		if req, ok := x["required"].([]any); ok {
			props, _ := x["properties"].(map[string]any)
			kept := []any{}
			for _, r := range req {
				name, _ := r.(string)
				if !schemaIsNullable(doc, props[name]) {
					kept = append(kept, r)
				}
			}
			x["required"] = kept
		}
		for _, c := range x {
			adjustSchemas(doc, c)
		}
	case []any:
		for _, c := range x {
			adjustSchemas(doc, c)
		}
	}
}

func schemaIsNullable(doc map[string]any, v any) bool {
	s := resolveRef(doc, v)
	if s == nil {
		return false
	}
	if t, ok := s["type"].([]any); ok {
		for _, x := range t {
			if x == "null" {
				return true
			}
		}
	}
	if s["type"] == "null" {
		return true
	}
	for _, k := range []string{"oneOf", "anyOf"} {
		alts, _ := s[k].([]any)
		for _, a := range alts {
			if schemaIsNullable(doc, a) {
				return true
			}
		}
	}
	return false
}

func templateRegexp(p string) (*regexp.Regexp, []string, int) {
	segs := strings.Split(p, "/")
	var groups []string
	lit := 0
	for i, s := range segs {
		// A parameter may have a fixed ending: {profile}.m3u8.
		if name, ending, ok := strings.Cut(s, "}"); ok && strings.HasPrefix(name, "{") {
			one := "([^/]+)"
			if name == "{path" { // the one parameter that takes slashes
				one = "(.+)"
			}
			segs[i] = one + regexp.QuoteMeta(ending)
			groups = append(groups, name[1:])
			continue
		}
		segs[i] = regexp.QuoteMeta(s)
		lit++
	}
	return regexp.MustCompile("^" + strings.Join(segs, "/") + "$"), groups, lit
}

func resolveRef(doc map[string]any, v any) map[string]any {
	m, _ := v.(map[string]any)
	for m != nil {
		ref, ok := m["$ref"].(string)
		if !ok {
			return m
		}
		var cur any = doc
		for _, part := range strings.Split(strings.TrimPrefix(ref, "#/"), "/") {
			part = strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
			cur = cur.(map[string]any)[part]
		}
		m, _ = cur.(map[string]any)
	}
	return m
}

func schemaIsArray(doc map[string]any, s map[string]any) bool {
	s = resolveRef(doc, s)
	switch t := s["type"].(type) {
	case string:
		return t == "array"
	case []any:
		for _, x := range t {
			if x == "array" {
				return true
			}
		}
	}
	return false
}

type specCheckingTransport struct{ next http.RoundTripper }

func (t specCheckingTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Response != nil { // following a redirect: Cove wrote this URL
		return t.next.RoundTrip(r)
	}
	var body []byte
	if r.Body != nil {
		b, err := io.ReadAll(r.Body)
		_ = r.Body.Close()
		if err != nil {
			return nil, err
		}
		body = b
		r.Body = io.NopCloser(bytes.NewReader(b))
	}
	op, problems := checkRequest(r.Method, r.URL, r.Header.Get("Content-Type"), body)
	specMu.Lock()
	if op != "" {
		specSent[op] = true
	}
	if len(problems) > 0 {
		specFailures[r.Method+" "+r.URL.Path] = strings.Join(problems, "\n")
	}
	specMu.Unlock()
	return t.next.RoundTrip(r)
}

// checkRequest returns the operation the request matched and why Cove would
// reject it, if it would.
func checkRequest(method string, u *url.URL, contentType string, body []byte) (string, []string) {
	var op *specOp
	var match []string
	for _, o := range specOps {
		if !strings.HasPrefix(o.key, method+" ") {
			continue
		}
		if m := o.re.FindStringSubmatch(u.Path); m != nil {
			op, match = o, m
			break
		}
	}
	if op == nil {
		return "", []string{"no operation in the OpenAPI document"}
	}
	var problems []string
	if _, ok := specUsed[op.key]; !ok {
		problems = append(problems, op.key+" is not listed in "+usedList)
	}
	problems = append(problems, checkParams(op, match[1:], u.Query())...)
	return op.key, append(problems, checkBody(op, contentType, body)...)
}

func checkParams(op *specOp, pathVals []string, q url.Values) []string {
	var problems []string
	for i, name := range op.groups {
		v, _ := url.PathUnescape(pathVals[i])
		if err := validateParam(op.params["path:"+name], []string{v}); err != nil {
			problems = append(problems, "path "+name+": "+err.Error())
		}
	}
	for name, vals := range q {
		if specIgnoredQuery[name] {
			continue
		}
		p, ok := op.params["query:"+name]
		if !ok {
			problems = append(problems, "query "+name+": not a parameter of "+op.key)
			continue
		}
		if err := validateParam(p, vals); err != nil {
			problems = append(problems, "query "+name+": "+err.Error())
		}
	}
	for k, p := range op.params {
		if name, ok := strings.CutPrefix(k, "query:"); ok && p.required && !q.Has(name) {
			problems = append(problems, "query "+name+": required")
		}
	}
	return problems
}

func checkBody(op *specOp, contentType string, body []byte) []string {
	if len(body) == 0 {
		if op.bodyReq {
			return []string{"body: required"}
		}
		return nil
	}
	mt, mparams, _ := mime.ParseMediaType(contentType)
	if mt == "multipart/form-data" {
		if op.multi == nil {
			return []string{"body: multipart is not accepted"}
		}
		var problems []string
		mr := multipart.NewReader(bytes.NewReader(body), mparams["boundary"])
		for {
			part, err := mr.NextPart()
			if err == io.EOF {
				return problems
			}
			if err != nil {
				return append(problems, "body: "+err.Error())
			}
			if !op.multi[part.FormName()] {
				problems = append(problems, "body: multipart field "+part.FormName()+" is not in the form")
			}
		}
	}
	sch, ok := op.body[mt]
	if !ok {
		return []string{"body: " + mt + " is not accepted"}
	}
	v, err := jsonschema.UnmarshalJSON(bytes.NewReader(body))
	if err != nil {
		return []string{"body: " + err.Error()}
	}
	if err := sch.Validate(v); err != nil {
		return []string{"body: " + err.Error() + "\n" + string(body)}
	}
	return nil
}

// validateParam checks query or path values, which arrive as text, against
// the schema: as a JSON number or boolean when they read as one, else as a
// string.
func validateParam(p specParam, vals []string) error {
	if p.schema == nil {
		return nil
	}
	typed := func(s string) any {
		if v, err := jsonschema.UnmarshalJSON(strings.NewReader(s)); err == nil {
			switch v.(type) {
			case json.Number, bool:
				return v
			}
		}
		return s
	}
	if p.array {
		arr := make([]any, len(vals))
		for i, s := range vals {
			arr[i] = typed(s)
		}
		return p.schema.Validate(arr)
	}
	if len(vals) != 1 {
		return fmt.Errorf("sent %d times", len(vals))
	}
	if err := p.schema.Validate(typed(vals[0])); err != nil {
		if p.schema.Validate(vals[0]) == nil {
			return nil
		}
		return err
	}
	return nil
}

func TestRequestCheckRejects(t *testing.T) {
	mp := func(field string) (string, []byte) {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		w, _ := mw.CreateFormFile(field, "c.jpg")
		_, _ = w.Write([]byte("x"))
		_ = mw.Close()
		return mw.FormDataContentType(), buf.Bytes()
	}
	goodCT, goodMP := mp("file")
	badCT, badMP := mp("image")
	cases := []struct {
		name, method, target, ct, body string
		ok                             bool
	}{
		{"valid find", "POST", "/api/videos/find", "application/json", `{"findFilter":{"page":1}}`, true},
		{"valid create", "POST", "/api/performers", "application/json", `{"name":"A","favorite":false}`, true},
		{"valid multipart", "POST", "/api/videos/1/image", goodCT, string(goodMP), true},
		{"nonce allowed", "GET", "/api/videos/1?_cg=ab", "", "", true},
		{"unknown path", "GET", "/api/nowhere", "", "", false},
		{"parameter with an ending", "GET", "/api/stream/video/1/hls/720p.m3u8", "", "", true},
		{"parameter without its ending", "GET", "/api/stream/video/1/hls/720p", "", "", false},
		{"wrong method", "PATCH", "/api/videos/1", "", "", false},
		{"not in used.txt", "GET", "/api/faces", "", "", false},
		{"bad path value", "GET", "/api/videos/x1", "", "", false},
		{"unknown query", "GET", "/api/videos/1?bogus=1", "", "", false},
		{"wrong body type", "POST", "/api/videos/find", "application/json", `{"findFilter":{"page":"one"}}`, false},
		{"unknown body field", "POST", "/api/videos/find", "application/json", `{"findFiltr":{}}`, false},
		{"open dictionary", "PUT", "/api/videos/1", "application/json", `{"customFields":{"any":1}}`, true},
		{"missing non-null", "POST", "/api/performers", "application/json", `{"name":"A"}`, false},
		{"body required", "POST", "/api/videos/find", "", "", false},
		{"bad multipart field", "POST", "/api/videos/1/image", badCT, string(badMP), false},
		{"bad uuid", "GET", "/api/videos/duplicate-searches/s-1", "", "", false},
	}
	for _, tc := range cases {
		u, _ := url.Parse(tc.target)
		_, got := checkRequest(tc.method, u, tc.ct, []byte(tc.body))
		if (len(got) == 0) != tc.ok {
			t.Errorf("%s: problems %q, want ok=%v", tc.name, got, tc.ok)
		}
	}
}

// The README's coverage sentence is counted from openapi/used.txt and the
// OpenAPI document; see docs/testing.md.
func TestREADMECoverage(t *testing.T) {
	inSpec := map[string]bool{}
	for _, op := range specOps {
		inSpec[op.key] = true
	}
	wrapped := 0
	for op, testOnly := range specUsed {
		if !inSpec[op] {
			t.Errorf("%s: %s is not in the OpenAPI document", usedList, op)
		}
		if !testOnly {
			wrapped++
		}
	}
	for op := range specSkipped {
		if !inSpec[op] {
			t.Errorf("%s: skipped %s is not in the OpenAPI document", usedList, op)
		}
		if _, used := specUsed[op]; used {
			t.Errorf("%s: %s is both used and skipped", usedList, op)
		}
	}
	readme, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("wraps %d of the %d operations", wrapped, len(specOps))
	if !strings.Contains(strings.Join(strings.Fields(string(readme)), " "), want) {
		t.Errorf("README.md should say %q (%d more are listed as not wrapped)", want, len(specSkipped))
	}
}

func loadUsed(usedPath string) error {
	uf, err := os.Open(usedPath)
	if err != nil {
		return err
	}
	defer func() { _ = uf.Close() }()
	specUsed = map[string]bool{}
	specSkipped = map[string]bool{}
	testOnly, skipped := false, false
	sc := bufio.NewScanner(uf)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		switch {
		case strings.HasPrefix(line, "# Called only by the integration tests"):
			testOnly = true
		case strings.HasPrefix(line, "# Not wrapped"):
			skipped = true
		case line != "" && !strings.HasPrefix(line, "#") && strings.Contains(line, " /") && skipped:
			specSkipped[line] = true
		case line != "" && !strings.HasPrefix(line, "#") && strings.Contains(line, " /"):
			specUsed[line] = testOnly
		}
	}
	return sc.Err()
}
