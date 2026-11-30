package services

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"net/mail"
	"net/netip"
	"net/smtp"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"roost-desk/internal/httpx"
)

// The panel only sends mail: with the Postfix of the server (signed by OpenDKIM),
// through an SMTP server, or with the API of Resend. Nothing is received.

const (
	dkimSelector = "roost"
	milter       = "inet:127.0.0.1:8891"
)

var relayUser = regexp.MustCompile(`^[^\s:]{1,200}$`)

type mailSettings struct {
	Provider string `json:"provider"` // postfix, smtp or resend; empty: postfix
	Domain   string `json:"domain"`   // of the sender
	From     string `json:"from"`     // address of the panel
	Hostname string `json:"hostname"` // name of the server in SMTP

	Mode     string `json:"mode"` // postfix: direct or relay
	Relay    string `json:"relay"`
	Port     int    `json:"port"`
	User     string `json:"user"`
	Password string `json:"password"` // or API key of Resend; never sent to the browser

	Services bool   `json:"services"` // containers can send
	AlertTo  string `json:"alertTo"`  // receives the failures; empty: none
}

// validAddress accepts a bare address, usable in commands and headers.
func validAddress(s string) bool {
	a, err := mail.ParseAddress(s)
	return err == nil && a.Address == s && !strings.HasPrefix(s, "-") && !strings.ContainsAny(s, " \t\r\n<>")
}

func (s mailSettings) normalize() (mailSettings, error) {
	switch s.Provider {
	case "", "postfix":
		s.Provider = "postfix"
	case "smtp", "resend":
		return s.normalizeExternal()
	default:
		return s, errors.New("choose Postfix, an SMTP server or Resend")
	}
	for _, v := range []*string{&s.Domain, &s.Hostname, &s.Relay} {
		*v = strings.ToLower(strings.TrimSpace(*v))
	}
	s.From, s.User, s.AlertTo = strings.TrimSpace(s.From), strings.TrimSpace(s.User), strings.TrimSpace(s.AlertTo)
	valid := func(name string) bool {
		return len(name) <= 253 && strings.Contains(name, ".") && domainName.MatchString(name)
	}
	if !valid(s.Domain) {
		return s, errors.New("enter the domain of the sender, as example.com")
	}
	if s.Hostname == "" {
		s.Hostname = s.Domain
	}
	if !valid(s.Hostname) {
		return s, errors.New("invalid server name")
	}
	if !validAddress(s.From) || !strings.HasSuffix(strings.ToLower(s.From), "@"+s.Domain) {
		return s, errors.New("the sender must be an address of the domain")
	}
	if s.AlertTo != "" && !validAddress(s.AlertTo) {
		return s, errors.New("invalid address for the alerts")
	}
	switch s.Mode {
	case "direct":
		s.Relay, s.Port, s.User, s.Password = "", 0, "", ""
	case "relay":
		if !valid(s.Relay) {
			return s, errors.New("invalid relay host")
		}
		if s.Port < 1 || s.Port > 65535 {
			return s, errors.New("relay port between 1 and 65535")
		}
		if !relayUser.MatchString(s.User) {
			return s, errors.New("relay user: required, without spaces or colons")
		}
		// one line of the password file: Postfix trims its ends
		if s.Password == "" || len(s.Password) > 500 || strings.TrimSpace(s.Password) != s.Password || strings.ContainsFunc(s.Password, unicode.IsControl) {
			return s, errors.New("relay password: required, without line breaks or spaces at its ends")
		}
	default:
		return s, errors.New("choose direct delivery or a relay")
	}
	return s, nil
}

// secret reports whether a password or key fits in one line, as typed.
func secret(s string) bool {
	return s != "" && len(s) <= 500 && strings.TrimSpace(s) == s && !strings.ContainsFunc(s, unicode.IsControl)
}

