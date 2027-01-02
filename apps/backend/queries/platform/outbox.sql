-- name: InsertEvent :one
INSERT INTO events (id, type, version, subject, payload, actor_kind, actor_id)
VALUES (coalesce(sqlc.narg(id)::uuid, gen_random_uuid()), @type, @version, @subject, @payload, @actor_kind, @actor_id)
ON CONFLICT (id) DO NOTHING
RETURNING id;

-- name: ListUnpublishedEvents :many
SELECT sqlc.embed(e), e.xmin::text AS revision FROM events e
WHERE e.published_at IS NULL ORDER BY e.occurred_at, e.id LIMIT @max_rows;

-- name: MarkEventsPublished :execrows
UPDATE events e SET published_at = now()
FROM (SELECT unnest(@ids::uuid[]) AS id, unnest(@revisions::text[]) AS revision) sent
WHERE e.id = sent.id AND e.xmin::text = sent.revision AND e.published_at IS NULL;

-- name: SweepPublishedEvents :execrows
DELETE FROM events
WHERE published_at < @published_before::timestamptz
  AND NOT EXISTS (SELECT 1 FROM event_deliveries d WHERE d.event_id = events.id AND d.status = 'dead');

-- name: InsertDelivery :execrows
INSERT INTO event_deliveries (consumer, event_id, attempts) VALUES (@consumer, @event_id, @attempts)
ON CONFLICT (consumer, event_id) DO NOTHING;

-- name: InsertDeadDelivery :execrows
INSERT INTO event_deliveries (consumer, event_id, status, attempts, error, dead_at)
VALUES (@consumer, @event_id, 'dead', @attempts, @error::text, now())
ON CONFLICT (consumer, event_id) DO NOTHING;

-- name: GetDelivery :one
SELECT * FROM event_deliveries WHERE consumer = @consumer AND event_id = @event_id;

-- name: ListDeadDeliveries :many
SELECT * FROM event_deliveries WHERE status = 'dead' AND dead_at > @dead_after::timestamptz ORDER BY dead_at LIMIT @max_rows;

-- name: DeleteDeadDelivery :execrows
WITH redriven AS (
  DELETE FROM event_deliveries d
  WHERE d.consumer = @consumer AND d.event_id = @event_id AND d.status = 'dead' RETURNING d.event_id
)
UPDATE events SET published_at = NULL FROM redriven WHERE events.id = redriven.event_id;

-- name: DiscardDeadDelivery :execrows
UPDATE event_deliveries SET status = 'discarded'
WHERE consumer = @consumer AND event_id = @event_id AND status = 'dead';
