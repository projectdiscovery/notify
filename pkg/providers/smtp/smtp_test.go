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

// TestBuildURLKeepsSubjectAndAddressesIntact checks that a value survives the
// round trip through the shoutrrr URL, which is read back as a query.
func TestBuildURLKeepsSubjectAndAddressesIntact(t *testing.T) {
	options := &Options{
		Server:      "smtp.example.com:587",
		Username:    "user",
		Password:    "p@ss&word",
		FromAddress: "from+alerts@example.com",
		SMTPCC:      []string{"to+alerts@example.com", "cc@example.com"},
		Subject:     "Alert & more #1",
	}

	parsed, err := url.Parse(buildUrl(options))
	if err != nil {
		t.Fatalf("failed to parse url: %s", err)
	}

	query := parsed.Query()
	if got := query.Get("fromAddress"); got != options.FromAddress {
		t.Errorf("fromAddress round trip = %q, want %q", got, options.FromAddress)
	}
	if want := "to+alerts@example.com,cc@example.com"; query.Get("toAddresses") != want {
		t.Errorf("toAddresses round trip = %q, want %q", query.Get("toAddresses"), want)
	}
	if got := query.Get("subject"); got != options.Subject {
		t.Errorf("subject round trip = %q, want %q", got, options.Subject)
	}
}
