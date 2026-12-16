package composition

import (
	"testing"
)

// check emits log lines around a pretty-printed JSON report — the parser
// must extract exactly the object, not the surrounding noise.
func TestParseCheckJSON(t *testing.T) {
	out := `[hyperframes] check: starting Chrome
[hyperframes] check: samples 3/9
{
  "ok": true,
  "strict": false,
  "lint": {"ok": true, "errorCount": 0, "warningCount": 0, "infoCount": 0, "findings": [], "filesScanned": 10},
  "runtime": {
    "ok": true,
    "errorCount": 0,
    "warningCount": 2,
    "infoCount": 0,
    "findings": [
      {"code": "console_warning", "severity": "warning", "message": "GSAP target #lc-title not found", "sourceFile": "index.html", "time": 0},
      {"code": "console_warning", "severity": "warning", "message": "GSAP target #lc-item-0 not found", "sourceFile": "index.html", "time": 4.2}
    ]
  },
  "layout": {"ok": true, "errorCount": 0, "warningCount": 1, "infoCount": 0, "findings": [{"code": "safe_zone", "severity": "warning", "message": "text outside safe zone", "sourceFile": "index.html", "time": 1.0}]},
  "motion": {"ok": true, "errorCount": 0, "warningCount": 0, "infoCount": 0, "findings": []},
  "contrast": {"ok": true, "errorCount": 0, "warningCount": 0, "infoCount": 0, "findings": []},
  "craft": {"ok": true, "errorCount": 0, "warningCount": 0, "infoCount": 0, "findings": []},
  "audio": {"ok": true, "errorCount": 0, "warningCount": 0, "infoCount": 0, "findings": []}
}
[hyperframes] check: done
`
	r, err := parseCheckJSON([]byte(out))
	if err != nil {
		t.Fatal(err)
	}
	if !r.OK || r.errors() != 0 || r.warnings() != 3 {
		t.Fatalf("bad report: ok=%v errors=%d warnings=%d", r.OK, r.errors(), r.warnings())
	}
	fs := r.topFindings(10)
	if len(fs) != 3 {
		t.Fatalf("topFindings=%d want 3", len(fs))
	}
	if fs[0].Message != "GSAP target #lc-title not found" {
		t.Fatalf("first finding = %q", fs[0].Message)
	}
}

func TestParseCheckJSONNoReport(t *testing.T) {
	if _, err := parseCheckJSON([]byte("all logs, no json")); err == nil {
		t.Fatal("expected error for missing JSON")
	}
	if _, err := parseCheckJSON([]byte("{\n  \"ok\": true")); err == nil {
		t.Fatal("expected error for unterminated JSON")
	}
	if _, err := parseCheckJSON([]byte("noise {\n  \"ok\": \"notabool\"\n}")); err == nil {
		t.Fatal("expected error for type-mismatched JSON")
	}
}
