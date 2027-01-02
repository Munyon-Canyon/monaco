enum GovernanceVoteJourneySteps {
    static let id = "governance/vote"
    static let version = 11

    static let s1p1 = JourneyStep(
        id: "S1.1",
        name: "tap the Home tab",
        actor: "A",
        seconds: 15,
        copy: ["Your vote", "Yes", "No"]
    )
    static let s1p2 = JourneyStep(
        id: "S1.2",
        name: "tap the card's row (home-vote-open-<proposalID>)",
        actor: "A",
        seconds: 15,
        copy: ["of treasury", "QA vote {QA.run}", "0 of 3 voted", " left", "Remind me at close"]
    )
    static let s1p3 = JourneyStep(
        id: "S1.3",
        name: "tap proposal-vote-yes, and let go before 0.6 s",
        actor: "A",
        seconds: 15,
        copy: []
    )
    static let s1p4 = JourneyStep(
        id: "S1.4",
        name: "tap proposal-vote-yes, then voted-sheet-skip",
        actor: "A",
        seconds: 10,
        copy: [
            "You voted yes",
            "Skip",
            "Voted Yes. 1st of 3.",
            "Undo",
            "You voted Yes. 1 yes, 0 no.",
            "1 of 3 voted",
            "Hear how votes end?",
            "Not now",
        ]
    )
    static let s1p5 = JourneyStep(
        id: "S1.5",
        name: "tap proposal-change-vote Change, then proposal-vote-no, then",
        actor: "A",
        seconds: 10,
        copy: ["You voted No. 0 yes, 1 no.", "Changed to No.", "You voted Yes. 1 yes, 0 no.", "Changed to Yes."]
    )
    static let s1p6 = JourneyStep(
        id: "S1.6",
        name: "open the cabal the Cabals tab, then the cabal named",
        actor: "B",
        seconds: 15,
        copy: ["1 of 3 voted", " left"]
    )
    static let s1p7 = JourneyStep(
        id: "S1.7",
        name: "pick and hold proposal-vote-no, then voted-sheet-skip, then",
        actor: "B",
        seconds: 10,
        copy: [
            "You voted no",
            "Skip",
            "You voted No. 1 yes, 1 no.",
            "Voted No. 2nd of 3.",
            "Undo",
            "Vote undone.",
            "1 of 3 voted",
        ]
    )
    static let s1p8 = JourneyStep(
        id: "S1.8",
        name: "pick and hold proposal-vote-yes",
        actor: "B",
        seconds: 10,
        copy: ["Voted Yes. Passed 2–0.", "Passed", "2 of 3 voted", "Your vote decided it."]
    )
    static let s1p9 = JourneyStep(
        id: "S1.9",
        name: "relaunch the Home tab",
        actor: "A",
        seconds: 15,
        copy: ["Your vote"]
    )
    static let s2p1 = JourneyStep(
        id: "S2.1",
        name: "open the cabal the Cabals tab, then the cabal named",
        actor: "A",
        seconds: 15,
        copy: []
    )
    static let s2p2 = JourneyStep(
        id: "S2.2",
        name: "tap cabal-open-proposal-open-<proposalID>, the card's header",
        actor: "A",
        seconds: 15,
        copy: []
    )
    static let s2p3 = JourneyStep(
        id: "S2.3",
        name: "pick and hold proposal-vote-yes, then voted-sheet-skip",
        actor: "A",
        seconds: 10,
        copy: ["You voted yes", "Skip", "Voted Yes.", "Undo"]
    )
    static let s3p1 = JourneyStep(
        id: "S3.1",
        name: "tap the Home tab, then All proposals in the Your vote header",
        actor: "A",
        seconds: 15,
        copy: ["All proposals"]
    )
    static let s3p2 = JourneyStep(
        id: "S3.2",
        name: "tap the Closed segment (proposals-segment-closed)",
        actor: "A",
        seconds: 15,
        copy: ["Expired", "Failed"]
    )
    static let s4p1 = JourneyStep(
        id: "S4.1",
        name: "open the rule-on cabal's closed proposal from All proposals,",
        actor: "A",
        seconds: 15,
        copy: ["✓ 2", "1 ✕", "you"]
    )
    static let s4p2 = JourneyStep(
        id: "S4.2",
        name: "open the rule-off cabal's closed proposal",
        actor: "A",
        seconds: 15,
        copy: []
    )
}