// normalizeExternal checks the settings of a provider outside the server; the fields
// of Postfix are dropped.
func (s mailSettings) normalizeExternal() (mailSettings, error) {
	out := mailSettings{Provider: s.Provider, From: strings.TrimSpace(s.From), AlertTo: strings.TrimSpace(s.AlertTo), Password: s.Password}
	if !validAddress(out.From) {
		return out, errors.New("enter a valid sender address")
	}
	out.Domain = strings.ToLower(out.From[strings.LastIndex(out.From, "@")+1:])
	if out.AlertTo != "" && !validAddress(out.AlertTo) {
		return out, errors.New("invalid address for the alerts")
	}
	if s.Provider == "resend" {
		if !secret(s.Password) {
			return out, errors.New("enter the API key of Resend")
		}
		return out, nil
	}
	out.Relay, out.Port, out.User = strings.ToLower(strings.TrimSpace(s.Relay)), s.Port, strings.TrimSpace(s.User)
	if len(out.Relay) > 253 || !domainName.MatchString(out.Relay) {
		return out, errors.New("invalid SMTP server")
	}
	if out.Port < 1 || out.Port > 65535 {
		return out, errors.New("port between 1 and 65535")
	}
	if out.User == "" || strings.ContainsFunc(out.User, unicode.IsControl) || !secret(out.Password) {
		return out, errors.New("user and password of the SMTP server are required")
	}
	return out, nil
}

// setting reads a text value; empty if never saved.
func (m *Manager) setting(name string) (value string, err error) {
	err = m.db.QueryRow(`SELECT value FROM settings WHERE name = ?`, name).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return value, err
}

func (m *Manager) saveSetting(name, value string) error {
	_, err := m.db.Exec(`INSERT INTO settings (name, value) VALUES (?, ?)
		ON CONFLICT (name) DO UPDATE SET value = excluded.value`, name, value)
	return err
}

// mailConfig returns the saved settings; false if mail was never configured.
func (m *Manager) mailConfig() (mailSettings, bool, error) {
	var s mailSettings
	value, err := m.setting("mail")
	if err != nil || value == "" {
		return s, false, err
	}
	err = json.Unmarshal([]byte(value), &s)
	if s.Provider == "" {
		s.Provider = "postfix"
	}
	return s, true, err
}

// dkimKey returns the key of a domain, creating it once. It is in the database, so
// backups keep it and the published DNS record stays valid.
func (m *Manager) dkimKey(domain string) (private []byte, record string, err error) {
	name := "dkim:" + domain
	value, err := m.setting(name)
	if err != nil {
		return nil, "", err
	}
	if value == "" {
		key, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			return nil, "", err
		}
		der, err := x509.MarshalPKCS8PrivateKey(key)
		if err != nil {
			return nil, "", err
		}
		value = string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
		if err := m.saveSetting(name, value); err != nil {
			return nil, "", err
		}
	}
	block, _ := pem.Decode([]byte(value))
	if block == nil {
		return nil, "", errors.New("invalid DKIM key")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, "", err
	}
	key, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, "", errors.New("invalid DKIM key")
	}
	public, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		return nil, "", err
	}
	return []byte(value), "v=DKIM1; k=rsa; p=" + base64.StdEncoding.EncodeToString(public), nil
}

// serviceNetwork returns the IPv4 subnet and gateway of the network of the services.
func (m *Manager) serviceNetwork(ctx context.Context, bin string) (subnet, gateway string, err error) {
	if err := m.ensureNetwork(ctx, io.Discard, bin); err != nil {
		return "", "", err
	}
	format := `{{range .IPAM.Config}}{{.Subnet}} {{.Gateway}};{{end}}`
	if bin == "podman" {
		format = `{{range .Subnets}}{{.Subnet}} {{.Gateway}};{{end}}`
	}
	var out logTail
	if err := m.engine.Run(ctx, &out, bin, "network", "inspect", "--format", format, network); err != nil {
		return "", "", fmt.Errorf("network of the services: %w", err)
	}
	for part := range strings.SplitSeq(string(out), ";") {
		f := strings.Fields(part)
		if len(f) != 2 {
			continue
		}
		prefix, err1 := netip.ParsePrefix(f[0])
		address, err2 := netip.ParseAddr(f[1])
		// never a wide range: it decides who can send
		if err1 == nil && err2 == nil && prefix.Addr().Is4() && prefix.Addr().IsPrivate() && prefix.Bits() >= 8 {
			return prefix.String(), address.String(), nil
		}
	}
	return "", "", errors.New("the network of the services has no private IPv4 subnet")
}

