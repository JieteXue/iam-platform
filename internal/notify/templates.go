package notify

import (
	"fmt"
	"strings"
	"time"
)

// Transactional email templates. Plain text, English, one place — handlers
// render a Message and enqueue it; nothing is assembled inline any more.
const (
	KindInvitation         = "platform_invite"
	KindAccountApproved    = "account_approved"
	KindJoinRegistrationOK = "join_registration_approved"
	KindJoinRegistrationNo = "join_registration_rejected"
)

// InvitationEmail invites one address to a platform. It never prints the
// tokenised invitation link: signing in with the same address applies the
// invitation automatically, so a long URL in the message would only confuse.
func InvitationEmail(platformName, platformCode, loginURL string, expires time.Time) Message {
	return Message{
		Kind:    KindInvitation,
		Subject: fmt.Sprintf("You're invited to %s", platformName),
		Text: fmt.Sprintf(
			"You have been invited to join %s (%s) in the IAM.\n\n"+
				"Sign in at %s with this email address; the invitation is applied automatically.\n\n"+
				"This invitation expires on %s.\n",
			platformName, platformCode, loginURL, expires.Format("2 Jan 2006 15:04 MST"),
		),
	}
}

// AccountApprovedEmail tells a self-registered person that an administrator
// activated their account.
func AccountApprovedEmail(username, loginURL string) Message {
	return Message{
		Kind:    KindAccountApproved,
		Subject: "Your IAM account is active",
		Text: fmt.Sprintf(
			"Your account @%s has been approved and is now active.\n\nSign in at:\n%s\n",
			username, loginURL,
		),
	}
}

// JoinRegistrationApprovedEmail tells the applicant behind a join-code
// registration that they may now sign in.
func JoinRegistrationApprovedEmail(platformName, loginURL string) Message {
	return Message{
		Kind:    KindJoinRegistrationOK,
		Subject: fmt.Sprintf("Your registration for %s was approved", platformName),
		Text: fmt.Sprintf(
			"Your registration for %s has been approved.\n\nSign in with this email address at:\n%s\n",
			platformName, loginURL,
		),
	}
}

// JoinRegistrationRejectedEmail closes the loop. An administrator note is
// quoted verbatim when present.
func JoinRegistrationRejectedEmail(platformName, note string) Message {
	text := fmt.Sprintf(
		"Your registration for %s was not approved. Contact the platform administrator if you think this is a mistake.\n",
		platformName,
	)
	if note = strings.TrimSpace(note); note != "" {
		text += "\nNote from the administrator:\n" + note + "\n"
	}
	return Message{
		Kind:    KindJoinRegistrationNo,
		Subject: fmt.Sprintf("Your registration for %s was not approved", platformName),
		Text:    text,
	}
}
