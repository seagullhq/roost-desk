package logs

import (
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestJournalArgs(t *testing.T) {
	args, err := journalArgs(url.Values{"unit": {"ssh.service"}, "priority": {"3"}, "lines": {"50"}})
	want := []string{"--no-pager", "--quiet", "--output=json", "--lines=50", "--priority=3", "--unit=ssh.service"}
	if err != nil || !slices.Equal(args, want) {
		t.Fatal(args, err)
	}
	for _, q := range []url.Values{
		{"unit": {"--file=/etc/shadow"}}, {"unit": {"a b"}}, {"unit": {"*"}},
		{"priority": {"8"}}, {"priority": {"err"}}, {"lines": {"0"}}, {"lines": {"100000"}},
	} {
		if args, err := journalArgs(q); err == nil {
			t.Errorf("%v accepted: %v", q, args)
		}
	}
}

func TestParseJournal(t *testing.T) {
	got, err := parseJournal(strings.NewReader(`{"__REALTIME_TIMESTAMP":"1700000000000000","PRIORITY":"3","_SYSTEMD_UNIT":"ssh.service","MESSAGE":"failed"}
{"SYSLOG_IDENTIFIER":"kernel","MESSAGE":[104,105]}
{"MESSAGE":null}
`))
	if err != nil || len(got) != 3 {
		t.Fatal(got, err)
	}
	if got[0] != (logEntry{Time: time.UnixMicro(1700000000000000), Unit: "ssh.service", Priority: 3, Message: "failed"}) {
		t.Fatalf("%+v", got[0])
	}
	if got[1].Unit != "kernel" || got[1].Message != "hi" || got[1].Priority != 6 || got[2].Message != "(message not shown)" {
		t.Fatalf("%+v %+v", got[1], got[2])
	}
}