// writeFile writes a file of the mail software with its owner and rights.
func writeFile(path string, content []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path, content, mode); err != nil {
		return err
	}
	return os.Chmod(path, mode) // an existing file keeps its rights otherwise
}

// applyMail configures OpenDKIM and Postfix. A configuration Postfix rejects is
// rolled back.
func (m *Manager) applyMail(ctx context.Context, out io.Writer, s mailSettings) error {
	if m.engine.Run(ctx, io.Discard, "postconf", "-d", "mail_version") != nil {
		return errors.New("Postfix is not installed: install it from Server Settings")
	}
	networks, listen := "127.0.0.0/8 [::1]/128", "loopback-only"
	internal := "127.0.0.1,::1"
	if s.Services {
		bin := m.engine.Detect(ctx)
		if bin == "" {
			return errors.New("no container engine available for the services")
		}
		subnet, _, err := m.serviceNetwork(ctx, bin)
		if err != nil {
			return err
		}
		// every address, as the bridge may not exist yet at boot; others are refused below
		networks, listen, internal = networks+" "+subnet, "all", internal+","+subnet
	}

	private, _, err := m.dkimKey(s.Domain)
	if err != nil {
		return err
	}
	key := filepath.Join(m.etcDir, "opendkim", "keys", "roost-desk", s.Domain+".private")
	if err := writeFile(key, private, 0o600); err != nil {
		return err
	}
	if err := m.engine.Run(ctx, out, "chown", "opendkim:opendkim", key); err != nil {
		return fmt.Errorf("DKIM key: %w", err)
	}
	dkim := filepath.Join(m.etcDir, "opendkim.conf")
	old, err := readOptional(dkim)
	if err != nil {
		return err
	}
	// the file of the distribution is kept once
	if backup := dkim + ".roost-desk-backup"; old != nil && !fileExists(backup) {
		if err := os.WriteFile(backup, old, 0o644); err != nil {
			return err
		}
	}
	config := "# generated by roost-desk: changes are overwritten\nSyslog yes\nUMask 007\nMode s\nCanonicalization relaxed/simple\n" +
		"Domain " + s.Domain + "\nSelector " + dkimSelector + "\nKeyFile " + filepath.ToSlash(key) + "\nSocket inet:8891@127.0.0.1\n" +
		"UserID opendkim\nPidFile /run/opendkim/opendkim.pid\nInternalHosts " + internal + "\nExternalIgnoreList " + internal + "\n"
	if err := writeFile(dkim, []byte(config), 0o644); err != nil {
		return err
	}

	passwords := filepath.Join(m.etcDir, "postfix", "roost-desk-relay")
	main := filepath.Join(m.etcDir, "postfix", "main.cf")
	oldMain, err := readOptional(main)
	if err != nil {
		return err
	}
	oldPasswords, err := readOptional(passwords)
	if err != nil {
		return err
	}
	relay, credentials, auth, security, wrapper := "", "", "no", "may", "no"
	if s.Mode == "relay" {
		relay = "[" + s.Relay + "]:" + strconv.Itoa(s.Port)
		credentials = relay + " " + s.User + ":" + s.Password + "\n"
		// the password travels only encrypted
		auth, security = "yes", "encrypt"
		if s.Port == 465 {
			wrapper = "yes"
		}
	}
	// readable by root only
	if err := writeFile(passwords, []byte(credentials), 0o600); err != nil {
		return err
	}
	args := []string{"-e",
		"myhostname=" + s.Hostname, "myorigin=" + s.Domain, "mydestination=localhost",
		"inet_interfaces=" + listen, "mynetworks=" + networks,
		// only those networks: never an open relay
		"smtpd_client_restrictions=permit_mynetworks,reject",
		"smtpd_relay_restrictions=permit_mynetworks,reject",
		"smtpd_recipient_restrictions=permit_mynetworks,reject",
		"relayhost=" + relay, "smtp_sasl_auth_enable=" + auth,
		"smtp_sasl_password_maps=texthash:" + filepath.ToSlash(passwords), "smtp_sasl_security_options=noanonymous",
		"smtp_tls_security_level=" + security, "smtp_tls_wrappermode=" + wrapper,
		"smtp_tls_CAfile=/etc/ssl/certs/ca-certificates.crt",
		// mail waits in the queue rather than leaving unsigned
		"smtpd_milters=" + milter, "non_smtpd_milters=" + milter, "milter_default_action=tempfail",
	}
	err = m.engine.Run(ctx, out, "postconf", args...)
	if err == nil {
		err = m.engine.Run(ctx, out, "postfix", "check")
	}
	if err != nil {
		return errors.Join(fmt.Errorf("Postfix rejected the configuration: %w", err), restore(main, oldMain), restore(passwords, oldPasswords))
	}
	for _, unit := range []string{"opendkim", "postfix"} {
		if err := m.engine.Run(ctx, out, "systemctl", "enable", unit); err != nil {
			return fmt.Errorf("%s: %w", unit, err)
		}
		if err := m.engine.Run(ctx, out, "systemctl", "restart", unit); err != nil {
			return fmt.Errorf("%s restart: %w", unit, err)
		}
	}
	return nil
}

