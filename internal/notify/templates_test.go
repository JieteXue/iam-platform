package notify

import (
	"strings"
	"testing"
	"time"
)

func TestTemplatesAreEnglish(t *testing.T) {
	cases := []Message{
		InvitationEmail("Calendar", "calendar", "https://iam.example/", time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)),
		AccountApprovedEmail("jet", "https://iam.example/"),
		JoinRegistrationApprovedEmail("Calendar", "https://iam.example/"),
		JoinRegistrationRejectedEmail("Calendar", "Please use your staff address."),
	}
	for _, msg := range cases {
		if msg.Kind == "" || msg.Subject == "" || msg.Text == "" {
			t.Fatalf("empty template: %+v", msg)
		}
		if hasCJK(msg.Subject) || hasCJK(msg.Text) {
			t.Fatalf("template still contains Chinese: %q / %q", msg.Subject, msg.Text)
		}
	}
	inv := InvitationEmail("Calendar", "calendar", "https://iam.example/", time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC))
	if !strings.Contains(inv.Subject, "Calendar") || !strings.Contains(inv.Text, "https://iam.example/") || !strings.Contains(inv.Text, "11 Dec 2026") {
		t.Fatalf("invitation template missing pieces: %+v", inv)
	}
	if strings.Contains(inv.Text, "?invitation=") || len(inv.Text) > 400 {
		t.Fatalf("invitation email should not carry the tokenised link: %+v", inv)
	}
	if note := JoinRegistrationRejectedEmail("Calendar", "Please use your staff address."); !strings.Contains(note.Text, "Please use your staff address.") {
		t.Fatalf("administrator note missing: %+v", note)
	}
}

func TestHeaderValuesCannotInjectHeaders(t *testing.T) {
	msg := Message{To: "a@example.edu\r\nBcc: evil@example.edu", Subject: "Hi\r\nX-Evil: 1", Text: "body"}
	raw := string(buildRFC822("IAM <no-reply@test.local>", msg))
	if strings.Contains(raw, "\r\nBcc:") || strings.Contains(raw, "\r\nX-Evil:") {
		t.Fatalf("injection survived: %q", raw)
	}
	for _, header := range []string{"Date:", "Message-ID:", "Reply-To: no-reply@test.local", "X-Mailer: IAM", "MIME-Version: 1.0"} {
		if !strings.Contains(raw, header) {
			t.Fatalf("missing header %q in %q", header, raw)
		}
	}
}

func hasCJK(s string) bool {
	for _, r := range s {
		if r >= 0x4E00 && r <= 0x9FFF {
			return true
		}
	}
	return false
}

func TestEnvelopeAddressDropsDisplayName(t *testing.T) {
	cases := map[string]string{
		"IAM <iam@example.com>": "iam@example.com",
		"iam@example.com":       "iam@example.com",
		"":                      "",
	}
	for in, want := range cases {
		if got := envelopeAddress(in); got != want {
			t.Fatalf("envelopeAddress(%q) = %q, want %q", in, got, want)
		}
	}
}
