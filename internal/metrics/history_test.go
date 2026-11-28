package metrics

import (
	"testing"
	"time"
)

func TestHistory(t *testing.T) {
	var h History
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
