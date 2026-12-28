package store

import (
	"context"
	"database/sql"
	"fmt"
	"testing"
	"time"

	waappv1 "github.com/pood1e/wa-app/gen/go/byte/v/forge/waapp/v1"
	"github.com/pood1e/wa-app/internal/waapp/shared"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type contactStatsQueries struct {
	SQLiteExecutor
	reads int
}

func (q *contactStatsQueries) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	q.reads++
	return q.SQLiteExecutor.QueryContext(ctx, query, args...)
}

func (q *contactStatsQueries) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	q.reads++
	return q.SQLiteExecutor.QueryRowContext(ctx, query, args...)
}

func TestSQLiteContactPageQueryCountDoesNotGrowPerContact(t *testing.T) {
	repo := contactStatsFixture(t)
	queries := &contactStatsQueries{SQLiteExecutor: repo.db}
	repo.queries = queries
	if _, _, err := repo.ListWAContacts(t.Context(), "account", "", 1); err != nil {
		t.Fatal(err)
	}
	small := queries.reads
	queries.reads = 0
	contacts, _, err := repo.ListWAContacts(t.Context(), "account", "", 32)
	if err != nil || len(contacts) != 17 {
		t.Fatal("contact page failed", err)
	}
	t.Logf("contact list SQL calls: small=%d large=%d", small, queries.reads)
	if queries.reads > small+1 {
		t.Fatal("contact page still performs extra SQL queries for each contact")
	}
}

func TestSQLiteContactPagesPreserveStatsAliasesAndPagination(t *testing.T) {
	repo := contactStatsFixture(t)
	seen := map[string]bool{}
	cursor := ""
	for {
		contacts, next, err := repo.ListWAContacts(t.Context(), "account", cursor, 5)
		if err != nil {
			t.Fatal(err)
		}
		for _, contact := range contacts {
			if seen[contact.GetContactId()] {
				t.Fatal("contact pagination repeated a contact")
			}
			seen[contact.GetContactId()] = true
			stored, err := repo.GetWAContact(t.Context(), contact.GetContactId())
			if err != nil || !proto.Equal(stored, contact) {
				t.Fatal("batch stats differ from a single contact lookup", err)
			}
			lastAt := time.Unix(1_700_000_000, 0).UTC()
			switch contact.GetContactId() {
			case "contact-00":
				if contact.GetMessageCount() != 1 || contact.GetUnreadCount() != 0 || contact.GetLastMessagePreview() != "alias preview" {
					t.Fatal("phone/LID duplicate handling, read state or preview changed")
				}
			case "contact-01":
				lastAt = lastAt.Add(time.Second)
				if contact.GetMessageCount() != 2 || contact.GetUnreadCount() != 1 || contact.GetLastMessagePreview() != "outgoing preview" {
					t.Fatal("outgoing messages changed unread totals or latest preview")
				}
			case "contact-16":
				lastAt = time.Time{}
				if contact.GetMessageCount() != 0 || contact.GetUnreadCount() != 0 || contact.GetLastMessagePreview() != "" {
					t.Fatal("empty contact received another contact's stats")
				}
			default:
				if contact.GetMessageCount() != 1 || contact.GetUnreadCount() != 1 || contact.GetLastMessagePreview() != "fixture preview" {
					t.Fatal("deleted/system/other-account messages changed the contact stats")
				}
			}
			if !proto.Equal(contact.GetLastMessageAt(), shared.ProtoTimestamp(lastAt)) {
				t.Fatalf("contact %s: latest logical message time %v, want %v", contact.GetContactId(), contact.GetLastMessageAt(), lastAt)
			}
		}
		if next == "" {
			break
		}
		cursor = next
	}
	if len(seen) != 17 {
		t.Fatal("contact pagination lost contacts")
	}
	byPhone, err := repo.GetWAContactByRef(t.Context(), "account", "15550000001@s.whatsapp.net")
	if err != nil || byPhone.GetContactId() != "contact-00" || byPhone.GetMessageCount() != 1 {
		t.Fatal("phone alias lost its LID contact's message projection", err)
	}
}

