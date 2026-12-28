package store

import (
	"context"
	"encoding/json"
	"time"

	waappv1 "github.com/pood1e/wa-app/gen/go/byte/v/forge/waapp/v1"
	"github.com/pood1e/wa-app/internal/waapp/shared"
	"github.com/pood1e/wa-app/internal/waapp/wamodel"
)

type sqliteContactStatsTarget struct {
	ID   string   `json:"id"`
	Refs []string `json:"refs"`
}

func (s *SQLiteStore) enrichWAContactsMessageStats(ctx context.Context, accountID string, contacts []*waappv1.WAContact) error {
	if len(contacts) == 0 {
		return nil
	}
	targets := make([]sqliteContactStatsTarget, 0, len(contacts))
	byID := make(map[string]*waappv1.WAContact, len(contacts))
	for _, contact := range contacts {
		targets = append(targets, sqliteContactStatsTarget{ID: contact.GetContactId(), Refs: wamodel.ContactMessageRefs(contact)})
		byID[contact.GetContactId()] = contact
	}
	encoded, err := json.Marshal(targets)
	if err != nil {
		return err
	}
	rows, err := s.queries.QueryContext(ctx, sqliteContactStatsSQL, string(encoded), accountID, waappv1.InboundMessageKind_INBOUND_MESSAGE_KIND_MESSAGE.String())
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, messagePayload, decryptedPayload string
		var count, unread int32
		var lastAt int64
		if err := rows.Scan(&id, &count, &unread, &lastAt, &messagePayload, &decryptedPayload); err != nil {
			return err
		}
		contact := byID[id]
		contact.MessageCount, contact.UnreadCount, contact.LastMessagePreview = count, unread, ""
		if lastAt > 0 {
			contact.LastMessageAt = shared.ProtoTimestamp(time.Unix(0, lastAt).UTC())
		}
		if messagePayload == "" {
			continue
		}
		message, decrypted, err := scanSQLiteAccountMessagePayloads(messagePayload, decryptedPayload)
		if err != nil {
			return err
		}
		text := decrypted.GetPlaintextText()
		contact.LastMessagePreview = wamodel.ContactMessagePreview(text.GetValue(), text.GetRedactedValue(), message.GetPayloadRef(), message.GetEncryptionState())
	}
	return rows.Err()
}

const sqliteContactStatsSQL = `WITH targets AS MATERIALIZED (
 SELECT json_extract(value, '$.id') AS id, value FROM json_each(?)
), refs AS MATERIALIZED (
 SELECT DISTINCT t.id AS contact_id, r.value AS ref
 FROM targets t, json_each(t.value, '$.refs') r
 WHERE r.value<>''
), messages AS MATERIALIZED (
 SELECT r.contact_id, m.id, m.payload, m.received_at
 FROM wa_sqlite_message_sessions s
 JOIN wa_sqlite_inbound_messages m ON m.message_session_id=s.id
 JOIN refs r ON r.ref=COALESCE(NULLIF(json_extract(m.payload,'$.contact_ref'),''),json_extract(m.payload,'$.sender_ref'))
 WHERE s.wa_account_id=? AND json_extract(m.payload,'$.kind')=?
), logical AS (
 SELECT contact_id, MIN(received_at) AS received_at,
 CASE WHEN MAX(json_extract(payload,'$.read_at')) IS NULL
   AND COALESCE(json_extract(payload,'$.direction'),'ACCOUNT_MESSAGE_DIRECTION_INBOUND')='ACCOUNT_MESSAGE_DIRECTION_INBOUND'
   THEN 1 ELSE 0 END AS unread,
 MAX(COALESCE(json_extract(payload,'$.delete_status'),'')='MESSAGE_DELETE_STATUS_DELETED_FOR_ME') AS removed
 FROM messages
 GROUP BY contact_id, COALESCE(NULLIF(json_extract(payload,'$.provider_message_id'),''),id),
   COALESCE(json_extract(payload,'$.sender_ref'),''), COALESCE(json_extract(payload,'$.direction'),'ACCOUNT_MESSAGE_DIRECTION_INBOUND')
), stats AS (
 SELECT contact_id, COUNT(*) AS count, SUM(unread) AS unread, MAX(received_at) AS last_at
 FROM logical WHERE removed=0 GROUP BY contact_id
), latest AS (
 SELECT contact_id, id, payload,
 ROW_NUMBER() OVER (PARTITION BY contact_id ORDER BY received_at DESC, id DESC) AS rank
 FROM messages
 WHERE COALESCE(json_extract(payload,'$.delete_status'),'MESSAGE_DELETE_STATUS_NOT_DELETED')<>'MESSAGE_DELETE_STATUS_DELETED_FOR_ME'
)
SELECT t.id, COALESCE(stats.count,0), COALESCE(stats.unread,0), COALESCE(stats.last_at,0), COALESCE(latest.payload,''),
 COALESCE((SELECT d.payload FROM wa_sqlite_decrypted_messages d
   WHERE d.message_id=latest.id ORDER BY d.decrypted_at DESC, d.id DESC LIMIT 1),'')
FROM targets t
LEFT JOIN stats ON stats.contact_id=t.id
LEFT JOIN latest ON latest.contact_id=t.id AND latest.rank=1`
