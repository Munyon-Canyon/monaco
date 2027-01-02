package app_test

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/ranking/domain"
)

func TestPagesOfTiedCabalsNeitherRepeatNorSkipOne(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana := w.newUser("ana")
	for _, code := range []string{"AAAAAAAA", "BBBBBBBB", "CCCCCCCC", "DDDDDDDD", "EEEEEEEE"} {
		w.fund(w.newCabal(code, ana), ana, 10*dollar, 10*dollar)
	}
	must(t, w.jobs.RunValuation(t.Context()))
	seen := map[uuid.UUID]bool{}
	page, pages := domain.Page{Range: domain.Week, Limit: 2}, 1
	for ; pages < 5; pages++ {
		board, err := w.boards.ReadCabalBoard(t.Context(), page)
		must(t, err)
		for _, r := range board.Rows {
			if r.Rank != int64(len(seen)+1) || seen[r.SubjectID] {
				t.Fatalf("rank %d is %s after %d rows", r.Rank, r.Cabal.Name, len(seen))
			}
			seen[r.SubjectID] = true
		}
		if board.Next == "" {
			break
		}
		page, err = domain.ParsePage("1W", board.Next, "2")
		must(t, err)
	}
	if len(seen) != 5 || pages != 3 {
		t.Fatalf("saw %d cabals and stopped on page %d", len(seen), pages)
	}
}

func TestBannedDeletedAndBlockedSubjectsLeaveTheBoardsWithoutAGapInRanks(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana, ben, cat, dan := w.newUser("ana"), w.newUser("ben"), w.newUser("cat"), w.newUser("dan")
	eve, fay := w.newUser("eve"), w.newUser("fay")
	pot, banned := w.newCabal("AAAAAAAA", ana, ben, cat, dan, eve, fay), w.newCabal("BBBBBBBB", fay)
	for i, member := range []uuid.UUID{ben, cat, dan, eve, fay, ana} {
		w.fund(pot, member, int64(i+1)*dollar, int64(i+1)*dollar)
	}
	w.fund(banned, fay, dollar, dollar)
	now := w.now
	w.valueAt(now.Add(-time.Minute))
	w.buy(pot, ana, 21*dollar, token)
	w.price(42*dollar, now)
	w.valueAt(now)
	w.exec(`UPDATE users SET banned_at = now() WHERE id = $1`, ben)
	w.exec(`UPDATE users SET deleted_at = now(), handle = NULL, display_name = '' WHERE id = $1`, cat)
	w.exec(`INSERT INTO user_blocks (blocker_id, blocked_id) VALUES ($1, $2), ($3, $1)`, ana, dan, eve)
	w.exec(`UPDATE cabals SET banned_at = now(), status = 'winding_down', wind_down_started_at = now() WHERE id = $1`,
		banned)
	w.exec(`UPDATE cabal_members SET status = 'removed' WHERE user_id = ANY($1)`, []uuid.UUID{ben, cat})

	w.requireCabals(domain.Day, "1 AAAAAAAA 42000000 21000000 10000")
	w.requirePeople(ana, domain.Day, false,
		"1 ana 12000000 6000000 10000", "2 fay 11000000 5000000 8333")
	w.requireMembers(ana, pot, domain.Day,
		"1 ana 12000000 6000000 10000", "2 fay 10000000 5000000 10000")
	w.requirePeople(ana, domain.Day, true, "1 ana 12000000 6000000 10000")
	w.exec(`INSERT INTO follows (follower_id, followee_id, source) VALUES ($1, $2, 'profile'), ($1, $3, 'profile')`,
		ana, fay, ben)
	w.requirePeople(ana, domain.Day, true,
		"1 ana 12000000 6000000 10000", "2 fay 11000000 5000000 8333")
}

func TestACashOutIsNotALossAndAMemberWithNoMoneyInIsStillListedLast(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ana, ben, cat := w.newUser("ana"), w.newUser("ben"), w.newUser("cat")
	pot := w.newCabal("AAAAAAAA", ana, ben, cat)
	w.fund(pot, ana, 10*dollar, 10*dollar)
	w.fund(pot, ben, 10*dollar, 10*dollar)
	now := w.now
	w.valueAt(now.Add(-time.Minute))
	w.cashOut(pot, ben, 4*dollar, 4*dollar)
	w.buy(pot, ana, 16*dollar, token)
	w.price(8*dollar, now)
	w.valueAt(now)
	w.requireMembers(cat, pot, domain.All,
		"1 ben 3000000 -3000000 -3000", "2 ana 5000000 -5000000 -5000", "3 cat 0 0 -")
}
