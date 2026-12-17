package contract

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/format"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"regexp"
	"sort"
	"strings"
	"testing"
	"unicode"
)

// Slice 51: can a client be generated from the contract? A small generator in this file turns the contract into Go
// source in memory (standard library only, nothing written to disk), and the source is parsed and type-checked. It
// proves the contract is usable by a generator that understands the constructs this contract uses; it does not prove
// that an external generator would accept it.

func clone(t *testing.T, doc obj) obj {
	t.Helper()
	b, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	var out obj
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

var pathParamRE = regexp.MustCompile(`\{([^}]+)\}`)

// params returns the parameters of an operation: those of its path item and its own, with $ref resolved.
func params(doc obj, o operation) []obj {
	var out []obj
	add := func(list any) {
		items, _ := list.([]any)
		for _, it := range items {
			p, _ := it.(obj)
			if ref, ok := p["$ref"].(string); ok {
				p, _ = resolve(doc, ref).(obj)
			}
			if p != nil {
				out = append(out, p)
			}
		}
	}
	add(get(doc, "paths", o.path, "parameters"))
	add(o.op["parameters"])
	return out
}

func checkPathParams(doc obj) []string {
	var problems []string
	for _, o := range operations(doc) {
		inPath := map[string]bool{}
		for _, m := range pathParamRE.FindAllStringSubmatch(o.path, -1) {
			inPath[m[1]] = true
		}
		declared := map[string]bool{}
		for _, p := range params(doc, o) {
			if p["in"] != "path" {
				continue
			}
			name, _ := p["name"].(string)
			declared[name] = true
			if req, _ := p["required"].(bool); !req {
				problems = append(problems, fmt.Sprintf("%s %s: path parameter %q is not required: true", o.method, o.path, name))
			}
		}
		for n := range inPath {
			if !declared[n] {
				problems = append(problems, fmt.Sprintf("%s %s: path parameter %q is used in the path but not declared", o.method, o.path, n))
			}
		}
		for n := range declared {
			if !inPath[n] {
				problems = append(problems, fmt.Sprintf("%s %s: path parameter %q is declared but not in the path", o.method, o.path, n))
			}
		}
	}
	sort.Strings(problems)
	return problems
}

var operationIDRE = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]*$`)

func goName(s string) string {
	var b strings.Builder
	up := true
	for _, r := range s {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			up = true
			continue
		}
		if up {
			r = unicode.ToUpper(r)
			up = false
		}
		b.WriteRune(r)
	}
	return b.String()
}

func checkOperationNames(doc obj) []string {
	var problems []string
	seen := map[string]string{}
	for _, o := range operations(doc) {
		id, _ := o.op["operationId"].(string)
		if !operationIDRE.MatchString(id) {
			problems = append(problems, fmt.Sprintf("%s %s: operationId %q is not a plain identifier", o.method, o.path, id))
			continue
		}
		name := goName(id)
		if prev, ok := seen[name]; ok {
			problems = append(problems, fmt.Sprintf("%s %s: operationId %q collides with %s as %s", o.method, o.path, id, prev, name))
		}
		seen[name] = o.method + " " + o.path
	}
	sort.Strings(problems)
	return problems
}

// schemaRoots lists every place the contract holds a schema, keyed by its location.
func schemaRoots(doc obj) map[string]any {
	roots := map[string]any{}
	if s, ok := get(doc, "components", "schemas").(obj); ok {
		for n, v := range s {
			roots["components/schemas/"+n] = v
		}
	}
	content := func(loc string, c any) {
		m, _ := c.(obj)
		for ct, v := range m {
			if s := get(v, "schema"); s != nil {
				roots[loc+"/content/"+ct] = s
			}
		}
	}
	if r, ok := get(doc, "components", "responses").(obj); ok {
		for n, v := range r {
			content("components/responses/"+n, get(v, "content"))
		}
	}
	if r, ok := get(doc, "components", "parameters").(obj); ok {
		for n, v := range r {
			if s := get(v, "schema"); s != nil {
				roots["components/parameters/"+n] = s
			}
		}
	}
	for _, o := range operations(doc) {
		loc := o.method + " " + o.path
		content(loc+" requestBody", get(o.op, "requestBody", "content"))
		if rs, ok := o.op["responses"].(obj); ok {
			for code, v := range rs {
				content(loc+" response "+code, get(v, "content"))
			}
		}
		if ps, ok := o.op["parameters"].([]any); ok {
			for i, p := range ps {
				if s := get(p, "schema"); s != nil {
					roots[fmt.Sprintf("%s parameter %d", loc, i)] = s
				}
			}
		}
	}
	return roots
}

var knownTypes = map[string]bool{"string": true, "integer": true, "number": true, "boolean": true, "array": true, "object": true, "null": true}

// typeNames returns the declared type names of a schema: "type" is a string or a list of strings.
func typeNames(s obj) ([]string, bool) {
	switch v := s["type"].(type) {
	case nil:
		return nil, true
	case string:
		return []string{v}, true
	case []any:
		var out []string
		for _, x := range v {
			str, ok := x.(string)
			if !ok {
				return nil, false
			}
			out = append(out, str)
		}
		return out, true
	}
	return nil, false
}

// walkSchema visits a schema and every schema inside it; f gets the location and the schema.
func walkSchema(s any, loc string, f func(loc string, s obj)) {
	m, ok := s.(obj)
	if !ok {
		return
	}
	f(loc, m)
	if props, ok := m["properties"].(obj); ok {
		for n, v := range props {
			walkSchema(v, loc+"/properties/"+n, f)
		}
	}
	walkSchema(m["items"], loc+"/items", f)
	walkSchema(m["additionalProperties"], loc+"/additionalProperties", f)
	for _, k := range []string{"allOf", "oneOf", "anyOf"} {
		if list, ok := m[k].([]any); ok {
			for i, v := range list {
				walkSchema(v, fmt.Sprintf("%s/%s/%d", loc, k, i), f)
			}
		}
	}
}

func checkSchemaTypes(doc obj) []string {
	var problems []string
	for loc, root := range schemaRoots(doc) {
		walkSchema(root, loc, func(l string, s obj) {
			names, ok := typeNames(s)
			if !ok {
				problems = append(problems, l+": type is neither a string nor a list of strings")
			}
			for _, n := range names {
				if !knownTypes[n] {
					problems = append(problems, fmt.Sprintf("%s: type %q is not understood", l, n))
				}
			}
		})
	}
	sort.Strings(problems)
	return problems
}

func TestClientCheck_PathParametersAreDeclared(t *testing.T) {
	doc := load(t)
	if p := checkPathParams(doc); len(p) > 0 {
		t.Errorf("%d problems:\n%s", len(p), strings.Join(p, "\n"))
	}
	t.Run("broken", func(t *testing.T) {
		bad := clone(t, doc)
		var victim operation
		for _, o := range operations(bad) {
			if strings.Contains(o.path, "{") {
				victim = o
				break
			}
		}
		victim.op["parameters"] = []any{}
		delete(get(bad, "paths", victim.path).(obj), "parameters")
		p := checkPathParams(bad)
		if len(p) == 0 || !strings.Contains(strings.Join(p, "\n"), victim.method+" "+victim.path) {
			t.Fatalf("an operation with its path parameters removed was not reported: %v", p)
		}
	})
}

func TestClientCheck_OperationNamesAreUsableAndUnique(t *testing.T) {
	doc := load(t)
	if p := checkOperationNames(doc); len(p) > 0 {
		t.Errorf("%d problems:\n%s", len(p), strings.Join(p, "\n"))
	}
	t.Run("broken", func(t *testing.T) {
		bad := clone(t, doc)
		ops := operations(bad)
		ops[0].op["operationId"] = "fooBar"
		ops[1].op["operationId"] = "FooBar"
		ops[2].op["operationId"] = "has space"
		p := strings.Join(checkOperationNames(bad), "\n")
		if !strings.Contains(p, "collides") || !strings.Contains(p, "not a plain identifier") {
			t.Fatalf("a collision and a bad identifier were not both reported: %s", p)
		}
	})
}

func TestClientCheck_SchemaTypesAreUnderstood(t *testing.T) {
	doc := load(t)
	if p := checkSchemaTypes(doc); len(p) > 0 {
		t.Errorf("%d problems:\n%s", len(p), strings.Join(p, "\n"))
	}
	t.Run("broken", func(t *testing.T) {
		bad := clone(t, doc)
		bad["components"].(obj)["schemas"].(obj)["Broken"] = obj{"type": "object", "properties": obj{"x": obj{"type": "weird"}}}
		p := strings.Join(checkSchemaTypes(bad), "\n")
		if !strings.Contains(p, "components/schemas/Broken/properties/x") {
			t.Fatalf("an unknown type was not reported with its location: %q", p)
		}
	})
}

// ---- the generator ----

type gen struct {
	doc   obj
	other int // oneOf and anyOf that are not "this or null", mapped to any
}

func isPlain(t string) bool {
	return strings.HasPrefix(t, "[]") || strings.HasPrefix(t, "map[") || t == "any" || strings.HasPrefix(t, "*")
}

func (g *gen) goType(s any, loc string) (string, error) {
	m, ok := s.(obj)
	if !ok {
		return "", fmt.Errorf("%s: schema is not an object", loc)
	}
	if ref, ok := m["$ref"].(string); ok {
		const prefix = "#/components/schemas/"
		if !strings.HasPrefix(ref, prefix) || resolve(g.doc, ref) == nil {
			return "", fmt.Errorf("%s: reference %s does not resolve to a component schema", loc, ref)
		}
		return goName(strings.TrimPrefix(ref, prefix)), nil
	}
	for _, k := range []string{"oneOf", "anyOf"} {
		list, ok := m[k].([]any)
		if !ok {
			continue
		}
		var rest []any
		for _, v := range list {
			if vm, ok := v.(obj); ok && vm["type"] == "null" {
				continue
			}
			rest = append(rest, v)
		}
		if len(rest) == 1 && len(list) == 2 {
			inner, err := g.goType(rest[0], loc+"/"+k)
			if err != nil {
				return "", err
			}
			if isPlain(inner) {
				return inner, nil
			}
			return "*" + inner, nil
		}
		g.other++
		return "any", nil
	}
	if _, ok := m["allOf"]; ok {
		return "", fmt.Errorf("%s: allOf is only supported as a whole named schema", loc)
	}
	names, ok := typeNames(m)
	if !ok {
		return "", fmt.Errorf("%s: type is neither a string nor a list of strings", loc)
	}
	nullable, base := false, ""
	for _, n := range names {
		if n == "null" {
			nullable = true
			continue
		}
		if !knownTypes[n] {
			return "", fmt.Errorf("%s: type %q is not understood", loc, n)
		}
		if base != "" {
			return "", fmt.Errorf("%s: more than one non-null type", loc)
		}
		base = n
	}
	if base == "" && len(names) == 0 {
		if _, ok := m["properties"]; ok {
			base = "object"
		} else {
			return "any", nil
		}
	}
	var out string
	switch base {
	case "string":
		out = "string"
	case "integer":
		out = "int64"
	case "number":
		out = "float64"
	case "boolean":
		out = "bool"
	case "array":
		item, err := g.goType(m["items"], loc+"/items")
		if err != nil {
			return "", err
		}
		return "[]" + item, nil
	case "object":
		if props, ok := m["properties"].(obj); ok {
			body, err := g.fields(props, m, loc)
			if err != nil {
				return "", err
			}
			out = "struct {\n" + body + "}"
		} else if ap, ok := m["additionalProperties"].(obj); ok {
			v, err := g.goType(ap, loc+"/additionalProperties")
			if err != nil {
				return "", err
			}
			return "map[string]" + v, nil
		} else {
			return "map[string]any", nil
		}
	default:
		return "any", nil
	}
	if nullable && !isPlain(out) {
		out = "*" + out
	}
	return out, nil
}

func (g *gen) fields(props obj, schema obj, loc string) (string, error) {
	names := make([]string, 0, len(props))
	for n := range props {
		names = append(names, n)
	}
	sort.Strings(names)
	used := map[string]string{}
	var b strings.Builder
	for _, n := range names {
		typ, err := g.goType(props[n], loc+"/properties/"+n)
		if err != nil {
			return "", err
		}
		fn := goName(n)
		if fn == "" || !unicode.IsLetter(rune(fn[0])) {
			fn = "F" + fn
		}
		if prev, ok := used[fn]; ok {
			return "", fmt.Errorf("%s: properties %q and %q both become the field %s", loc, prev, n, fn)
		}
		used[fn] = n
		fmt.Fprintf(&b, "\t%s %s `json:%q`\n", fn, typ, n)
	}
	return b.String(), nil
}

// namedSchema renders one component schema as a Go type declaration (allOf is merged into one struct).
func (g *gen) namedSchema(name string, s obj) (string, error) {
	loc := "components/schemas/" + name
	if list, ok := s["allOf"].([]any); ok {
		merged := obj{}
		for i, part := range list {
			pm, _ := part.(obj)
			if ref, ok := pm["$ref"].(string); ok {
				pm, _ = resolve(g.doc, ref).(obj)
			}
			if pm == nil {
				return "", fmt.Errorf("%s/allOf/%d: does not resolve", loc, i)
			}
			if props, ok := pm["properties"].(obj); ok {
				for k, v := range props {
					merged[k] = v
				}
			}
		}
		body, err := g.fields(merged, s, loc)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("type %s struct {\n%s}\n", goName(name), body), nil
	}
	typ, err := g.goType(s, loc)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("type %s %s\n", goName(name), typ), nil
}

// generateClient returns Go source with one type per component schema and one method per operation.
func generateClient(doc obj) (src string, ops, typeCount int, err error) {
	g := &gen{doc: doc}
	var b strings.Builder
	b.WriteString("package client\n\nimport \"context\"\n\ntype Client struct{}\n\n")
	schemas, _ := get(doc, "components", "schemas").(obj)
	names := make([]string, 0, len(schemas))
	for n := range schemas {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		decl, err := g.namedSchema(n, schemas[n].(obj))
		if err != nil {
			return "", 0, 0, err
		}
		b.WriteString(decl)
		typeCount++
	}
	for _, o := range operations(doc) {
		loc := o.method + " " + o.path
		id, _ := o.op["operationId"].(string)
		args := []string{"ctx context.Context"}
		seen := map[string]bool{"ctx": true}
		argName := func(prefix, name string) string {
			a := prefix + goName(name)
			for seen[a] {
				a += "X"
			}
			seen[a] = true
			return a
		}
		for _, p := range params(doc, o) {
			name, _ := p["name"].(string)
			in, _ := p["in"].(string)
			switch in {
			case "path", "query", "header":
				args = append(args, argName(string(in[0]), name)+" string")
			default:
				return "", 0, 0, fmt.Errorf("%s: parameter %q is in %q", loc, name, in)
			}
		}
		if body := get(o.op, "requestBody", "content", "application/json", "schema"); body != nil {
			typ, err := g.goType(body, loc+" requestBody")
			if err != nil {
				return "", 0, 0, err
			}
			args = append(args, "body "+typ)
		}
		ret := "error"
		codes := make([]string, 0)
		rs, _ := o.op["responses"].(obj)
		for code := range rs {
			if strings.HasPrefix(code, "2") {
				codes = append(codes, code)
			}
		}
		sort.Strings(codes)
		body := "\treturn nil\n"
		for _, code := range codes {
			if s := get(rs[code], "content", "application/json", "schema"); s != nil {
				typ, err := g.goType(s, loc+" response "+code)
				if err != nil {
					return "", 0, 0, err
				}
				if !isPlain(typ) {
					typ = "*" + typ
				}
				ret = "(" + typ + ", error)"
				body = "\treturn nil, nil\n"
				break
			}
		}
		fmt.Fprintf(&b, "func (c *Client) %s(%s) %s {\n%s}\n", goName(id), strings.Join(args, ", "), ret, body)
		ops++
	}
	return b.String(), ops, typeCount, nil
}

func typeCheck(src string) error {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "client.go", src, parser.AllErrors)
	if err != nil {
		return err
	}
	var first error
	conf := types.Config{Importer: importer.ForCompiler(fset, "source", nil), Error: func(e error) {
		if first == nil {
			first = e
		}
	}}
	_, _ = conf.Check("client", fset, []*ast.File{f}, nil)
	return first
}

func TestClientCheck_GeneratedClientCompiles(t *testing.T) {
	doc := load(t)
	src, ops, typeCount, err := generateClient(doc)
	if err != nil {
		t.Fatal(err)
	}
	formatted, err := format.Source([]byte(src))
	if err != nil {
		t.Fatalf("the generated source does not parse: %v", err)
	}
	if err := typeCheck(string(formatted)); err != nil {
		t.Fatalf("the generated source does not type-check: %v", err)
	}
	if want := len(operations(doc)); ops != want {
		t.Errorf("%d methods generated for %d operations", ops, want)
	}
	if want := len(get(doc, "components", "schemas").(obj)); typeCount != want {
		t.Errorf("%d types generated for %d component schemas", typeCount, want)
	}
	t.Logf("generated %d bytes: %d types, %d methods", len(formatted), typeCount, ops)
}

func TestClientCheck_GeneratorFailsLoudlyOnAnUnknownTypeAndABrokenReference(t *testing.T) {
	doc := load(t)
	bad := clone(t, doc)
	bad["components"].(obj)["schemas"].(obj)["Broken"] = obj{"type": "object", "properties": obj{"x": obj{"type": "weird"}}}
	if _, _, _, err := generateClient(bad); err == nil || !strings.Contains(err.Error(), "components/schemas/Broken/properties/x") {
		t.Errorf("an unknown type: %v", err)
	}
	bad = clone(t, doc)
	bad["components"].(obj)["schemas"].(obj)["Broken"] = obj{"type": "object", "properties": obj{"x": obj{"$ref": "#/components/schemas/Missing"}}}
	if _, _, _, err := generateClient(bad); err == nil || !strings.Contains(err.Error(), "Missing") {
		t.Errorf("a broken reference: %v", err)
	}
}

func TestClientCheck_TypeCheckCatchesBrokenSource(t *testing.T) {
	if err := typeCheck("package client\n\nfunc F() Undefined { return nil }\n"); err == nil {
		t.Fatal("source that uses an undefined type passed the check")
	}
}
