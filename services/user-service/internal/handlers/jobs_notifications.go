package handlers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"net/http"

	"github.com/project/user-service/internal/models"
)

func (u *UserService) sendJobOfferNotification(job *models.Job, employeeID string) {
	if job == nil || employeeID == "" {
		return
	}
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[USER] Recovered from panic in sendJobOfferNotification: %v", r)
			}
		}()

		payload := map[string]any{
			"type":      "job_offer",
			"tenant_id": job.OwnerID,
			"user_id":   employeeID,
			"job_id":    job.ID,
			"title":     "New Job Offer",
			"body":      fmt.Sprintf("You have an incoming job offer for job %s. Respond within 60 seconds.", job.ID),
			"roles":     []string{"employee"},
		}

		bodyBytes, err := json.Marshal(payload)
		if err != nil {
			return
		}

		notificationURL := u.notificationServiceURL
		if notificationURL == "" {
			notificationURL = "http://notification-service:3004"
		}
		url := fmt.Sprintf("%s/notifications/send", notificationURL)
		// #nosec G704 //nolint:gosec -- notificationURL is trusted internal config
		req, err := http.NewRequest("POST", url, bytes.NewReader(bodyBytes))
		if err != nil {
			return
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Internal-Token", u.internalServiceToken)

		if u.notificationClient != nil {
			resp, err := u.notificationClient.Do(req)
			if err == nil && resp != nil {
				_ = resp.Body.Close()
			}
		} else if u.httpClient != nil {
			resp, err := u.httpClient.Do(req)
			if err == nil && resp != nil {
				_ = resp.Body.Close()
			}
		}
	}()
}

func (u *UserService) broadcastCourierAccepted(job *models.Job, finalPrice float64, isNegotiable bool) {
	if job == nil || job.UserID == "" {
		return
	}
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[USER] Recovered from panic in broadcastCourierAccepted: %v", r)
			}
		}()

		title := "Courier Assigned"
		body := fmt.Sprintf("Your courier has accepted! Final fare: %s", formatEGP(finalPrice))
		params := map[string]string{"fare": moneyParam(finalPrice)}
		if isNegotiable {
			body = fmt.Sprintf("Your courier has accepted! Suggested fare: %s. Counter-offer review is now open.", formatEGP(finalPrice))
			params[notifVariantParam] = "negotiable"
		}

		payload := map[string]any{
			"type":      "job_accepted",
			"tenant_id": job.OwnerID,
			"user_id":   job.UserID,
			"job_id":    job.ID,
			"title":     title,
			"body":      body,
			"roles":     []string{"client", "user"},
			"params":    params,
		}

		bodyBytes, err := json.Marshal(payload)
		if err != nil {
			return
		}

		notificationURL := u.notificationServiceURL
		if notificationURL == "" {
			notificationURL = "http://notification-service:3004"
		}
		url := fmt.Sprintf("%s/notifications/send", notificationURL)
		// #nosec G704 //nolint:gosec -- notificationURL is trusted internal config
		req, err := http.NewRequest("POST", url, bytes.NewReader(bodyBytes))
		if err != nil {
			return
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Internal-Token", u.internalServiceToken)

		if u.notificationClient != nil {
			resp, err := u.notificationClient.Do(req)
			if err == nil && resp != nil {
				_ = resp.Body.Close()
			}
		} else if u.httpClient != nil {
			resp, err := u.httpClient.Do(req)
			if err == nil && resp != nil {
				_ = resp.Body.Close()
			}
		}
	}()
}

func (u *UserService) broadcastJobUnavailable(job *models.Job) {
	if job == nil || job.UserID == "" {
		return
	}
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[USER] Recovered from panic in broadcastJobUnavailable: %v", r)
			}
		}()

		payload := map[string]any{
			"type":      "job_unavailable",
			"tenant_id": job.OwnerID,
			"user_id":   job.UserID,
			"job_id":    job.ID,
			"title":     "All Couriers Busy",
			"body":      "All couriers in your area are currently busy. You can retry your booking anytime.",
			"roles":     []string{"client", "user"},
		}

		bodyBytes, err := json.Marshal(payload)
		if err != nil {
			return
		}

		notificationURL := u.notificationServiceURL
		if notificationURL == "" {
			notificationURL = "http://notification-service:3004"
		}
		url := fmt.Sprintf("%s/notifications/send", notificationURL)
		// #nosec G704 //nolint:gosec -- notificationURL is trusted internal config
		req, err := http.NewRequest("POST", url, bytes.NewReader(bodyBytes))
		if err != nil {
			return
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Internal-Token", u.internalServiceToken)

		if u.notificationClient != nil {
			resp, err := u.notificationClient.Do(req)
			if err == nil && resp != nil {
				_ = resp.Body.Close()
			}
		} else if u.httpClient != nil {
			resp, err := u.httpClient.Do(req)
			if err == nil && resp != nil {
				_ = resp.Body.Close()
			}
		}
	}()
}

