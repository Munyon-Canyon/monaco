import MonacoCore
import Testing

@testable import Monaco

struct LeaderboardRouteTests {
    @Test func theRouteOpensOnPeopleThisMonth() {
        #expect(LeaderboardRoute() == LeaderboardRoute(board: .people, range: .oneMonth))
    }

    @Test func aPeriodTheMenuDoesNotOfferOpensAllTime() {
        #expect(LeaderboardRoute(board: .cabals, range: .threeMonths).range == .all)
        #expect(LeaderboardRoute(board: .cabals, range: .oneHour).range == .all)
        #expect(LeaderboardRoute(board: .cabals, range: .oneWeek).range == .oneWeek)
    }
}
