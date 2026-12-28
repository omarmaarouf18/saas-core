package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/project/chat-service/internal/chat"
	"github.com/project/chat-service/internal/store"
	"github.com/project/shared/infra/handlerutil"
	"github.com/project/shared/infra/jwtutil"
	"github.com/project/shared/infra/reviewerauth"
)

// AdminTransferTicketRequest is the JSON body for POST /admin/tickets/transfer.
type AdminTransferTicketRequest struct {
	TicketID   string `json:"ticket_id"`
	AssigneeID string `json:"assignee_id"`
	Reason     string `json:"reason"` // Mandatory (1-1000 characters)
}

// AdminTransferTicket gives an open ticket to a staff member, the caller
// included. Managers only (ADR-0033). The customer is told that someone
// joined; the reason is only in the audit log.
// POST /chat/admin/tickets/transfer & POST /admin/tickets/transfer
func (c *Chat) AdminTransferTicket(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	reviewer, ok := c.requireReviewer(w, r, reviewerauth.TicketsManage)
	if !ok {
		return
	}

	var req AdminTransferTicketRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusBadRequest, handlerutil.ErrCodeInvalidJSON, "invalid request body", err)
		return
	}
	ticketID, assigneeID, reason := strings.TrimSpace(req.TicketID), strings.TrimSpace(req.AssigneeID), strings.TrimSpace(req.Reason)
	if ticketID == "" {
		writeTransferError(w, http.StatusBadRequest, "invalid_ticket", "ticket_id is required")
		return
	}
	if n := utf8.RuneCountInString(reason); n == 0 || n > 1000 {
		writeTransferError(w, http.StatusBadRequest, "invalid_reason", "reason is required (1-1000 characters)")
		return
	}
	assignee, err := c.reviewerVerifier().FindStaff(r, assigneeID)
	if errors.Is(err, reviewerauth.ErrNoSuchStaff) {
		writeTransferError(w, http.StatusBadRequest, "invalid_assignee", "assignee_id must be a staff member who can sign in")
		return
	}
	if err != nil {
		writeReviewerAuthError(w, r, err)
		return
	}

	ctx := r.Context()
	ticket, previous, err := c.store.AdminTransferTicket(ctx, ticketID, assignee.ID)
	switch {
	case errors.Is(err, store.ErrTicketNotFound):
		writeTransferError(w, http.StatusNotFound, "not_found", "ticket not found")
		return
	case errors.Is(err, store.ErrTicketAlreadyResolved):
		writeTransferError(w, http.StatusConflict, "already_resolved", "the ticket is already resolved")
		return
	case errors.Is(err, store.ErrTicketSameAssignee):
		writeTransferError(w, http.StatusConflict, "same_assignee", "the ticket is already assigned to this staff member")
		return
	case err != nil:
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "internal server error", err)
		return
	}

	// An open socket keeps receiving a channel it once joined, so the previous
	// assignee's sockets are closed. The console reconnects, and is then
	// refused this ticket.
	if previous != "" {
		if err := jwtutil.DisconnectUser(previous); err != nil {
			log.Printf("[ADMIN-TICKET] could not close the previous assignee's chat after a transfer: %v", err)
		}
	}

	joined := "A support agent has joined your ticket"
	if previous != "" {
		joined = "Another support agent is now handling your ticket"
	}
	chatMsg := &chat.Message{
		Channel:        "ticket:" + ticket.ID,
		SenderID:       "system:support",
		SenderUsername: "Support Team",
		Content:        joined,
		Type:           "system",
	}
	if err := c.store.PersistMessage(ctx, chatMsg); err != nil {
		log.Printf("[ADMIN-TICKET] Failed to persist transfer chat message: %v", err)
	} else if c.hub != nil {
		select {
		case c.hub.Broadcast <- chatMsg:
		default:
		}
	}

	notified, notifyErr := c.dispatchTicketAcceptedNotification(ctx, ticket, assignee.Name)

	details := fmt.Sprintf("to=%s from=%s customer=%s notified=%t", assignee.ID, previous, ticket.CustomerID, notified)
	handlerutil.ShipSecurityEvent(ctx, "ADMIN_TICKET_TRANSFERRED", "chat-service", reviewer.ID, ticket.CustomerID, "ticket="+ticket.ID+" "+details, handlerutil.GetClientIP(r))
	c.recordAdminAudit(r, reviewer.ID, auditTicketTransfer, "ticket", ticket.ID, reason, details)

	resp := map[string]any{
		"message":           "ticket transferred successfully",
		"ticket":            ticket,
		"assignee":          assignee,
		"customer_notified": notified,
	}
	if !notified && notifyErr != "" {
		resp["notify_error"] = sanitizeNotifyError(notifyErr)
	}
	writeJSON(w, http.StatusOK, resp)
}

func writeTransferError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]string{"error": code, "code": code, "message": message})
}
