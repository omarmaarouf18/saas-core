package handlers

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/project/chat-service/internal/chat"
	"github.com/project/chat-service/internal/store"
	"github.com/project/shared/infra/handlerutil"
	"github.com/project/shared/infra/reviewerauth"
)

func (c *Chat) reviewerVerifier() reviewerauth.Verifier {
	return reviewerauth.Verifier{
		AuthServiceURL:           c.authServiceURL,
		InternalToken:            c.internalServiceToken,
		Client:                   c.authClient,
		AllowAuthorizationHeader: true,
	}
}

// verifyReviewerToken validates a reviewer token with auth-service (ADR-0021/ADR-0023).
//
// The reviewer must be able to answer tickets: they are in the chat as the
// ticket's staff side.
//
// Its callers try it on every token a chat user presents. Reviewer tokens are
// opaque, so a JWT is refused here without asking: auth-service would count it
// as a failed reviewer login from this service's address, and three of those
// lock every reviewer out of chat.
func (c *Chat) verifyReviewerToken(ctx context.Context, reviewerToken string) (*reviewerauth.Identity, error) {
	if strings.Count(reviewerToken, ".") == 2 {
		return nil, fmt.Errorf("%w: a user JWT is not a reviewer token", reviewerauth.ErrUnauthorized)
	}
	reviewer, err := c.reviewerVerifier().VerifyToken(ctx, reviewerToken)
	if err != nil {
		return nil, err
	}
	if !reviewer.Can(reviewerauth.TicketsReply) {
		return nil, fmt.Errorf("%w: this role does not answer tickets", reviewerauth.ErrUnauthorized)
	}
	return reviewer, nil
}

// authenticateReviewer validates that the inbound request contains valid X-Internal-Token
// and a reviewer token verified by auth-service (ADR-0021/ADR-0023).
func (c *Chat) authenticateReviewer(r *http.Request) (*reviewerauth.Identity, error) {
	return c.reviewerVerifier().Authenticate(r)
}

// requireReviewer authenticates the reviewer and checks that they may do what
// p covers (ADR-0033). When it returns false it has already answered the
// request.
func (c *Chat) requireReviewer(w http.ResponseWriter, r *http.Request, p reviewerauth.Permission) (*reviewerauth.Identity, bool) {
	reviewer, err := c.authenticateReviewer(r)
	if err != nil {
		writeReviewerAuthError(w, r, err)
		return nil, false
	}
	return reviewer, reviewerauth.Allow(w, r, "chat-service", *reviewer, p)
}

func writeReviewerAuthError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, reviewerauth.ErrUnavailable) {
		handlerutil.WriteSafeError(w, r, http.StatusServiceUnavailable, handlerutil.ErrCodeUnavailable, "Authentication service is temporarily unavailable. Please try again later.", err)
		return
	}
	handlerutil.WriteSafeError(w, r, http.StatusUnauthorized, handlerutil.ErrCodeUnauthorized, "unauthorized", err)
}

// AdminListTicketsResponse is the JSON response for GET /admin/tickets.
type AdminListTicketsResponse struct {
	Tickets []store.ComplaintTicket `json:"tickets"`
	Total   int                     `json:"total"`
	Page    int                     `json:"page"`
	Limit   int                     `json:"limit"`
}

// AdminResolveTicketRequest is the JSON body for POST /admin/tickets/resolve.
type AdminResolveTicketRequest struct {
	TicketID       string `json:"ticket_id"`
	ResolutionNote string `json:"resolution_note"` // Mandatory (1-1000 characters)
}

// AdminListTickets lists support tickets across all users with status/search filters and pagination (ADR-0023).
// GET /chat/admin/tickets & GET /admin/tickets
func (c *Chat) AdminListTickets(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	reviewer, ok := c.requireReviewer(w, r, reviewerauth.TicketsView)
	if !ok {
		return
	}

	ctx := r.Context()
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	search := strings.TrimSpace(r.URL.Query().Get("search"))

	page, limit := handlerutil.ParsePaginationParams(r, 20, 100)

	tickets, total, err := c.store.ListTickets(ctx, status, search, page, limit)
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to list tickets", err)
		return
	}

	handlerutil.ShipSecurityEvent(ctx, "ADMIN_TICKETS_LISTED", "chat-service", reviewer.ID, "", fmt.Sprintf("listed %d tickets (total=%d, status=%s, page=%d)", len(tickets), total, status, page), handlerutil.GetClientIP(r))

	writeJSON(w, http.StatusOK, AdminListTicketsResponse{
		Tickets: tickets,
		Total:   int(total),
		Page:    int(page),
		Limit:   int(limit),
	})
}

