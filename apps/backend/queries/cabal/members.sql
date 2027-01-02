-- name: UpsertMember :execrows
INSERT INTO cabal_members (cabal_id, user_id, role, status, can_vote, invited_by, expires_at, joined_at)
VALUES (
  @cabal_id, @user_id, @role, @status::member_status, @can_vote, @invited_by,
  CASE WHEN @status = 'invited' THEN now() + interval '7 days' END, CASE WHEN @status = 'active' THEN now() END
)
ON CONFLICT (cabal_id, user_id) DO UPDATE
SET
  role = excluded.role, status = excluded.status, can_vote = excluded.can_vote, invited_by = excluded.invited_by,
  expires_at = excluded.expires_at, joined_at = excluded.joined_at, last_seen_at = NULL, updated_at = now()
WHERE cabal_members.status IN ('removed', 'expired')
  OR (cabal_members.status = 'invited' AND cabal_members.expires_at <= now());

-- name: GetMember :one
SELECT *, (status = 'invited' AND expires_at > now())::boolean AS is_open_invite FROM cabal_members WHERE cabal_id = @cabal_id AND user_id = @user_id;

-- name: ListMembers :many
SELECT * FROM cabal_members WHERE cabal_id = @cabal_id AND status = @status ORDER BY created_at, user_id;

-- name: ListVoterSet :many
SELECT m.user_id FROM cabal_members m JOIN cabals c ON c.id = m.cabal_id
WHERE m.cabal_id = @cabal_id AND m.status = 'active' AND (c.voter_mode = 'all' OR m.can_vote)
ORDER BY m.user_id;

-- name: ListCabalIDsOfUser :many
SELECT cabal_id FROM cabal_members WHERE user_id = @user_id AND status = 'active' ORDER BY joined_at, cabal_id;

-- name: ActivateMember :execrows
UPDATE cabal_members
SET
  status = 'active', can_vote = @can_vote, joined_at = now(), updated_at = now()
WHERE cabal_id = @cabal_id AND user_id = @user_id AND status = @from_status
  AND (status <> 'invited' OR expires_at > now());

-- name: RemoveMember :execrows
UPDATE cabal_members SET status = 'removed', role = 'member', updated_at = now()
WHERE cabal_id = @cabal_id AND user_id = @user_id AND status = @from_status;

-- name: SetMemberRole :execrows
UPDATE cabal_members SET role = @role::member_role, can_vote = can_vote OR @role::member_role = 'creator', updated_at = now()
WHERE cabal_id = @cabal_id AND user_id = @user_id AND status = 'active';

-- name: ListSuccessors :many
SELECT user_id FROM cabal_members
WHERE cabal_id = @cabal_id AND status = 'active' AND user_id <> @leaving_user_id ORDER BY joined_at, user_id;

-- name: ExpireInvites :many
UPDATE cabal_members SET status = 'expired', updated_at = now()
WHERE status = 'invited' AND expires_at <= now()
RETURNING cabal_id, user_id;

-- name: MarkMemberSeen :execrows
UPDATE cabal_members SET last_seen_at = @seen_at::timestamptz
WHERE cabal_id = @cabal_id AND user_id = @user_id AND status = 'active'
  AND (last_seen_at IS NULL OR last_seen_at < @seen_at::timestamptz);

-- name: CountActiveMembers :one
SELECT count(*) FROM cabal_members WHERE cabal_id = @cabal_id AND status = 'active';

-- name: RemovePendingMembers :exec
UPDATE cabal_members SET status = 'removed', updated_at = now()
WHERE cabal_id = @cabal_id AND status IN ('invited', 'requested');

-- name: ListOpenCabalIDsOfUser :many
SELECT cabal_id FROM cabal_members
WHERE user_id = @user_id AND status IN ('invited', 'requested', 'active') ORDER BY cabal_id;

-- name: ListCurrentMembersAsVoters :exec
UPDATE cabal_members SET can_vote = true, updated_at = now()
WHERE cabal_id = @cabal_id AND status = 'active' AND NOT can_vote;
