package handler

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"

	"briefbot/internal/briefbot"
)

type AnalyzeResponse struct {
	Error           string             `json:"error,omitempty"`
	Language        string             `json:"language"`
	LetterType      string             `json:"letterType"`
	Deadline        *briefbot.Deadline `json:"deadline,omitempty"`
	WhatItMeans     string             `json:"whatItMeans"`
	Deadlines       string             `json:"deadlines"`
	ActionsNeeded   string             `json:"actionsNeeded"`
	DocumentsNeeded string             `json:"documentsNeeded"`
	GermanReply     string             `json:"germanReply"`
	FullExplanation string             `json:"fullExplanation"`
	WhereToGo       string             `json:"whereToGo"`
	RawResult       string             `json:"rawResult"`
}

func writeJSON(w http.ResponseWriter, status int, payload interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(payload)
}

// Handler is the Vercel Go entrypoint for POST /api/analyze
func Handler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")

	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, AnalyzeResponse{Error: "Use POST"})
		return
	}

	apiKey := os.Getenv("GROQ_API_KEY")
	if apiKey == "" {
		writeJSON(w, http.StatusInternalServerError, AnalyzeResponse{Error: "Server is missing GROQ_API_KEY. Set it in Vercel project settings."})
		return
	}

	var letter string
	var preferredLanguage string

	contentType := r.Header.Get("Content-Type")

	if strings.HasPrefix(contentType, "multipart/form-data") {
		// PDF upload path
		if err := r.ParseMultipartForm(10 << 20); err != nil { // 10 MB limit
			writeJSON(w, http.StatusBadRequest, AnalyzeResponse{Error: "Could not read the upload. Try a smaller PDF (max 10MB)."})
			return
		}
		preferredLanguage = strings.TrimSpace(r.FormValue("language"))

		file, _, err := r.FormFile("pdf")
		if err != nil {
			writeJSON(w, http.StatusBadRequest, AnalyzeResponse{Error: "No PDF file found in upload."})
			return
		}
		defer file.Close()

		tmpFile, err := os.CreateTemp("/tmp", "briefbot-*.pdf")
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, AnalyzeResponse{Error: "Could not process PDF on server."})
			return
		}
		defer os.Remove(tmpFile.Name())
		defer tmpFile.Close()

		if _, err := io.Copy(tmpFile, file); err != nil {
			writeJSON(w, http.StatusInternalServerError, AnalyzeResponse{Error: "Could not save uploaded PDF."})
			return
		}

		text, err := briefbot.ReadPDF(tmpFile.Name())
		if err != nil {
			writeJSON(w, http.StatusBadRequest, AnalyzeResponse{Error: "Could not read text from this PDF: " + err.Error()})
			return
		}
		letter = text
	} else {
		// JSON text path
		var body struct {
			Letter   string `json:"letter"`
			Language string `json:"language"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, AnalyzeResponse{Error: "Invalid request body."})
			return
		}
		letter = body.Letter
		preferredLanguage = strings.TrimSpace(body.Language)
	}

	letter = strings.TrimSpace(letter)
	if letter == "" {
		writeJSON(w, http.StatusBadRequest, AnalyzeResponse{Error: "No letter text found. Paste text or upload a readable PDF."})
		return
	}

	language := preferredLanguage
	if language == "" {
		language = briefbot.DetectLanguage(apiKey, letter)
	}

	letterType := briefbot.DetectLetterType(apiKey, letter)
	deadline := briefbot.ExtractDeadline(apiKey, letter, letterType)

	webInfo := briefbot.WebSearch(letterType + " Berlin required documents")

	result, err := briefbot.AnalyzeLetter(apiKey, letter+"\n\nAdditional context from official sources: "+webInfo, language, letterType)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, AnalyzeResponse{Error: "Analysis failed: " + err.Error()})
		return
	}

	resp := AnalyzeResponse{
		Language:        language,
		LetterType:      letterType,
		Deadline:        deadline,
		WhatItMeans:     extractSection(result, "WHAT THIS LETTER MEANS", "DEADLINES"),
		Deadlines:       extractSection(result, "DEADLINES", "WHAT YOU NEED TO DO"),
		ActionsNeeded:   extractSection(result, "WHAT YOU NEED TO DO", "DOCUMENTS NEEDED"),
		DocumentsNeeded: extractSection(result, "DOCUMENTS NEEDED", "FORMAL REPLY LETTER"),
		GermanReply:     briefbot.ExtractGermanReply(result),
		FullExplanation: extractSection(result, "FULL EXPLANATION", "WHERE TO GO"),
		WhereToGo:       extractSection(result, "WHERE TO GO", ""),
		RawResult:       result,
	}

	writeJSON(w, http.StatusOK, resp)
}

// extractSection pulls text between two header fragments (case-insensitive).
// If endMarker is empty, it returns everything after startMarker.
func extractSection(text, startMarker, endMarker string) string {
	lower := strings.ToLower(text)
	startIdx := strings.Index(lower, strings.ToLower(startMarker))
	if startIdx == -1 {
		return ""
	}
	// move past the marker itself and the next newline if present
	rest := text[startIdx+len(startMarker):]
	if nl := strings.Index(rest, "\n"); nl != -1 {
		rest = rest[nl+1:]
	}

	if endMarker == "" {
		return strings.TrimSpace(rest)
	}

	lowerRest := strings.ToLower(rest)
	endIdx := strings.Index(lowerRest, strings.ToLower(endMarker))
	if endIdx == -1 {
		return strings.TrimSpace(rest)
	}
	return strings.TrimSpace(rest[:endIdx])
}