// dispatchTicketResolvedNotification posts an internal customer notification to notification-service.
func (c *Chat) dispatchTicketResolvedNotification(ctx context.Context, ticket *store.ComplaintTicket, resolutionNote string) (bool, string) {
	if ticket == nil || ticket.CustomerID == "" {
		return false, "missing customer ID"
	}

	notificationURL := c.notificationServiceURL
	if notificationURL == "" {
		notificationURL = "http://notification-service:3004"
	}
	sendURL := strings.TrimSuffix(notificationURL, "/") + "/notifications/send"

	payload := map[string]any{
		"type":    "ticket_resolved",
		"global":  true,
		"user_id": ticket.CustomerID,
		"title":   "Support Ticket Resolved",
		"body":    fmt.Sprintf("Your ticket (%s) has been resolved: %s", ticket.ID, resolutionNote),
		// PUSH-L10N: notification-service AR/EN push templates.
		"params": map[string]string{"ticket_id": ticket.ID, "note": resolutionNote},
	}

	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		log.Printf("[ADMIN-TICKET-NOTIFY] Failed to marshal notification payload for ticket %s: %v", ticket.ID, err)
		return false, err.Error()
	}

	reqCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// #nosec G704 // internal service URL
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, sendURL, bytes.NewReader(bodyBytes))
	if err != nil {
		log.Printf("[ADMIN-TICKET-NOTIFY] Failed to build notification request for ticket %s: %v", ticket.ID, err)
		return false, err.Error()
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Internal-Token", c.internalServiceToken)

	var resp *http.Response
	if c.notificationClient != nil {
		resp, err = c.notificationClient.Do(req)
	} else {
		resp, err = http.DefaultClient.Do(req)
	}
	if err != nil {
		log.Printf("[ADMIN-TICKET-NOTIFY] Failed to dispatch notification for ticket %s to user %s: %v", ticket.ID, ticket.CustomerID, err)
		return false, err.Error()
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		log.Printf("[ADMIN-TICKET-NOTIFY] notification-service returned status %d for ticket %s", resp.StatusCode, ticket.ID)
		return false, fmt.Sprintf("notification-service returned status %d", resp.StatusCode)
	}

	return true, ""
}

// sanitizeNotifyError keeps the outage status signal (an HTTP status code
// is safe to expose) while replacing transport/marshal internals with a
// stable generic. The reviewer console distinguishes outages by status.
func sanitizeNotifyError(notifyErr string) string {
	if strings.HasPrefix(notifyErr, "notification-service returned status ") {
		return notifyErr
	}
	if m := upstreamStatusPattern.FindStringSubmatch(notifyErr); m != nil {
		return fmt.Sprintf("failed to notify customer: upstream status %s", m[1])
	}
	return "failed to notify customer"
}

var upstreamStatusPattern = regexp.MustCompile(`HTTP status (\d{3})`)