// closePostfix stops accepting the mail of the services once another provider is
// chosen.
func (m *Manager) closePostfix(ctx context.Context, out io.Writer, old mailSettings) error {
	if old.Provider != "postfix" || !old.Services {
		return nil
	}
	if err := m.engine.Run(ctx, out, "postconf", "-e", "inet_interfaces=loopback-only", "mynetworks=127.0.0.0/8 [::1]/128"); err != nil {
		return fmt.Errorf("close Postfix to the services: %w", err)
	}
	return m.engine.Run(ctx, out, "systemctl", "restart", "postfix")
}

// sendLocal hands a message to the Postfix of the server.
func sendLocal(ctx context.Context, from, to string, message []byte) error {
	conn, err := (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, "tcp", "127.0.0.1:25")
	if err != nil {
		return err
	}
	conn.SetDeadline(time.Now().Add(30 * time.Second))
	c, err := smtp.NewClient(conn, "localhost")
	if err != nil {
		conn.Close()
		return err
	}
	defer c.Close()
	// no STARTTLS: the connection doesn't leave the server, and its certificate is self-signed
	return transfer(c, from, to, message)
}

// sendSMTP delivers through an external server, only over an encrypted connection.
func sendSMTP(ctx context.Context, s mailSettings, to string, message []byte) error {
	address := net.JoinHostPort(s.Relay, strconv.Itoa(s.Port))
	conn, err := (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, "tcp", address)
	if err != nil {
		return err
	}
	conn.SetDeadline(time.Now().Add(30 * time.Second))
	secure := &tls.Config{ServerName: s.Relay, MinVersion: tls.VersionTLS12}
	if s.Port == 465 { // TLS from the start
		conn = tls.Client(conn, secure)
	}
	c, err := smtp.NewClient(conn, s.Relay)
	if err != nil {
		conn.Close()
		return err
	}
	defer c.Close()
	if s.Port != 465 {
		if ok, _ := c.Extension("STARTTLS"); !ok {
			return errors.New("the server offers no encryption: use port 587 or 465")
		}
		if err := c.StartTLS(secure); err != nil {
			return err
		}
	}
	if err := c.Auth(smtp.PlainAuth("", s.User, s.Password, s.Relay)); err != nil {
		return fmt.Errorf("login: %w", err)
	}
	return transfer(c, s.From, to, message)
}

