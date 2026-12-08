package onboarding

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/mailer"
	"github.com/JieteXue/iam-platform/internal/model"
	"github.com/JieteXue/iam-platform/internal/notify"
)

type fakeStore struct {
	platform model.Platform
	inv      model.Invitation
	token    string
	lastIn   model.CreateInvitationInput
}

func (f *fakeStore) CreateInvitation(_ context.Context, in model.CreateInvitationInput, _ string) (model.Invitation, string, error) {
	f.lastIn = in
	inv := f.inv
	inv.PlatformID = in.PlatformID
	inv.Email = in.Email
	inv.GroupIDs = in.GroupIDs
	inv.RoleIDs = in.RoleIDs
	return inv, f.token, nil
}

func (f *fakeStore) RotateInvitationToken(_ context.Context, _ uuid.UUID, _ time.Duration, _ string) (model.Invitation, string, error) {
	return f.inv, f.token, nil
}

func (f *fakeStore) GetPlatform(_ context.Context, _ uuid.UUID) (model.Platform, error) {
	return f.platform, nil
}

type fakeSender struct {
	calls []struct {
		to    string
		force bool
	}
	state mailer.State
}

func (f *fakeSender) Send(_ context.Context, _ string, _ *uuid.UUID, to string, _ notify.Message, _ string, _ uuid.UUID, force bool) mailer.Delivery {
	f.calls = append(f.calls, struct {
		to    string
		force bool
	}{to, force})
	return mailer.Delivery{State: f.state, JobID: "job-1"}
}

func fixture() (*fakeStore, *fakeSender) {
	pid := uuid.New()
	st := &fakeStore{
		platform: model.Platform{ID: pid, Name: "Calendar", Code: "calendar"},
		inv:      model.Invitation{ID: uuid.New(), PlatformID: pid, Email: "a@example.edu", ExpiresAt: time.Now().Add(time.Hour)},
		token:    "tok",
	}
	return st, &fakeSender{state: mailer.Queued}
}

func TestSendsEmailPolicy(t *testing.T) {
	yes, no := true, false
	cases := []struct {
		name string
		inv  model.Invitation
		send *bool
		want bool
	}{
		{"platform wide", model.Invitation{}, nil, true},
		{"group only", model.Invitation{GroupIDs: []uuid.UUID{uuid.New()}}, nil, false},
		{"role", model.Invitation{RoleIDs: []uuid.UUID{uuid.New()}}, nil, true},
		{"forced on", model.Invitation{GroupIDs: []uuid.UUID{uuid.New()}}, &yes, true},
		{"forced off", model.Invitation{}, &no, false},
	}
	for _, tc := range cases {
		if got := SendsEmail(tc.inv, tc.send); got != tc.want {
			t.Errorf("%s: got %v want %v", tc.name, got, tc.want)
		}
	}
}

func TestCreateSendsPlatformInvitation(t *testing.T) {
	st, sender := fixture()
	in := NewInviter(st, sender, "https://iam.example.com")
	res, err := in.Create(context.Background(), "admin", model.CreateInvitationInput{Email: "a@example.edu", PlatformID: st.platform.ID}, nil)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if !res.Sent || res.Delivery.State != mailer.Queued {
		t.Fatalf("result = %+v", res)
	}
	if res.Link != "https://iam.example.com/?invitation=tok" {
		t.Fatalf("link = %q", res.Link)
	}
	if len(sender.calls) != 1 || sender.calls[0].to != "a@example.edu" || sender.calls[0].force {
		t.Fatalf("calls = %+v", sender.calls)
	}
}

func TestCreateSkipsGroupOnly(t *testing.T) {
	st, sender := fixture()
	in := NewInviter(st, sender, "https://iam.example.com")
	res, err := in.Create(context.Background(), "admin", model.CreateInvitationInput{
		Email: "a@example.edu", PlatformID: st.platform.ID, GroupIDs: []uuid.UUID{uuid.New()},
	}, nil)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if res.Sent || res.Delivery.State != "skipped" || len(sender.calls) != 0 {
		t.Fatalf("group invitation should not email: %+v", res)
	}
}

func TestResendForcesDelivery(t *testing.T) {
	st, sender := fixture()
	in := NewInviter(st, sender, "https://iam.example.com")
	in.Resend(context.Background(), "admin", st.inv, "tok2")
	if len(sender.calls) != 1 || !sender.calls[0].force {
		t.Fatalf("resend must force: %+v", sender.calls)
	}
}