// AdminResolveTicket marks a ticket as resolved with mandatory notes (ADR-0023),
// Without TicketsManage only a ticket assigned to them can be resolved. It
// persists a system resolution chat message to the ticket channel, and dispatches a customer notification.
// POST /chat/admin/tickets/resolve & POST /admin/tickets/resolve
func (c *Chat) AdminResolveTicket(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	reviewer, ok := c.requireReviewer(w, r, reviewerauth.TicketsReply)
	if !ok {
		return
	}

	var req AdminResolveTicketRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusBadRequest, handlerutil.ErrCodeInvalidJSON, "invalid request body", err)
		return
	}

	ticketID := strings.TrimSpace(req.TicketID)
	if ticketID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "ticket_id is required"})
		return
	}

	note := strings.TrimSpace(req.ResolutionNote)
	if len(note) < 1 || len(note) > 1000 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "resolution_note is required (1-1000 characters)"})
		return
	}

	ctx := r.Context()
	resolve := c.store.AdminResolveTicket
	if !reviewer.Can(reviewerauth.TicketsManage) {
		resolve = c.store.AdminResolveOwnTicket
	}
	ticket, err := resolve(ctx, ticketID, note, reviewer.ID)
	if err != nil {
		if errors.Is(err, store.ErrTicketNotOwn) {
			reviewerauth.Allow(w, r, "chat-service", *reviewer, reviewerauth.TicketsManage)
			return
		}
		if strings.Contains(err.Error(), "already resolved") || strings.Contains(err.Error(), "concurrently modified") {
			handlerutil.WriteSafeError(w, r, http.StatusConflict, handlerutil.ErrCodeConflict, "ticket is already resolved or concurrently modified", err)
			return
		}
		if strings.Contains(err.Error(), "not found") {
			handlerutil.WriteSafeError(w, r, http.StatusNotFound, "not_found", "ticket not found", err)
			return
		}
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "internal server error", err)
		return
	}

	// 1. Persist system chat message into the ticket channel
	chatMsg := &chat.Message{
		Channel:        "ticket:" + ticket.ID,
		SenderID:       "system:support",
		SenderUsername: "Support Team",
		Content:        fmt.Sprintf("Ticket resolved: %s", note),
		Type:           "ticket_resolution",
	}
	if err := c.store.PersistMessage(ctx, chatMsg); err != nil {
		log.Printf("[ADMIN-TICKET] Failed to persist resolution chat message for ticket %s: %v", ticket.ID, err)
	} else if c.hub != nil {
		select {
		case c.hub.Broadcast <- chatMsg:
		default:
		}
	}

	// 2. Dispatch customer notification via notification-service
	notified, notifyErr := c.dispatchTicketResolvedNotification(ctx, ticket, note)

	handlerutil.ShipSecurityEvent(ctx, "ADMIN_TICKET_RESOLVED", "chat-service", reviewer.ID, ticket.CustomerID, fmt.Sprintf("resolved ticket %s (customer=%s, note=%s, notified=%t)", ticket.ID, ticket.CustomerID, note, notified), handlerutil.GetClientIP(r))
	c.recordAdminAudit(r, reviewer.ID, auditTicketResolve, "ticket", ticket.ID, note, fmt.Sprintf("customer=%s notified=%t", ticket.CustomerID, notified))

	respData := map[string]any{
		"message":           "ticket resolved successfully",
		"ticket":            ticket,
		"customer_notified": notified,
	}
	if !notified && notifyErr != "" {
		respData["notify_error"] = sanitizeNotifyError(notifyErr)
	}

	writeJSON(w, http.StatusOK, respData)
}

// dispatchTicketAcceptedNotification posts an internal customer notification to notification-service.
func (c *Chat) dispatchTicketAcceptedNotification(ctx context.Context, ticket *store.ComplaintTicket, reviewerName string) (bool, string) {
	if ticket == nil || ticket.CustomerID == "" {
		return false, "missing customer ID"
	}

	notificationURL := c.notificationServiceURL
	if notificationURL == "" {
		notificationURL = "http://notification-service:3004"
	}
	sendURL := strings.TrimSuffix(notificationURL, "/") + "/notifications/send"

	agentName := "A support agent"
	// PUSH-L10N: notification-service AR/EN push templates.
	params := map[string]string{"ticket_id": ticket.ID, "variant": "anonymous"}
	if reviewerName != "" {
		agentName = reviewerName
		params = map[string]string{"ticket_id": ticket.ID, "agent_name": reviewerName}
	}

	payload := map[string]any{
		"type":    "ticket_assigned",
		"global":  true,
		"user_id": ticket.CustomerID,
		"title":   "Support Agent Assigned",
		"body":    fmt.Sprintf("%s has joined your ticket (%s)", agentName, ticket.ID),
		"params":  params,
	}

	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		// #nosec G706 //nolint:gosec -- ticket.ID is internal DB UUID, log injection not possible
		log.Printf("[ADMIN-TICKET-NOTIFY] Failed to marshal accept notification payload for ticket %s: %v", ticket.ID, err)
		return false, err.Error()
	}

	reqCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// #nosec G704 // internal service URL
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, sendURL, bytes.NewReader(bodyBytes))
	if err != nil {
		// #nosec G706 //nolint:gosec -- ticket.ID is internal DB UUID, log injection not possible
		log.Printf("[ADMIN-TICKET-NOTIFY] Failed to build accept notification request for ticket %s: %v", ticket.ID, err)
		return false, err.Error()
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Internal-Token", c.internalServiceToken)

	var resp *http.Response
	if c.notificationClient != nil {
		resp, err = c.notificationClient.Do(req)
	} else {
		resp, err = http.DefaultClient.Do(req)
	}
	if err != nil {
		// #nosec G706 //nolint:gosec -- ticket.ID and CustomerID are internal DB UUIDs, log injection not possible
		log.Printf("[ADMIN-TICKET-NOTIFY] Failed to dispatch accept notification for ticket %s to user %s: %v", ticket.ID, ticket.CustomerID, err)
		return false, err.Error()
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		// #nosec G706 //nolint:gosec -- ticket.ID is internal DB UUID, log injection not possible
		log.Printf("[ADMIN-TICKET-NOTIFY] notification-service returned status %d for ticket %s", resp.StatusCode, ticket.ID)
		return false, fmt.Sprintf("notification-service returned status %d", resp.StatusCode)
	}

	return true, ""
}

