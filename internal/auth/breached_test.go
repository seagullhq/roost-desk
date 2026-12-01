package auth

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPwnedChecker(t *testing.T) {
	// SHA-1 of "password" is 5BAA6 1E4C9B93F3F0682250B6CF8331B7EE68FD8
	var asked string
	answer := "0000000000000000000000000000000000A:3\r\n1E4C9B93F3F0682250B6CF8331B7EE68FD8:42\r\n"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = r.URL.Path
		io.WriteString(w, answer)
	}))
	defer server.Close()
	check := PwnedChecker(server.URL + "/range/")

	found, err := check(context.Background(), "password")
	if err != nil || !found || asked != "/range/5BAA6" {
		t.Fatal(found, err, asked)
	}
	answer = "1E4C9B93F3F0682250B6CF8331B7EE68FD8:0\r\n" // padding
	if found, err = check(context.Background(), "password"); err != nil || found {
		t.Fatal("padding counted", found, err)
	}
	server.Close()
	if _, err = check(context.Background(), "password"); err == nil {
		t.Fatal("unreachable service must report an error")
	}
}