func (u *UserService) notifyCustomerEscrowLockFailed(job *models.Job) {
	if job == nil || job.UserID == "" {
		return
	}
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[USER] Recovered from panic in notifyCustomerEscrowLockFailed: %v", r)
			}
		}()

		payload := map[string]any{
			"type":      "job_cancelled",
			"tenant_id": job.OwnerID,
			"user_id":   job.UserID,
			"job_id":    job.ID,
			"title":     "Booking Cancelled",
			"body":      "Your booking was cancelled because the service owner could not lock escrow funds.",
			"roles":     []string{"client", "user"},
			"params":    map[string]string{notifVariantParam: "escrow_failed"},
		}

		bodyBytes, err := json.Marshal(payload)
		if err != nil {
			return
		}

		notificationURL := u.notificationServiceURL
		if notificationURL == "" {
			notificationURL = "http://notification-service:3004"
		}
		url := fmt.Sprintf("%s/notifications/send", notificationURL)
		// #nosec G704 //nolint:gosec -- notificationURL is trusted internal config
		req, err := http.NewRequest("POST", url, bytes.NewReader(bodyBytes))
		if err != nil {
			return
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Internal-Token", u.internalServiceToken)

		if u.notificationClient != nil {
			resp, err := u.notificationClient.Do(req)
			if err == nil && resp != nil {
				_ = resp.Body.Close()
			}
		} else if u.httpClient != nil {
			resp, err := u.httpClient.Do(req)
			if err == nil && resp != nil {
				_ = resp.Body.Close()
			}
		}
	}()
}

func (u *UserService) broadcastJobAlert(job *models.Job, svc *models.Service) {
	if job == nil || job.EmployeeID == "" {
		return
	}

	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[USER] Recovered from panic in broadcastJobAlert: %v", r)
			}
		}()

		serviceName := "General Service"
		desc := fmt.Sprintf("Lat: %.4f, Lon: %.4f", job.Location.Latitude, job.Location.Longitude)
		if svc != nil {
			if svc.Name != "" {
				serviceName = svc.Name
			}
			if svc.Category != "" {
				desc = fmt.Sprintf("Category: %s (Lat: %.4f, Lon: %.4f)", svc.Category, job.Location.Latitude, job.Location.Longitude)
			}
		}

		payload := map[string]any{
			"tenant_id":    job.OwnerID,
			"job_id":       job.ID,
			"employee_id":  job.EmployeeID,
			"service_name": serviceName,
			"description":  desc,
		}

		bodyBytes, err := json.Marshal(payload)
		if err != nil {
			log.Printf("[USER] Job alert broadcast error (marshal) for job %s: %v", job.ID, err)
			return
		}

		broadcastURL := fmt.Sprintf("%s/notifications/broadcast/job-alert", u.notificationServiceURL)
		// #nosec G704 //nolint:gosec -- broadcastURL is constructed from internal service config
		req, err := http.NewRequest("POST", broadcastURL, bytes.NewReader(bodyBytes))
		if err != nil {
			log.Printf("[USER] Job alert broadcast error (request build) for job %s: %v", job.ID, err)
			return
		}

		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Internal-Token", u.internalServiceToken)

		resp, err := u.notificationClient.Do(req)
		if err != nil {
			log.Printf("[USER] Job alert broadcast error (call notification-service) for job %s: %v", job.ID, err)
			return
		}
		_ = resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			log.Printf("[USER] Job alert broadcast failed for job %s with status %d", job.ID, resp.StatusCode)
		}
	}()
}

// Stable job lifecycle event types sent as the notification `type` (the
// app routes on it; notification-service mirrors it as `event_type` for
// every notification that carries a job_id). There is no separate
// in-transit step: "picked up" (sub_status picked_up) is the on-the-way
// state, so job_in_transit is not emitted (BE-GAPS-FIX item 1).
const (
	JobEventBooked    = "job_booked"
	JobEventAccepted  = "job_accepted"
	JobEventPickedUp  = "job_picked_up"
	JobEventDelivered = "job_delivered"
	JobEventCancelled = "job_cancelled"
)

// notifyCancellationParty sends a fire-and-forget job notification to one
// recipient in one role pool (see notifyJobEvent).
func (u *UserService) notifyCancellationParty(job *models.Job, userID, role, notifType, title, body string, params map[string]string) {
	u.notifyJobEvent(job, userID, []string{role}, notifType, title, body, params)
}