// AdminAcceptTicket transitions a pending ticket to assigned under the accepting reviewer's identity.
// POST /chat/admin/tickets/accept & POST /admin/tickets/accept
func (c *Chat) AdminAcceptTicket(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	reviewer, ok := c.requireReviewer(w, r, reviewerauth.TicketsReply)
	if !ok {
		return
	}

	var req struct {
		TicketID string `json:"ticket_id"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req)
	}
	ticketID := strings.TrimSpace(req.TicketID)

	if ticketID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "ticket_id is required"})
		return
	}

	ctx := r.Context()
	ticket, err := c.store.AdminAcceptTicket(ctx, ticketID, reviewer.ID)
	if err != nil {
		if strings.Contains(err.Error(), "already assigned") || strings.Contains(err.Error(), "already resolved") || strings.Contains(err.Error(), "not in pending") {
			handlerutil.WriteSafeError(w, r, http.StatusConflict, handlerutil.ErrCodeConflict, "ticket is already assigned, resolved, or not in pending status", err)
			return
		}
		if strings.Contains(err.Error(), "not found") {
			handlerutil.WriteSafeError(w, r, http.StatusNotFound, "not_found", "ticket not found", err)
			return
		}
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "internal server error", err)
		return
	}

	// 1. Persist system chat message into the ticket channel
	chatMsg := &chat.Message{
		Channel:        "ticket:" + ticket.ID,
		SenderID:       "system:support",
		SenderUsername: "Support Team",
		Content:        "A support agent has joined your ticket",
		Type:           "system",
	}
	if err := c.store.PersistMessage(ctx, chatMsg); err != nil {
		// #nosec G706 //nolint:gosec -- ticket.ID is internal DB UUID, log injection not possible
		log.Printf("[ADMIN-TICKET] Failed to persist accept chat message for ticket %s: %v", ticket.ID, err)
	} else if c.hub != nil {
		select {
		case c.hub.Broadcast <- chatMsg:
		default:
		}
	}

	// 2. Dispatch customer notification via notification-service
	notified, notifyErr := c.dispatchTicketAcceptedNotification(ctx, ticket, reviewer.Name)

	handlerutil.ShipSecurityEvent(ctx, "ADMIN_TICKET_ACCEPTED", "chat-service", reviewer.ID, ticket.CustomerID, fmt.Sprintf("accepted ticket %s (customer=%s, reviewer=%s, notified=%t)", ticket.ID, ticket.CustomerID, reviewer.ID, notified), handlerutil.GetClientIP(r))
	c.recordAdminAudit(r, reviewer.ID, auditTicketAccept, "ticket", ticket.ID, "", fmt.Sprintf("customer=%s notified=%t", ticket.CustomerID, notified))

	respData := map[string]any{
		"message":           "ticket accepted successfully",
		"ticket":            ticket,
		"customer_notified": notified,
	}
	if !notified && notifyErr != "" {
		respData["notify_error"] = sanitizeNotifyError(notifyErr)
	}

	writeJSON(w, http.StatusOK, respData)
}

// GetInternalOverviewStats returns ticket counts for admin console aggregation.
// GET /chat/internal/overview-stats
func (c *Chat) GetInternalOverviewStats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	internalToken := r.Header.Get("X-Internal-Token")
	if c.internalServiceToken == "" || subtle.ConstantTimeCompare([]byte(internalToken), []byte(c.internalServiceToken)) != 1 {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized internal token"})
		return
	}

	openTickets, assignedTickets, err := c.store.GetTicketOverviewStats(r.Context())
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to get ticket overview stats", err)
		return
	}

	stats, err := c.store.TicketTrends(r.Context(), time.Now().UTC())
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to get ticket overview stats", err)
		return
	}
	stats["open_tickets"] = openTickets
	stats["assigned_tickets"] = assignedTickets
	writeJSON(w, http.StatusOK, stats)
}
