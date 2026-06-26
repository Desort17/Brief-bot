package handler

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"

	"briefbot/internal/briefbot"
)

type SendEmailRequest struct {
	ToEmail    string `json:"toEmail"`
	LetterType string `json:"letterType"`
	ReplyBody  string `json:"replyBody"`
}

type SendEmailResponse struct {
	Error   string `json:"error,omitempty"`
	Success bool   `json:"success"`
}

func writeEmailJSON(w http.ResponseWriter, status int, payload SendEmailResponse) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(payload)
}

// Handler is the Vercel Go entrypoint for POST /api/send-email
func Handler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")

	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}
	if r.Method != http.MethodPost {
		writeEmailJSON(w, http.StatusMethodNotAllowed, SendEmailResponse{Error: "Use POST"})
		return
	}

	fromEmail := os.Getenv("GMAIL_FROM_EMAIL")
	appPassword := os.Getenv("GMAIL_APP_PASSWORD")

	if fromEmail == "" || appPassword == "" {
		writeEmailJSON(w, http.StatusInternalServerError, SendEmailResponse{
			Error: "Email is not configured on the server. Set GMAIL_FROM_EMAIL and GMAIL_APP_PASSWORD in Vercel project settings.",
		})
		return
	}

	var body SendEmailRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeEmailJSON(w, http.StatusBadRequest, SendEmailResponse{Error: "Invalid request body."})
		return
	}

	toEmail := strings.TrimSpace(body.ToEmail)
	replyBody := strings.TrimSpace(body.ReplyBody)

	if toEmail == "" || replyBody == "" {
		writeEmailJSON(w, http.StatusBadRequest, SendEmailResponse{Error: "Missing recipient email or reply text."})
		return
	}

	subject := "Antwort auf Ihr Schreiben"
	if body.LetterType != "" {
		subject = "Antwort auf Ihr Schreiben - " + body.LetterType
	}

	if err := briefbot.SendEmail(fromEmail, appPassword, toEmail, subject, replyBody); err != nil {
		writeEmailJSON(w, http.StatusInternalServerError, SendEmailResponse{Error: "Email failed to send: " + err.Error()})
		return
	}

	writeEmailJSON(w, http.StatusOK, SendEmailResponse{Success: true})
}
