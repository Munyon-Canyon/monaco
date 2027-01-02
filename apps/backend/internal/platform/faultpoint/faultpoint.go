package faultpoint

type Point string

const (
	AfterCreate      Point = "after-create"
	AfterSign        Point = "after-sign"
	AfterBroadcast   Point = "after-broadcast"
	AfterExecute     Point = "after-execute"
	BeforeCommit     Point = "before-commit"
	AfterPublish     Point = "after-publish"
	AfterSellRequest Point = "after-sell-request"
	AfterSellConfirm Point = "after-sell-confirm"
)