// transfer sends one message on an open connection.
func transfer(c *smtp.Client, from, to string, message []byte) error {
	if err := c.Mail(from); err != nil {
		return err
	}
	if err := c.Rcpt(to); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(message); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}

// sendResend uses the HTTPS API, also where the provider blocks the SMTP ports.
func (m *Manager) sendResend(ctx context.Context, s mailSettings, to, subject, text string) error {
	body, err := json.Marshal(map[string]any{"from": "roost-desk <" + s.From + ">", "to": []string{to}, "subject": subject, "text": text})
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.resendURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+s.Password)
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		reason, _ := io.ReadAll(io.LimitReader(res.Body, 500))
		return fmt.Errorf("Resend refused the message: %s %s", res.Status, strings.ToValidUTF8(string(reason), ""))
	}
	return nil
}

// deliver sends a text with the chosen provider.
func (m *Manager) deliver(ctx context.Context, s mailSettings, to, subject, text string) error {
	subject = strings.Join(strings.Fields(subject), " ") // one line
	switch s.Provider {
	case "resend":
		return m.sendResend(ctx, s, to, subject, text)
	case "smtp":
		return sendSMTP(ctx, s, to, message(s, to, subject, text, time.Now()))
	}
	return m.sendMail(ctx, s.From, to, message(s, to, subject, text, time.Now()))
}

