package external

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func logline(at string, logger int, body string) string {
	return fmt.Sprintf("%s %d 777 I ActivityTaskManager: %s", at, logger, body)
}

const intent = "START u10 {act=android.intent.action.VIEW dat=https://example.com/... cmp=org.browser/.Main} from uid 10123"

func TestActivityRequestUsesPayloadCallerAndLoggerPID(t *testing.T) {
	v, ok := Parse(logline("1700000000.125", 432, intent))
	if !ok || v.LoggerPID != 432 || v.SourceUID != 10123 || v.TargetUser != 10 || v.TargetPackage != "org.browser" || v.URI != "https://example.com/..." || !v.Truncated || v.Status != "request_unconfirmed" {
		t.Fatalf("parse: %+v %v", v, ok)
	}
	if !v.At.Equal(time.Unix(1700000000, 125000000)) {
		t.Fatal(v.At)
	}
	for _, bad := range []string{strings.Replace(intent, "cmp=org.browser/.Main", "cmp=bad/.Main", 1), intent + " from uid 1", strings.Replace(intent, "dat=https://example.com/...", "dat=noscheme", 1), strings.Replace(intent, "cmp=org.browser/.Main", "pkg=org.other cmp=org.browser/.Main", 1), strings.Replace(intent, "act=android.intent.action.VIEW", "act=", 1)} {
		if _, ok := Parse(logline("1700000000.125", 432, bad)); ok {
			t.Fatalf("accepted %s", bad)
		}
	}
	if v, ok := Parse(logline("1700000000.125", 432, "START u0 {cmp=android/com.android.internal.ResolverActivity} from uid 10123")); !ok || v.TargetPackage != "android" {
		t.Fatalf("platform resolver: %+v %v", v, ok)
	}
	if MaskURI("https://example.com/private?token=SECRET") == "https://example.com/private?token=SECRET" || strings.Contains(MaskURI("custom:SECRET"), "SECRET") {
		t.Fatal("URI leaked")
	}
}
func TestCursorBaselineMultiplicityGapAndRollback(t *testing.T) {
	a := logline("1700000000.125", 432, intent)
	b := logline("1700000001.125", 432, intent)
	var c Cursor
	if e := c.Baseline(a); e != nil {
		t.Fatal(e)
	}
	items, gap, e := c.Read(a + "\n" + a + "\n" + b)
	if e != nil || gap || len(items) != 2 {
		t.Fatalf("new duplicates: %d %v %v", len(items), gap, e)
	}
	if items[0].Fingerprint == items[1].Fingerprint {
		t.Fatal("distinct records collapsed")
	}
	items, _, e = c.Read(a + "\n" + a + "\n" + b)
	if e != nil || len(items) != 0 {
		t.Fatal("reread duplicated")
	}
	_, gap, e = c.Read(logline("1700000010.1", 432, intent))
	if e != nil || !gap {
		t.Fatal("missing gap")
	}
	if _, _, e = c.Read(a); e == nil {
		t.Fatal("clock rollback accepted")
	}
	if _, _, e = c.Read(strings.Repeat("x", (512<<10)+1)); e == nil {
		t.Fatal("oversize accepted")
	}
}
