package device

import (
	"strings"
	"testing"
)

const exitFixture = `ACTIVITY MANAGER PROCESS EXIT INFO (dumpsys activity exit-info)
Last Timestamp of Persistence Into Persistent Storage: 2026-10-20 01:00:00.000
  package: org.example.game
    Historical Process Exit for uid=10123
      ApplicationExitInfo #0:
        timestamp=2026-10-20 01:02:03.123
        pid=123
        realUid=10123
        packageUid=10123
        user=0
        process=org.example.game:worker
        reason=3 (LOW_MEMORY)
        status=0
    Historical Process Exit for uid=1010123
      ApplicationExitInfo #0:
        timestamp=2026-10-20 01:02:03.123
        pid=123
        packageUid=1010123
        user=10
        process=org.example.game
        reason=4 (APP CRASH(EXCEPTION))
`

func TestExitIdentityAndUnknown(t *testing.T) {
	for _, user := range []int{0, 10} {
		got, e := ParseExits(exitFixture, "org.example.game", user)
		if e != nil || len(got) != 1 || got[0].UID/100000 != user {
			t.Fatal(got, e)
		}
	}
	for _, text := range []string{"Unknown command: exit-info", strings.Replace(exitFixture, "pid=123", "pid=unknown", 1), strings.Replace(exitFixture, "user=0", "user=10", 1), strings.Replace(exitFixture, "reason=3 (LOW_MEMORY)", "reason=3 (LOW_MEMORY)\nreason=4 (CRASH)", 1)} {
		if _, e := ParseExits(text, "org.example.game", 0); e == nil {
			t.Fatal("accepted invalid output", text)
		}
	}
	got, e := ParseExits(exitFixture, "other.package", 0)
	if e != nil || len(got) != 0 {
		t.Fatal(got, e)
	}
}
