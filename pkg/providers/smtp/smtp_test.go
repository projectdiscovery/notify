package smtp

import (
	"net/url"
	"testing"
)

// TestBuildUrl checks the output of buildUrl is valid and parsable by url.Parse
func TestBuildUrl(t *testing.T) {
	options := &Options{
		Server:      "mail.example.com",
		Username:    "test@example.com",
		Password:    "password",
		FromAddress: "from@email.com",
		SMTPCC:      []string{"to@email.com"},
		Subject:     "Email subject",
	}
	t.Run("with provider config example", func(t *testing.T) {
		u := buildUrl(options)
		_, err := url.Parse(u)
		if err != nil {
			t.Errorf("Failed to parse url: %s", err)
		}
	})
	t.Run("with octohorpe in password", func(t *testing.T) {
		options.Password = "passwordwith#inside"
		u := buildUrl(options)
		_, err := url.Parse(u)
		if err != nil {
			t.Errorf("Failed to parse url: %s", err)
		}
	})
}

// TestBuildUrlQueryValues checks that a subject or an address with reserved characters reaches shoutrrr unchanged
func TestBuildUrlQueryValues(t *testing.T) {
	options := &Options{
		Server:      "mail.example.com",
		Username:    "test@example.com",
		Password:    "password",
		FromAddress: "from+alerts@email.com",
		SMTPCC:      []string{"to+one@email.com", "two@email.com"},
		Subject:     "Alert & more #1",
	}
	u, err := url.Parse(buildUrl(options))
	if err != nil {
		t.Fatalf("Failed to parse url: %s", err)
	}
	query := u.Query()
	for key, want := range map[string]string{
		"fromAddress": "from+alerts@email.com",
		"toAddresses": "to+one@email.com,two@email.com",
		"subject":     "Alert & more #1",
	} {
		if got := query.Get(key); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
}

// TestBuildUrlUserinfoRoundTrip checks the username and password survive
// URL parsing unchanged, including spaces, '@' and ':' in the username.
func TestBuildUrlUserinfoRoundTrip(t *testing.T) {
	options := &Options{
		Server:      "mail.example.com",
		Username:    "user@corp.example:login",
		Password:    "p@ss word+/",
		FromAddress: "from@email.com",
		SMTPCC:      []string{"to@email.com"},
		Subject:     "Email subject",
	}
	u := buildUrl(options)
	parsed, err := url.Parse(u)
	if err != nil {
		t.Fatalf("Failed to parse url: %s", err)
	}
	if got := parsed.User.Username(); got != options.Username {
		t.Errorf("username roundtrip: got %q, want %q", got, options.Username)
	}
	gotPass, _ := parsed.User.Password()
	if gotPass != options.Password {
		t.Errorf("password roundtrip: got %q, want %q", gotPass, options.Password)
	}
	if parsed.Host != options.Server {
		t.Errorf("host: got %q, want %q", parsed.Host, options.Server)
	}
}
