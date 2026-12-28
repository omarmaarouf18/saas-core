package reviewerauth

import (
	"fmt"
	"slices"
)

// Permission is one thing a reviewer can see or do in the console. Every admin
// endpoint names the one it takes.
type Permission string

// SignedIn is held by everyone who can sign in. It covers only what is the
// reviewer's own, such as their requests and their audit records.
const SignedIn Permission = ""

// What an admin can put in a custom role.
const (
	AccountsView      Permission = "accounts.view"
	ContactView       Permission = "contact.view" // full phones and saved addresses
	DocumentsView     Permission = "documents.view"
	MoneyView         Permission = "money.view" // wallets and payout requests, accounts masked
	JobsView          Permission = "jobs.view"
	JobsRevealPhones  Permission = "jobs.reveal_phones" // one job at a time, with a reason
	JobsCancel        Permission = "jobs.cancel"        // while no courier has taken the job
	TicketsView       Permission = "tickets.view"
	TicketsReply      Permission = "tickets.reply"  // accept, reply, resolve their own
	TicketsManage     Permission = "tickets.manage" // transfer, resolve any
	ServicesView      Permission = "services.view"
	DisputesView      Permission = "disputes.view"
	SubscriptionsView Permission = "subscriptions.view"
	NotificationsView Permission = "notifications.view"
	ApprovalsRequest  Permission = "approvals.request" // ask management for an action
)

// The critical ones. No custom role can hold them (ADR-0033).
const (
	AccountsStop           Permission = "accounts.stop" // suspend, reactivate
	DocumentsDecide        Permission = "documents.decide"
	JobsCancelActive       Permission = "jobs.cancel_active" // with a courier
	DisputesDecide         Permission = "disputes.decide"    // stuck COD jobs included
	SubscriptionsDecide    Permission = "subscriptions.decide"
	ServicesModerate       Permission = "services.moderate"
	PayoutsDecide          Permission = "payouts.decide"
	PayoutsReveal          Permission = "payouts.reveal"
	NotificationsSend      Permission = "notifications.send"      // one user or tenant
	NotificationsBroadcast Permission = "notifications.broadcast" // a role or everyone
	ApprovalsDecide        Permission = "approvals.decide"
	ApprovalsDecideAdmin   Permission = "approvals.decide_admin" // those between admins
	AuditAll               Permission = "audit.view_all"
	VersionsManage         Permission = "versions.manage"
	TeamManage             Permission = "team.manage" // staff, tokens and roles
)

// Rule says who may hold a permission.
type Rule struct {
	Permission Permission `json:"permission"`
	// Level is the lowest level that has it.
	Level Role `json:"level"`
	// Critical keeps it out of every custom role.
	Critical bool `json:"critical"`
	// Needs are the permissions it is useless without. They are never added
	// silently: a role that lacks them is refused.
	Needs []Permission `json:"needs,omitempty"`
}

// rules is the only place that says who sees and does what. To move something
// to another level, or in or out of reach of the custom roles, change its line.
var rules = []Rule{
	{Permission: AccountsView, Level: RoleSupport},
	{Permission: ContactView, Level: RoleManager},
	{Permission: DocumentsView, Level: RoleManager},
	{Permission: MoneyView, Level: RoleManager},
	{Permission: JobsView, Level: RoleSupport},
	{Permission: JobsRevealPhones, Level: RoleSupport, Needs: []Permission{JobsView}},
	{Permission: JobsCancel, Level: RoleSupport, Needs: []Permission{JobsView}},
	{Permission: TicketsView, Level: RoleSupport},
	{Permission: TicketsReply, Level: RoleSupport, Needs: []Permission{TicketsView}},
	{Permission: TicketsManage, Level: RoleManager, Needs: []Permission{TicketsView}},
	{Permission: ServicesView, Level: RoleSupport},
	{Permission: DisputesView, Level: RoleSupport},
	{Permission: SubscriptionsView, Level: RoleSupport},
	{Permission: NotificationsView, Level: RoleManager},
	{Permission: ApprovalsRequest, Level: RoleSupport},

	{Permission: AccountsStop, Level: RoleManager, Critical: true},
	{Permission: DocumentsDecide, Level: RoleManager, Critical: true},
	{Permission: JobsCancelActive, Level: RoleManager, Critical: true},
	{Permission: DisputesDecide, Level: RoleManager, Critical: true},
	{Permission: SubscriptionsDecide, Level: RoleManager, Critical: true},
	{Permission: ServicesModerate, Level: RoleManager, Critical: true},
	{Permission: PayoutsDecide, Level: RoleManager, Critical: true},
	{Permission: PayoutsReveal, Level: RoleAdmin, Critical: true},
	{Permission: NotificationsSend, Level: RoleManager, Critical: true},
	{Permission: NotificationsBroadcast, Level: RoleAdmin, Critical: true},
	{Permission: ApprovalsDecide, Level: RoleManager, Critical: true},
	{Permission: ApprovalsDecideAdmin, Level: RoleAdmin, Critical: true},
	{Permission: AuditAll, Level: RoleAdmin, Critical: true},
	{Permission: VersionsManage, Level: RoleAdmin, Critical: true},
	{Permission: TeamManage, Level: RoleAdmin, Critical: true},
}

var ruleOf = func() map[Permission]Rule {
	m := make(map[Permission]Rule, len(rules))
	for _, r := range rules {
		m[r.Permission] = r
	}
	return m
}()

// Rules returns every permission with its rule, in the order the console shows
// them.
func Rules() []Rule {
	return slices.Clone(rules)
}

// Level returns the lowest level that has p. A permission that is not in the
// table takes an admin.
func (p Permission) Level() Role {
	if p == SignedIn {
		return RoleSupport
	}
	if rule, ok := ruleOf[p]; ok {
		return rule.Level
	}
	return RoleAdmin
}

// Can reports whether i may do what p covers. A custom role never can when p is
// critical or unknown, even if it is stored that way.
func (i Identity) Can(p Permission) bool {
	if p == SignedIn {
		return true
	}
	if i.Role == RoleCustom {
		rule, known := ruleOf[p]
		return known && !rule.Critical && slices.Contains(i.Permissions, p)
	}
	return i.Role.AtLeast(p.Level())
}

// Granted lists what i can do, never nil.
func (i Identity) Granted() []Permission {
	granted := []Permission{}
	for _, rule := range rules {
		if i.Can(rule.Permission) {
			granted = append(granted, rule.Permission)
		}
	}
	return granted
}

// Hidden returns those of ps that i lacks, never nil. An answer that leaves
// something out names it this way.
func (i Identity) Hidden(ps ...Permission) []Permission {
	hidden := []Permission{}
	for _, p := range ps {
		if !i.Can(p) {
			hidden = append(hidden, p)
		}
	}
	return hidden
}

// CheckCustomRole returns why an admin cannot make a role of ps, or nil.
func CheckCustomRole(ps []Permission) error {
	if len(ps) == 0 {
		return fmt.Errorf("a role needs at least one permission")
	}
	for n, p := range ps {
		rule, known := ruleOf[p]
		switch {
		case !known:
			return fmt.Errorf("unknown permission %q", p)
		case rule.Critical:
			return fmt.Errorf("%s is critical and cannot be in a custom role", p)
		case slices.Contains(ps[:n], p):
			return fmt.Errorf("%s is repeated", p)
		}
		for _, need := range rule.Needs {
			if !slices.Contains(ps, need) {
				return fmt.Errorf("%s needs %s too", p, need)
			}
		}
	}
	return nil
}
