package briefbot

// This package holds the core BriefBot logic (Groq calls, PDF reading,
// language/letter-type detection, email sending). It's imported by the
// thin HTTP handlers in /api so each Vercel function stays small.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/ledongthuc/pdf"
	"gopkg.in/gomail.v2"
)

// ============================================
// Groq AI Call
// ============================================
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type GroqRequest struct {
	Model    string    `json:"model"`
	Messages []Message `json:"messages"`
}

type GroqResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

func CallGroq(apiKey, systemMsg, userMessage string) (string, error) {
	if apiKey == "" {
		return "", fmt.Errorf("GROQ_API_KEY is not set")
	}

	messages := []Message{
		{Role: "system", Content: systemMsg},
		{Role: "user", Content: userMessage},
	}

	reqBody := GroqRequest{
		Model:    "llama-3.3-70b-versatile",
		Messages: messages,
	}

	jsonBody, err := json.Marshal(reqBody)
	if err != nil {
		return "", err
	}

	req, err := http.NewRequest("POST", "https://api.groq.com/openai/v1/chat/completions", bytes.NewBuffer(jsonBody))
	if err != nil {
		return "", err
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiKey)

	client := &http.Client{Timeout: 25 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	var groqResp GroqResponse
	if err := json.Unmarshal(body, &groqResp); err != nil {
		return "", fmt.Errorf("groq unmarshal error: %v, raw: %s", err, string(body))
	}

	if len(groqResp.Choices) == 0 {
		return "", fmt.Errorf("groq returned no choices, raw response: %s", string(body))
	}

	return groqResp.Choices[0].Message.Content, nil
}

// ============================================
// Web Search (DuckDuckGo)
// ============================================
func WebSearch(query string) string {
	searchURL := "https://api.duckduckgo.com/?q=" + url.QueryEscape(query+" site:berlin.de OR site:jobcenter.digital OR site:bundesagentur.de") + "&format=json&no_html=1"

	client := &http.Client{Timeout: 8 * time.Second}
	resp, err := client.Get(searchURL)
	if err != nil {
		return "Could not search web at this time."
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "Could not read search results."
	}

	var result map[string]interface{}
	json.Unmarshal(body, &result)

	if abstract, ok := result["Abstract"].(string); ok && abstract != "" {
		return abstract
	}
	if answer, ok := result["Answer"].(string); ok && answer != "" {
		return answer
	}

	return fmt.Sprintf("Search performed for: %s\nRecommended official sources:\n- https://www.berlin.de/jobcenter\n- https://www.arbeitsagentur.de\n- https://www.bundesfinanzministerium.de", query)
}

// ============================================
// Auto Language Detection
// ============================================
func DetectLanguage(apiKey, text string) string {
	systemMsg := "You are a language detector. Respond with ONLY the language name in English. Nothing else. Just one word or two words max. Example: 'Hindi' or 'Arabic' or 'Turkish'"
	result, err := CallGroq(apiKey, systemMsg, "What language is this text written in? If it's English, respond with 'English': "+text)
	if err != nil {
		return "English"
	}
	return strings.TrimSpace(result)
}

// ============================================
// Deadline Extraction (returns value instead of appending to global state)
// ============================================
type Deadline struct {
	Date        string `json:"date"`
	Description string `json:"description"`
	LetterType  string `json:"letterType"`
}

func ExtractDeadline(apiKey, letter, letterType string) *Deadline {
	systemMsg := "Extract ONLY the deadline date from this German letter. Respond with ONLY the date in format DD.MM.YYYY. If no date found, respond with 'NO_DATE'"
	result, err := CallGroq(apiKey, systemMsg, letter)
	if err != nil {
		return nil
	}

	date := strings.TrimSpace(result)
	if date != "NO_DATE" && date != "" {
		return &Deadline{
			Date:        date,
			Description: "Submit required documents",
			LetterType:  letterType,
		}
	}
	return nil
}

// ============================================
// Letter Type Detector
// ============================================
func DetectLetterType(apiKey, letter string) string {
	systemMsg := "Identify the type of this German official letter. Respond with ONLY one of these: JOBCENTER, FINANZAMT, WOHNUNGSAMT, KRANKENVERSICHERUNG, AUSLAENDERBEHOERDE, OTHER"
	result, err := CallGroq(apiKey, systemMsg, letter)
	if err != nil {
		return "OTHER"
	}
	return strings.TrimSpace(result)
}

// ============================================
// PDF Reader
// ============================================
func ReadPDF(path string) (string, error) {
	f, r, err := pdf.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	var buf bytes.Buffer
	totalPage := r.NumPage()
	for pageIndex := 1; pageIndex <= totalPage; pageIndex++ {
		p := r.Page(pageIndex)
		if p.V.IsNull() {
			continue
		}
		text, err := p.GetPlainText(nil)
		if err != nil {
			continue
		}
		buf.WriteString(text)
	}
	return buf.String(), nil
}

// ============================================
// Send Email via Gmail
// ============================================
func SendEmail(fromEmail, appPassword, toEmail, subject, body string) error {
	if fromEmail == "" || appPassword == "" {
		return fmt.Errorf("email sending is not configured on the server")
	}

	m := gomail.NewMessage()
	m.SetHeader("From", fromEmail)
	m.SetHeader("To", toEmail)
	m.SetHeader("Subject", subject)
	m.SetBody("text/plain", body)

	d := gomail.NewDialer("smtp.gmail.com", 587, fromEmail, appPassword)

	return d.DialAndSend(m)
}

// ============================================
// Main Agent Analysis
// ============================================
func AnalyzeLetter(apiKey, letter, language, letterType string) (string, error) {
	systemPrompt := fmt.Sprintf(`You are BriefBot, an expert assistant helping people in Berlin understand German official letters.

The letter type is: %s
Respond in this EXACT structure:

📋 WHAT THIS LETTER MEANS:
[2-3 sentence simple explanation in %s]

⚠️ DEADLINES:
[List every date mentioned with what needs to be done by that date]

📎 WHAT YOU NEED TO DO:
[Numbered list of every action required]

📄 DOCUMENTS NEEDED:
[List every document mentioned]

✉️ FORMAL REPLY LETTER (in German):
[Complete formal German reply letter ready to send]

💬 FULL EXPLANATION in %s:
[Complete explanation of everything in simple words in %s]

🔗 WHERE TO GO:
[Official Berlin/German government office or website for this letter type]`, letterType, language, language, language)

	prompt := fmt.Sprintf("Analyze this German official letter:\n\n%s", letter)
	return CallGroq(apiKey, systemPrompt, prompt)
}

func ExtractGermanReply(fullResult string) string {
	lower := strings.ToLower(fullResult)
	startMarker := "formal reply letter"
	endMarker := "full explanation"

	startIdx := strings.Index(lower, startMarker)
	endIdx := strings.Index(lower, endMarker)

	if startIdx == -1 {
		return fullResult
	}
	if endIdx == -1 || endIdx < startIdx {
		return fullResult[startIdx:]
	}
	return fullResult[startIdx:endIdx]
}

// GetEnv is a small helper so handlers don't repeat os.Getenv calls.
func GetEnv(key string) string {
	return os.Getenv(key)
}
