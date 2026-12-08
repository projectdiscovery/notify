package teams

import "testing"

// A webhook URL without /webhookb2/ must be reported as an error for that
// entry, not panic on the missing second part.
func TestSendInvalidWebhookURLReturnsError(t *testing.T) {
	p, err := New([]*Options{{ID: "bad", TeamsWebHookURL: "https://example.com/hook"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("Send panicked: %v", r)
		}
	}()
	if err := p.Send("hello", ""); err == nil {
		t.Fatal("expected an error for an invalid webhook url")
	}
}
