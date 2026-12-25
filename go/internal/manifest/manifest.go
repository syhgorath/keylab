package manifest

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

const maxBytes = 256 * 1024

var (
	effectsList  = []string{"installs-package", "changes-config", "destructive"}
	confirmsList = []string{"none", "yes-no", "type-server-name"}
	runnersList  = []string{"ansible", "script"}
	menuCats     = []string{"hardening", "kurulum", "paketler"}
	statusesList = []string{"supported", "planned"}
	varScalars   = []string{"string", "bool", "int", "path", "cidr", "enum"}
)

// Not: Go'da `$` yalnızca metnin sonuna eşleşir; Python `re.match` sondaki "\n"den önce de eşleşirdi.
// Go bu yüzden sondaki satır sonunu REDDEDER (Python'dan katı; güvenlik açısından istenen).
var (
	reItem      = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)
	reID        = regexp.MustCompile(`^[a-z][a-z0-9-]{0,63}$`)
	reVersion   = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
	reName      = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
	rePlatform  = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,29}$`)
	reProfile   = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
	reGroup     = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,63}$`)
	reCmdBad    = regexp.MustCompile("[;&|`$<>(){}\\\\\"'\\n\\r\\t\\x00]")
	reTextBad   = regexp.MustCompile(`[\x00-\x08\x0b-\x1f\x7f]`)
	rePyRange   = regexp.MustCompile(`^>=[0-9]+\.[0-9]+(,<[0-9]+\.[0-9]+)?$`)
	reScript    = regexp.MustCompile(`^scripts/[A-Za-z0-9][A-Za-z0-9._-]{0,63}\.sh$`)
	reScriptArg = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._=:/+,-]{0,63}$|^--?[A-Za-z0-9][A-Za-z0-9._=:/+,-]{0,63}$`)
	reOutKey    = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)
	reFindings  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,59}\.tsv$`)
	reValue     = regexp.MustCompile(`^(<[a-z0-9_ -]{1,40}>|[A-Za-z0-9_./:@=,+-]{1,200})$`)
	reListType  = regexp.MustCompile(`^list\[([a-z]+)\]$`)
)

const varDescMax = 2000

// --- Python tür denetimi karşılıkları ---

func asStr(v any) (string, bool) { s, ok := v.(string); return s, ok }
func asInt(v any) (int64, bool)  { n, ok := v.(int64); return n, ok }
func asList(v any) ([]any, bool) { l, ok := v.([]any); return l, ok }
func asObj(v any) (*obj, bool)   { o, ok := v.(*obj); return o, ok }
func isStr(v any) bool           { _, ok := v.(string); return ok }
func isInt(v any) bool           { _, ok := v.(int64); return ok }
func isBoolV(v any) bool         { _, ok := v.(bool); return ok }
func isListV(v any) bool         { _, ok := v.([]any); return ok }
func pyLen(s string) int         { return utf8.RuneCountInString(s) }
func inStrs(v any, set []string) bool {
	s, ok := v.(string)
	if !ok {
		return false
	}
	for _, x := range set {
		if x == s {
			return true
		}
	}
	return false
}
func idx(set []string, s string) int {
	for i, x := range set {
		if x == s {
			return i
		}
	}
	return -1
}

// truthy, Python'un bool(x) karşılığıdır.
func truthy(v any) bool {
	switch t := v.(type) {
	case nil:
		return false
	case bool:
		return t
	case string:
		return t != ""
	case int64:
		return t != 0
	case float64:
		return t != 0
	case []any:
		return len(t) > 0
	case *obj:
		return t.len() > 0
	}
	return true
}

