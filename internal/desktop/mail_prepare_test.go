package desktop

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/wt68/runcode/internal/mail"
)

func TestIndividualRecipientFailureIsNotOverallSuccess(t *testing.T) {
	st := openTempMailStore(t)
	now := time.Now().UTC()
	sub, items := seedTwoQueuedItems(t, st, now)
	snap := mail.PreparedSnapshot{
		AccountID: "acct-1", Subject: "分别", BodyMarkdown: "你好",
		SendMode: mail.ModeIndividual, DispatchMode: mail.ModeImmediate,
		ResolvedTo: []mail.MailAddress{items[0].Recipient, items[1].Recipient},
	}
	n := 0
	status, _ := deliverItemsSync(st, nil,
		func(context.Context, string) (bool, string) { return true, "" },
		func(context.Context, mail.SubmissionItem, mail.PreparedSnapshot, mail.Submission) (string, string, error) {
			n++
			if n == 1 {
				return mail.StatusFailed, "rcpt rejected", nil
			}
			return mail.StatusAccepted, "", nil
		},
		sub, snap, items,
	)
	if status == mail.StatusAccepted {
		t.Fatalf("individual partial failure reported %s", status)
	}
}

func TestCreateSubmissionFailureLeavesConfirmationRetryable(t *testing.T) {
	st := openTempMailStore(t)
	now := time.Now().UTC()
	conf := mail.Confirmation{
		ID: "conf-1", OwnerScope: mailOwnerLocal, DraftID: "draft-1", DraftRevision: 1,
		SnapshotID: "snap-1", Digest: "abc", ExpiresAtUTC: now.Add(time.Hour), CreatedAtUTC: now,
	}
	if err := st.SaveConfirmation(context.Background(), conf); err != nil {
		t.Fatal(err)
	}
	sub := mail.Submission{
		ID: "sub-1", OwnerScope: mailOwnerLocal, DraftID: "draft-1", DraftRevision: 1,
		SnapshotID: "snap-1", ConfirmationID: conf.ID, Status: mail.StatusQueued,
		CreatedAtUTC: now, UpdatedAtUTC: now,
	}
	dup := mail.SubmissionItem{
		ID: "item-same", SubmissionID: sub.ID, OwnerScope: mailOwnerLocal,
		Recipient: mail.MailAddress{Address: "a@example.com"}, Status: mail.StatusQueued,
	}
	if _, err := st.CommitConfirmedSubmission(context.Background(), sub, []mail.SubmissionItem{dup, dup}, now); err == nil {
		t.Fatal("duplicate item insert succeeded")
	}
	got, err := st.GetConfirmation(context.Background(), conf.ID, mailOwners())
	if err != nil {
		t.Fatal(err)
	}
	if got.UsedAtUTC != nil {
		t.Fatal("confirmation burned after failed submission")
	}
	okItem := dup
	okItem.ID = "item-ok"
	if _, err := st.CommitConfirmedSubmission(context.Background(), sub, []mail.SubmissionItem{okItem}, now); err != nil {
		t.Fatal(err)
	}
	got, err = st.GetConfirmation(context.Background(), conf.ID, mailOwners())
	if err != nil {
		t.Fatal(err)
	}
	if got.UsedAtUTC == nil {
		t.Fatal("confirmation still unused after successful submission")
	}
}

func TestSMTPSuccessPersistFailureIsRecoverable(t *testing.T) {
	stored, err := mail.PersistTerminalStatus(
		func(status string) error {
			if status == mail.StatusAccepted {
				return errors.New("disk full")
			}
			return nil
		},
		func() error { return nil },
		mail.StatusAccepted,
	)
	if !errors.Is(err, mail.ErrRecoverablePersist) {
		t.Fatalf("err = %v", err)
	}
	if stored == mail.StatusSending || stored == mail.StatusAccepted {
		t.Fatalf("status = %s", stored)
	}
}

func openTempMailStore(t *testing.T) *mail.Store {
	t.Helper()
	st, err := mail.OpenStore(filepath.Join(t.TempDir(), "mail.sqlite3"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func seedTwoQueuedItems(t *testing.T, st *mail.Store, now time.Time) (mail.Submission, []mail.SubmissionItem) {
	t.Helper()
	ctx := context.Background()
	conf := mail.Confirmation{
		ID: "conf-ind", OwnerScope: mailOwnerLocal, DraftID: "draft-ind", DraftRevision: 1,
		SnapshotID: "snap-ind", Digest: "digest", ExpiresAtUTC: now.Add(time.Hour), CreatedAtUTC: now,
	}
	if err := st.SaveConfirmation(ctx, conf); err != nil {
		t.Fatal(err)
	}
	sub := mail.Submission{
		ID: "sub-ind", OwnerScope: mailOwnerLocal, ConfirmationID: conf.ID,
		SnapshotID: "snap-ind", Status: mail.StatusQueued, CreatedAtUTC: now, UpdatedAtUTC: now,
	}
	items := []mail.SubmissionItem{
		{ID: "item-a", SubmissionID: sub.ID, OwnerScope: mailOwnerLocal, Recipient: mail.MailAddress{Address: "a@example.com"}, Status: mail.StatusQueued},
		{ID: "item-b", SubmissionID: sub.ID, OwnerScope: mailOwnerLocal, Recipient: mail.MailAddress{Address: "b@example.com"}, Status: mail.StatusQueued},
	}
	if _, err := st.CommitConfirmedSubmission(ctx, sub, items, now); err != nil {
		t.Fatal(err)
	}
	return sub, items
}