func contactStatsFixture(t *testing.T) *SQLiteStore {
	t.Helper()
	repo, err := NewSQLiteStoreFile(t.Context(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(repo.Close)
	for _, account := range []string{"account", "other"} {
		for _, statement := range []struct {
			query string
			args  []any
		}{
			{`INSERT INTO wa_sqlite_accounts VALUES (?, ?, 1, '{}')`, []any{account, "fixture-" + account}},
			{`INSERT INTO wa_sqlite_protocol_profiles VALUES (?, 1, '{}')`, []any{"protocol-" + account}},
			{`INSERT INTO wa_sqlite_client_profiles VALUES (?, ?, ?, 'active', 1, '{}')`, []any{"client-" + account, account, "protocol-" + account}},
			{`INSERT INTO wa_sqlite_message_sessions VALUES (?, ?, ?, '', ?, 'open', 1, '{}')`, []any{"session-" + account, account, "client-" + account, "protocol-" + account}},
		} {
			if _, err := repo.db.ExecContext(t.Context(), statement.query, statement.args...); err != nil {
				t.Fatal(err)
			}
		}
	}
	now := time.Unix(1_700_000_000, 0).UTC()
	for index := range 17 {
		contact := &waappv1.WAContact{ContactId: fmt.Sprintf("contact-%02d", index), WaAccountId: "account",
			Jid: fmt.Sprintf("120363%d@g.us", index), Kind: waappv1.WAContactKind_WA_CONTACT_KIND_GROUP, Audit: shared.NewAuditStamp(now, now.Add(time.Duration(index)*time.Second))}
		if index == 0 {
			contact.Jid, contact.Number, contact.Kind = "100001@lid", "15550000001", waappv1.WAContactKind_WA_CONTACT_KIND_USER
		}
		if err := repo.SaveWAContacts(t.Context(), []*waappv1.WAContact{contact}); err != nil {
			t.Fatal(err)
		}
		if index == 16 {
			continue
		}
		message := &waappv1.InboundMessage{MessageId: "message-" + contact.GetContactId(), MessageSessionId: "session-account", ProviderMessageId: "provider-" + contact.GetContactId(),
			Kind: waappv1.InboundMessageKind_INBOUND_MESSAGE_KIND_MESSAGE, Direction: waappv1.AccountMessageDirection_ACCOUNT_MESSAGE_DIRECTION_INBOUND,
			ContactRef: contact.GetJid(), SenderRef: "sender@lid", PayloadRef: "plaintext:fixture", EncryptionState: waappv1.MessageEncryptionState_MESSAGE_ENCRYPTION_STATE_DECRYPTED, ReceivedAt: timestamppb.New(now)}
		if index == 2 {
			message.ContactRef, message.SenderRef, message.ProviderMessageId = "", contact.GetJid(), ""
		}
		putContactStatsMessage(t, repo, message, "fixture preview")
		duplicate := proto.Clone(message).(*waappv1.InboundMessage)
		duplicate.MessageId += "-later"
		duplicate.ReceivedAt = timestamppb.New(now.Add(time.Second))
		switch index {
		case 0:
			duplicate.ContactRef, duplicate.ReadAt = contact.GetNumber()+"@s.whatsapp.net", duplicate.ReceivedAt
			putContactStatsMessage(t, repo, duplicate, "alias preview")
		case 1:
			duplicate.ProviderMessageId += "-outgoing"
			duplicate.Direction = waappv1.AccountMessageDirection_ACCOUNT_MESSAGE_DIRECTION_OUTBOUND
			putContactStatsMessage(t, repo, duplicate, "outgoing preview")
		default:
			duplicate.ProviderMessageId += "-deleted"
			duplicate.DeleteStatus = waappv1.MessageDeleteStatus_MESSAGE_DELETE_STATUS_DELETED_FOR_ME
			putContactStatsMessage(t, repo, duplicate, "removed preview")
			duplicate.MessageId += "-system"
			duplicate.Kind = waappv1.InboundMessageKind_INBOUND_MESSAGE_KIND_SYSTEM
			putContactStatsMessage(t, repo, duplicate, "system preview")
			duplicate.MessageId += "-other"
			duplicate.Kind, duplicate.DeleteStatus = waappv1.InboundMessageKind_INBOUND_MESSAGE_KIND_MESSAGE, waappv1.MessageDeleteStatus_MESSAGE_DELETE_STATUS_NOT_DELETED
			duplicate.MessageSessionId = "session-other"
			putContactStatsMessage(t, repo, duplicate, "other-account preview")
		}
	}
	return repo
}

func putContactStatsMessage(t *testing.T, repo *SQLiteStore, message *waappv1.InboundMessage, preview string) {
	t.Helper()
	payload, err := sqliteMarshal(message)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.db.ExecContext(t.Context(), `INSERT INTO wa_sqlite_inbound_messages VALUES (?, ?, ?, ?, ?)`, message.GetMessageId(), message.GetMessageSessionId(), message.GetEncryptionState().String(), SQLiteTimeValue(message.GetReceivedAt().AsTime()), payload); err != nil {
		t.Fatal(err)
	}
	decrypted := &waappv1.DecryptedMessage{DecryptedMessageId: "decrypted-" + message.GetMessageId(), MessageId: message.GetMessageId(), PlaintextText: &waappv1.SensitiveText{Value: preview}, DecryptedAt: message.GetReceivedAt()}
	payload, err = sqliteMarshal(decrypted)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.db.ExecContext(t.Context(), `INSERT INTO wa_sqlite_decrypted_messages VALUES (?, ?, ?, ?)`, decrypted.GetDecryptedMessageId(), message.GetMessageId(), SQLiteTimeValue(decrypted.GetDecryptedAt().AsTime()), payload); err != nil {
		t.Fatal(err)
	}
}