// pyStr, "%s" % x karşılığıdır (yalnızca ileti metinleri için).
func pyStr(v any) string {
	switch t := v.(type) {
	case nil:
		return "None"
	case string:
		return t
	case bool:
		if t {
			return "True"
		}
		return "False"
	case int64:
		return strconv.FormatInt(t, 10)
	case float64:
		return strconv.FormatFloat(t, 'g', -1, 64)
	case []any:
		parts := make([]string, len(t))
		for i, e := range t {
			parts[i] = pyRepV(e)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case *obj:
		parts := make([]string, 0, len(t.keys))
		for _, k := range t.keys {
			parts = append(parts, pyRepr(k)+": "+pyRepV(t.m[k]))
		}
		return "{" + strings.Join(parts, ", ") + "}"
	}
	return fmt.Sprint(v)
}

// pyRepV, bir değerin Python repr() karşılığıdır (kapsayıcı içindeki metinler tırnaklı yazılır).
func pyRepV(v any) string {
	if s, ok := v.(string); ok {
		return pyRepr(s)
	}
	return pyStr(v)
}

// pyRepr, str için "%r" karşılığıdır (yeterince yakın).
func pyRepr(s string) string {
	q := "'"
	if strings.Contains(s, "'") && !strings.Contains(s, `"`) {
		q = `"`
	}
	r := strings.NewReplacer(`\`, `\\`, "\n", `\n`, "\r", `\r`, "\t", `\t`)
	out := r.Replace(s)
	if q == "'" {
		out = strings.ReplaceAll(out, "'", `\'`)
	}
	return q + out + q
}

// --- doğrulayıcı ---

type validator struct{ errs []string }

func (v *validator) err(format string, a ...any) { v.errs = append(v.errs, fmt.Sprintf(format, a...)) }

func (v *validator) textOK(x any, what string, maxlen int) bool {
	s, ok := x.(string)
	if !ok || s == "" || pyLen(s) > maxlen || reTextBad.MatchString(s) {
		v.err("%s geçersiz metin", what)
		return false
	}
	return true
}

func varTypeOK(t any) bool {
	s, ok := t.(string)
	if !ok {
		return false
	}
	if inStrs(s, varScalars) {
		return true
	}
	m := reListType.FindStringSubmatch(s)
	return m != nil && inStrs(m[1], varScalars) && m[1] != "enum"
}

type varSpec struct {
	typ string
	v   *obj
}

// Result, geçerli bildirimin düz satır çıktısıdır (Python betiğinin stdout'u).
type Result struct{ Lines []string }

// ValidateFile, component.json dosyasını okuyup doğrular. wantID/wantVer boş değilse paketle eşleşmesi aranır.
// Dönüş: satırlar, hata iletileri (sırasıyla), çıkış kodu (0 geçerli, 1 geçersiz).
func ValidateFile(path, wantID, wantVer string) (lines, errs []string, code int) {
	f, err := os.Open(path)
	if err != nil {
		return nil, []string{"bildirim okunamadı"}, 1
	}
	defer f.Close()
	buf := make([]byte, maxBytes+1)
	n := 0
	for n < len(buf) {
		m, rerr := f.Read(buf[n:])
		n += m
		if rerr != nil {
			break
		}
	}
	if n > maxBytes {
		return nil, []string{"bildirim çok büyük"}, 1
	}
	return Validate(buf[:n], wantID, wantVer)
}

// --- küçük yardımcılar ---

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func valText(v any) string {
	if b, ok := v.(bool); ok {
		if b {
			return "true"
		}
		return "false"
	}
	return pyStr(v)
}

func scalarStrOK(v any) bool {
	s, ok := asStr(v)
	return ok && s != "" && pyLen(s) <= 200 && !reTextBad.MatchString(s)
}

func listHas(l []any, x any) bool {
	for _, y := range l {
		if y == x {
			return true
		}
	}
	return false
}

func uniqStr(l []any) map[string]bool {
	m := map[string]bool{}
	for _, x := range l {
		m[pyStr(x)] = true
	}
	return m
}

// platformListOK: 1-10 öğe, hepsi geçerli kimlik; unique true ise benzersiz de olmalı.
func platformListOK(x any, unique bool) bool {
	l, ok := asList(x)
	if !ok || len(l) == 0 || len(l) > 10 {
		return false
	}
	seen := map[string]bool{}
	for _, e := range l {
		s, ok := asStr(e)
		if !ok || !rePlatform.MatchString(s) {
			return false
		}
		seen[s] = true
	}
	if unique && len(seen) != len(l) {
		return false
	}
	return true
}

func hasCycle(graph map[string][]string, order []string) bool {
	state := map[string]int{}
	var visit func(n string) bool
	visit = func(n string) bool {
		state[n] = 1
		for _, m := range graph[n] {
			if state[m] == 1 || (state[m] == 0 && visit(m)) {
				return true
			}
		}
		state[n] = 2
		return false
	}
	for _, n := range order {
		if state[n] == 0 && visit(n) {
			return true
		}
	}
	return false
}
