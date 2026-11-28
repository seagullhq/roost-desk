package main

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

func TestHistory(t *testing.T) {
	var h history
	for i := range maxSamples + 5 {
		h.add(time.Unix(int64(i), 0), serverStats{CPU: 1, RAM: usage{Used: 1, Total: 4}})
	}
	s := h.all()
	if len(s) != maxSamples || s[0].Time.Unix() != 5 || s[0].RAM != 25 {
		t.Fatal(len(s), s[0])
	}
	if l, err := parseLoad("0.5 1.0 1.5 1/200 1234\n"); err != nil || l != [3]float64{0.5, 1, 1.5} {
		t.Fatal(l, err)
	}
	if u, err := parseUptime("123.45 456.7\n"); err != nil || u != 123.45 {
		t.Fatal(u, err)
	}
}