// notifyOwnerJobBooked tells the owner a customer booked one of their
// services (BE-GAPS-FIX item 1).
func (u *UserService) notifyOwnerJobBooked(job *models.Job) {
	if job == nil {
		return
	}
	u.notifyJobEvent(job, job.OwnerID, []string{"owner"}, JobEventBooked,
		"New Booking", fmt.Sprintf("A customer booked job %s.", job.ID), nil)
}

// notifyCustomerJobDelivered tells the customer the courier completed the
// job (BE-GAPS-FIX item 1).
func (u *UserService) notifyCustomerJobDelivered(job *models.Job) {
	if job == nil {
		return
	}
	u.notifyJobEvent(job, job.UserID, []string{"client", "user"}, JobEventDelivered,
		"Delivered", fmt.Sprintf("Job %s was delivered.", job.ID), nil)
}

// notifyCustomerJobCancelled tells the customer their job was cancelled by
// someone else (owner, approved courier request, system). A customer who
// cancels their own job gets nothing (BE-GAPS-FIX item 1).
func (u *UserService) notifyCustomerJobCancelled(job *models.Job, actorID string) {
	if job == nil || actorID == job.UserID {
		return
	}
	u.notifyJobEvent(job, job.UserID, []string{"client", "user"}, JobEventCancelled,
		"Booking Cancelled", fmt.Sprintf("Job %s was cancelled.", job.ID), nil)
}

// notifyJobEvent sends a fire-and-forget job notification reusing the
// broadcastCourierAccepted POST /notifications/send shape (goroutine +
// panic guard + internal token). No new notification system. params are
// the named values of notification-service's AR/EN push templates
// (PUSH-L10N); title and body stay the English text for legacy apps.
func (u *UserService) notifyJobEvent(job *models.Job, userID string, roles []string, notifType, title, body string, params map[string]string) {
	if job == nil || userID == "" {
		return
	}
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[USER] Recovered from panic in notifyJobEvent: %v", r)
			}
		}()

		payload := map[string]any{
			"type":      notifType,
			"tenant_id": job.OwnerID,
			"user_id":   userID,
			"job_id":    job.ID,
			"title":     title,
			"body":      body,
			"roles":     roles,
		}
		if len(params) > 0 {
			payload["params"] = params
		}

		bodyBytes, err := json.Marshal(payload)
		if err != nil {
			return
		}

		notificationURL := u.notificationServiceURL
		if notificationURL == "" {
			notificationURL = "http://notification-service:3004"
		}
		url := fmt.Sprintf("%s/notifications/send", notificationURL)
		// #nosec G704 //nolint:gosec -- notificationURL is trusted internal config
		req, err := http.NewRequest("POST", url, bytes.NewReader(bodyBytes))
		if err != nil {
			return
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Internal-Token", u.internalServiceToken)

		if u.notificationClient != nil {
			resp, err := u.notificationClient.Do(req)
			if err == nil && resp != nil {
				_ = resp.Body.Close()
			}
		} else if u.httpClient != nil {
			resp, err := u.httpClient.Do(req)
			if err == nil && resp != nil {
				_ = resp.Body.Close()
			}
		}
	}()
}

func (u *UserService) notifyOwnerCancellationRequested(job *models.Job, employeeID, reason string) {
	u.notifyCancellationParty(job, job.OwnerID, "owner", "cancellation_requested",
		"Cancellation Requested",
		fmt.Sprintf("Courier %s requested cancellation of job %s: %s. Respond within 15 minutes.", employeeID, job.ID, reason),
		map[string]string{"reason": reason})
}

func (u *UserService) notifyEmployeeCancellationResolved(job *models.Job, employeeID, decision string) {
	// Callers pass "approved" / "declined" (RespondCancellation); the
	// approved text used to compare with "accept" and was never sent.
	approved := decision == "approved" || decision == "accept"
	body := fmt.Sprintf("Your cancellation request for job %s was declined by the business owner. You remain assigned.", job.ID)
	variant := "decline"
	if approved {
		body = fmt.Sprintf("Your cancellation request for job %s was approved by the business owner. The job has been cancelled.", job.ID)
		variant = "accept"
	}
	u.notifyCancellationParty(job, employeeID, "employee", "cancellation_resolved",
		"Cancellation Request "+decision, body, map[string]string{notifVariantParam: variant})
}

func (u *UserService) notifyOwnerCancellationExpired(job *models.Job, departedID string) {
	u.notifyCancellationParty(job, job.OwnerID, "owner", "cancellation_request_expired",
		"Cancellation Request Expired",
		fmt.Sprintf("The cancellation request window lapsed with no response; courier %s was unassigned and job %s returned to dispatch.", departedID, job.ID), nil)
}