func message(s mailSettings, to, subject, text string, now time.Time) []byte {
	subject = strings.Join(strings.Fields(subject), " ") // one line
	return []byte("From: roost-desk <" + s.From + ">\r\nTo: <" + to + ">\r\nSubject: " + mime.QEncoding.Encode("utf-8", subject) +
		"\r\nDate: " + now.Format(time.RFC1123Z) + "\r\nMessage-ID: <" + rand.Text() + "@" + s.Domain + ">" +
		"\r\nAuto-Submitted: auto-generated\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n" +
		strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\n", "\r\n") + "\r\n")
}

// alert sends a failure by mail, in the background, if an address is set.
func (m *Manager) alert(title, detail string) {
	s, ok, err := m.mailConfig()
	if err != nil || !ok || s.AlertTo == "" {
		if err != nil {
			log.Println("mail:", err)
		}
		return
	}
	m.jobs.Add(1)
	go func() {
		defer m.jobs.Done()
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		// only logged: a notification of this failure would send mail again
		if err := m.deliver(ctx, s, s.AlertTo, "roost-desk: "+title, title+"\n\n"+detail); err != nil {
			log.Println("mail: alert:", err)
		}
	}()
}

type dnsRecord struct {
	Name  string `json:"name"`
	Type  string `json:"type"`
	Value string `json:"value"`
	Note  string `json:"note"`
}

func (m *Manager) records(s mailSettings) ([]dnsRecord, error) {
	_, dkim, err := m.dkimKey(s.Domain)
	if err != nil {
		return nil, err
	}
	spf := dnsRecord{s.Domain, "TXT", "v=spf1 ip4:SERVER_IP -all", "Replace SERVER_IP with the public address of the server."}
	if s.Mode == "relay" {
		spf.Value, spf.Note = "Given by the relay provider", "Keep a single SPF record for the domain."
	}
	return []dnsRecord{
		spf,
		{dkimSelector + "._domainkey." + s.Domain, "TXT", dkim, "Signature of the messages. Long values can be split by your DNS provider."},
		{"_dmarc." + s.Domain, "TXT", "v=DMARC1; p=none; rua=mailto:postmaster@" + s.Domain, "Keep an existing record. The reports go to that address: change it to one you read."},
	}, nil
}

func (m *Manager) mailRoutes(mux *http.ServeMux, a httpx.Guard) {
	mux.HandleFunc("GET /api/mail", a.RequireAdmin(m.serveMail))
	mux.HandleFunc("PUT /api/mail", a.RequireAdmin(m.serveSaveMail))
	mux.HandleFunc("POST /api/mail/test", a.RequireAdmin(m.serveTestMail))
	mux.HandleFunc("POST /api/mail/check", a.RequireAdmin(m.serveCheckMail))
}

func (m *Manager) serveMail(w http.ResponseWriter, r *http.Request) {
	s, configured, err := m.mailConfig()
	if err != nil {
		internalError(w, err)
		return
	}
	out := struct {
		Installed   bool          `json:"installed"`
		Configured  bool          `json:"configured"`
		Settings    *mailSettings `json:"settings"`
		HasPassword bool          `json:"hasPassword"`
		Records     []dnsRecord   `json:"records"`
		ServiceHost string        `json:"serviceHost"` // SMTP server for the containers
		Queue       string        `json:"queue"`
	}{Configured: configured, Records: []dnsRecord{}}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	out.Installed = m.engine.Supported && m.engine.Run(ctx, io.Discard, "postconf", "-d", "mail_version") == nil
	if configured {
		out.HasPassword, s.Password = s.Password != "", ""
		out.Settings = &s
	}
	// records, gateway and queue belong to Postfix
	if configured && s.Provider == "postfix" {
		if out.Records, err = m.records(s); err != nil {
			internalError(w, err)
			return
		}
		if bin := m.engine.Detect(ctx); s.Services && bin != "" {
			if _, gateway, err := m.serviceNetwork(ctx, bin); err == nil {
				out.ServiceHost = gateway
			}
		}
		if out.Installed {
			var queue logTail
			if m.engine.Run(ctx, &queue, "postqueue", "-p") == nil {
				out.Queue = strings.ToValidUTF8(string(queue), "")
			}
		}
	}
	httpx.WriteJSON(w, out)
}

func (m *Manager) serveSaveMail(w http.ResponseWriter, r *http.Request) {
	var body mailSettings
	if !httpx.ReadJSON(w, r, &body) {
		return
	}
	// one change of the configuration at a time
	m.mailMu.Lock()
	defer m.mailMu.Unlock()
	old, _, err := m.mailConfig()
	if err != nil {
		internalError(w, err)
		return
	}
	// an empty password keeps the saved one, only for the same account
	if body.Provider == "" {
		body.Provider = "postfix"
	}
	if body.Password == "" && body.Provider == old.Provider && strings.EqualFold(strings.TrimSpace(body.Relay), old.Relay) && body.Port == old.Port && strings.TrimSpace(body.User) == old.User {
		body.Password = old.Password
	}
	s, err := body.normalize()
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), time.Minute)
	defer cancel()
	var out logTail
	apply := m.applyMail
	if s.Provider != "postfix" {
		apply = func(ctx context.Context, out io.Writer, _ mailSettings) error { return m.closePostfix(ctx, out, old) }
	}
	if err := apply(ctx, &out, s); err != nil {
		log.Println("mail:", err, string(out))
		http.Error(w, strings.TrimSpace(err.Error()+" "+string(out)), http.StatusConflict)
		return
	}
	encoded, err := json.Marshal(s)
	if err == nil {
		err = m.saveSetting("mail", string(encoded))
	}
	if err != nil {
		internalError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (m *Manager) serveTestMail(w http.ResponseWriter, r *http.Request) {
	var body struct {
		To string `json:"to"`
	}
	if !httpx.ReadJSON(w, r, &body) {
		return
	}
	s, ok, err := m.mailConfig()
	if err != nil {
		internalError(w, err)
		return
	}
	if !ok {
		http.Error(w, "save the email settings first", http.StatusConflict)
		return
	}
	if !validAddress(body.To) {
		http.Error(w, "enter a valid email address", http.StatusBadRequest)
		return
	}
	if err := m.deliver(r.Context(), s, body.To, "roost-desk: test message", "Sending mail works."); err != nil {
		http.Error(w, "the message was not accepted: "+err.Error(), http.StatusBadGateway)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

type mailCheck struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
}

// resolver is the part of net.Resolver used by the checks.
type resolver interface {
	LookupTXT(context.Context, string) ([]string, error)
	LookupAddr(context.Context, string) ([]string, error)
}

func dnsChecks(ctx context.Context, dns resolver, records []dnsRecord, domain string) []mailCheck {
	find := func(name, prefix string) (string, int) {
		values, _ := dns.LookupTXT(ctx, name)
		found, n := "", 0
		for _, v := range values {
			if strings.HasPrefix(v, prefix) {
				found, n = v, n+1
			}
		}
		return found, n
	}
	spf, n := find(domain, "v=spf1")
	checks := []mailCheck{{"SPF", n == 1, spf}}
	if n != 1 {
		checks[0].Detail = fmt.Sprintf("%d records found: exactly one is needed", n)
	}
	compact := func(s string) string { return strings.ReplaceAll(s, " ", "") }
	dkim := mailCheck{Name: "DKIM", Detail: "record missing or different from the key of the server"}
	for _, r := range records {
		if got, _ := find(r.Name, "v=DKIM1"); strings.HasPrefix(r.Value, "v=DKIM1") && compact(got) == compact(r.Value) {
			dkim.OK, dkim.Detail = true, "matches the key of the server"
		}
	}
	dmarc, n := find("_dmarc."+domain, "v=DMARC1")
	checks = append(checks, dkim, mailCheck{"DMARC", n == 1, dmarc})
	if n != 1 {
		checks[2].Detail = "record missing"
	}
	return checks
}

// serveCheckMail verifies the DNS records and, for direct delivery, port 25 and the
// reverse name. It only connects, to a public mail server, and sends nothing.
func (m *Manager) serveCheckMail(w http.ResponseWriter, r *http.Request) {
	var body struct{}
	if !httpx.ReadJSON(w, r, &body) {
		return
	}
	s, ok, err := m.mailConfig()
	if err != nil {
		internalError(w, err)
		return
	}
	if !ok || s.Provider != "postfix" {
		http.Error(w, "the checks are for Postfix: save its settings first", http.StatusConflict)
		return
	}
	records, err := m.records(s)
	if err != nil {
		internalError(w, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	checks := dnsChecks(ctx, net.DefaultResolver, records, s.Domain)
	if s.Mode == "direct" {
		conn, err := (&net.Dialer{Timeout: 8 * time.Second}).DialContext(ctx, "tcp4", "gmail-smtp-in.l.google.com:25")
		if err != nil {
			checks = append(checks, mailCheck{"Outgoing port 25", false, "blocked or unreachable: ask your provider, or use a relay"})
		} else {
			ip, _, _ := net.SplitHostPort(conn.LocalAddr().String())
			conn.Close()
			checks = append(checks, mailCheck{"Outgoing port 25", true, "open"})
			if a, err := netip.ParseAddr(ip); err == nil && !a.IsPrivate() {
				names, _ := net.DefaultResolver.LookupAddr(ctx, ip)
				match := false
				for _, name := range names {
					match = match || strings.EqualFold(strings.TrimSuffix(name, "."), s.Hostname)
				}
				checks = append(checks, mailCheck{"Reverse DNS (PTR)", match, fmt.Sprintf("%s resolves to %q; expected %s", ip, strings.Join(names, ", "), s.Hostname)})
			} else {
				checks = append(checks, mailCheck{"Reverse DNS (PTR)", false, "the public address is not known here (NAT): check it with your provider"})
			}
		}
	}
	httpx.WriteJSON(w, checks)
}
