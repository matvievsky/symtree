// Command symtree-eval measures how much smaller and more precise the context
// is when an LLM navigates a codebase using symtree output instead of raw
// source files.
//
// It builds two contexts for a codebase directory:
//
//	raw     — every scanned source file concatenated with file headers
//	          (what an agent gets when it reads the files directly)
//	symtree — the symtree markdown tree for the same directory, extracted
//	          with WithCalls=true so call-graph edges are rendered
//
// Then it asks a fixed set of code questions through an OpenAI-compatible
// chat completions endpoint under both contexts and reports prompt token
// counts, answer correctness, and the context-size reduction.
//
// The default codebase is the dedicated eval corpus at eval/testdata/corpus.
// The benchmark fixture (bench/testdata/fixture) contains no resolvable call
// edges, so it cannot exercise the call-graph questions; the corpus is a
// small hand-written module with deliberate same-package, cross-package and
// method call edges plus deliberate non-edges (builtins, stdlib calls,
// field-selector calls).
//
// Connection settings are read from a .env file (see .env.example); real
// environment variables take precedence over the file:
//
//	LLM_BASE_URL  e.g. http://127.0.0.1:18435/v1
//	LLM_API_KEY   *** key (may be empty for local servers)
//	LLM_MODEL     e.g. Qwen4-35B-A3B-oQ4h-mtp
//
// Usage:
//
//	symtree-eval [-env .env] [-dir eval/testdata/corpus]
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/matvievsky/symtree/internal/symtree"
)

type question struct {
	// label is a short category name printed in the scorecard.
	label  string
	prompt string
	// expect holds case-insensitive regular expressions; the answer is
	// correct only if every one of them matches.
	expect []*regexp.Regexp
}

// questions are fixed code questions about the dedicated eval corpus at
// eval/testdata/corpus. The corpus is a small hand-written module with
// deliberate same-package, cross-package and method call edges, plus
// deliberate non-edges (builtins, stdlib calls, field-selector calls) and
// one stub, so every question has a deterministic expected answer that is
// verifiable against the symtree output. Call-graph answers are checked for
// the expected edge tokens (pkg.Func / Type.Method) in the model answer.
var questions = []question{
	{
		label:  "lookup",
		prompt: "Which function in package alpha constructs and returns a *Runner? Answer with the function name only.",
		expect: []*regexp.Regexp{regexp.MustCompile(`(?i)\bNewRunner\b`)},
	},
	{
		label:  "signature",
		prompt: "What is the exact signature of the Run method of type Runner in package alpha, including the receiver? Reply with only the signature.",
		expect: []*regexp.Regexp{
			regexp.MustCompile(`func\s*\(r\s+\*Runner\)\s+Run\s*\(items\s+\[\]string\)\s+int`),
		},
	},
	{
		label:  "forward",
		prompt: "What does the function Start in package alpha call? Reply with the call edges in package-qualified form (pkg.Func or Type.Method), exactly as listed under Start.",
		expect: []*regexp.Regexp{regexp.MustCompile(`alpha\.NewRunner`)},
	},
	{
		label:  "forward-method",
		prompt: "What does the Run method of type Job in package beta call? Reply with the call edges in package-qualified form (pkg.Func or Type.Method), exactly as listed under it.",
		expect: []*regexp.Regexp{
			regexp.MustCompile(`Job\.trim`),
			regexp.MustCompile(`alpha\.Normalize`),
		},
	},
	{
		label:  "reverse",
		prompt: "Which symbol calls Job.Run? Read the calls lines and reply with the caller's name only.",
		expect: []*regexp.Regexp{regexp.MustCompile(`(?i)\bDispatch\b`)},
	},
	{
		label:  "cross-package",
		prompt: "Package beta imports one package from the evalcorpus module and calls one of its functions. Name the imported package and the called function of that package.",
		expect: []*regexp.Regexp{
			regexp.MustCompile(`(?i)\balpha\b`),
			regexp.MustCompile(`(?i)\bNormalize\b`),
		},
	},
	{
		label:  "stub",
		prompt: "Which function in package alpha is marked as a stub in the tree? Name the function and the stub marker shown.",
		expect: []*regexp.Regexp{
			regexp.MustCompile(`(?i)\bReset\b`),
			regexp.MustCompile(`(?i)not[- ]?implemented`),
		},
	},
	{
		label:  "absence-builtin",
		prompt: "The Run method of Runner calls the builtins make and len. Are make or len listed as call edges under Run in the tree? Answer with one word: Yes or No.",
		expect: []*regexp.Regexp{regexp.MustCompile(`(?i)\b(no|none)\b`)},
	},
	{
		label:  "absence-external",
		prompt: "The function Normalize calls the stdlib strings.Split, and the Run method of Runner calls the field-selector method r.mu.Lock(). Are strings.Split or mu.Lock listed as call edges in the tree? Answer with one word: Yes or No.",
		expect: []*regexp.Regexp{regexp.MustCompile(`(?i)\b(no|none)\b`)},
	},
	{
		label:  "location",
		prompt: "In which file and at which line is the struct type Runner declared in package alpha? Reply with file:line.",
		expect: []*regexp.Regexp{
			regexp.MustCompile(`alpha/alpha\.go`),
			regexp.MustCompile(`\b22\b`),
		},
	},
}

const systemPrompt = "You are a precise code assistant. Answer using only the " +
	"codebase context provided. Be terse; no explanations unless asked."

type env struct {
	baseURL string
	apiKey  string
	model   string
}

// loadEnv reads KEY=*** pairs from path, ignoring blank lines and #
// comments, stripping an optional "export " prefix and surrounding quotes.
// Real environment variables override file values.
func loadEnv(path string) (env, error) {
	file := map[string]string{}
	f, err := os.Open(path)
	if err != nil {
		return env{}, fmt.Errorf("open %s: %w (copy .env.example to .env and fill it in)", path, err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		v = strings.Trim(v, `"'`)
		file[k] = v
	}
	if err := sc.Err(); err != nil {
		return env{}, fmt.Errorf("read %s: %w", path, err)
	}
	get := func(k string) string {
		if v := os.Getenv(k); v != "" {
			return v
		}
		return file[k]
	}
	e := env{
		baseURL: strings.TrimRight(get("LLM_BASE_URL"), "/"),
		apiKey:  get("LLM_API_KEY"),
		model:   get("LLM_MODEL"),
	}
	if e.baseURL == "" || e.model == "" {
		return env{}, fmt.Errorf("%s must define LLM_BASE_URL and LLM_MODEL", path)
	}
	return e, nil
}

// rawContext concatenates every scanned source file with headers, mirroring
// what an agent does when it reads the codebase file by file.
func rawContext(dir string) (string, int, error) {
	sources, _, err := symtree.Scan(dir, symtree.Options{})
	if err != nil {
		return "", 0, err
	}
	var b strings.Builder
	bytes := 0
	for _, s := range sources {
		fmt.Fprintf(&b, "===== FILE: %s =====\n%s\n", s.Rel, s.Code)
		bytes += len(s.Code)
	}
	return b.String(), bytes, nil
}

// symtreeContext renders the symtree markdown tree for dir with call-graph
// resolution enabled, so the tree contains the calls: lines the questions
// ask about.
func symtreeContext(dir string) (string, int, error) {
	tree, err := symtree.Extract(dir, symtree.Options{WithCalls: true})
	if err != nil {
		return "", 0, err
	}
	var buf bytes.Buffer
	tree.Markdown(&buf)
	return buf.String(), buf.Len(), nil
}

type chatRequest struct {
	Model       string        `json:"model"`
	Messages    []chatMessage `json:"messages"`
	Temperature float64       `json:"temperature"`
	MaxTokens   int           `json:"max_tokens"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatResponse struct {
	Choices []struct {
		Message chatMessage `json:"message"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
	} `json:"usage"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

type result struct {
	question      int
	correct       bool
	promptTokens  int
	completionTok int
	latency       time.Duration
	answer        string
}

func ask(e env, client *http.Client, context string, q question) (result, error) {
	body, err := json.Marshal(chatRequest{
		Model:       e.model,
		Temperature: 0,
		MaxTokens:   200,
		Messages: []chatMessage{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: context + "\n\nQuestion: " + q.prompt},
		},
	})
	if err != nil {
		return result{}, err
	}
	url := e.baseURL
	if !strings.HasSuffix(url, "/chat/completions") {
		url += "/chat/completions"
	}
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return result{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	if e.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+e.apiKey)
	}
	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		return result{}, err
	}
	defer resp.Body.Close()
	var cr chatResponse
	if err := json.NewDecoder(resp.Body).Decode(&cr); err != nil {
		return result{}, fmt.Errorf("decode response (HTTP %d): %w", resp.StatusCode, err)
	}
	if cr.Error != nil {
		return result{}, fmt.Errorf("API error: %s", cr.Error.Message)
	}
	if resp.StatusCode != http.StatusOK || len(cr.Choices) == 0 {
		return result{}, fmt.Errorf("HTTP %d with no choices", resp.StatusCode)
	}
	answer := cr.Choices[0].Message.Content
	correct := true
	for _, re := range q.expect {
		if !re.MatchString(answer) {
			correct = false
			break
		}
	}
	return result{
		correct:       correct,
		promptTokens:  cr.Usage.PromptTokens,
		completionTok: cr.Usage.CompletionTokens,
		latency:       time.Since(start),
		answer:        strings.TrimSpace(answer),
	}, nil
}

func main() {
	envPath := flag.String("env", ".env", "path to .env file with LLM connection settings")
	dir := flag.String("dir", "eval/testdata/corpus", "codebase directory to evaluate")
	timeout := flag.Duration("timeout", 120*time.Second, "per-request timeout")
	flag.Parse()

	e, err := loadEnv(*envPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "symtree-eval:", err)
		os.Exit(1)
	}
	if _, err := os.Stat(*dir); err != nil {
		fmt.Fprintln(os.Stderr, "symtree-eval:", err)
		os.Exit(1)
	}

	raw, rawBytes, err := rawContext(*dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "symtree-eval: raw context:", err)
		os.Exit(1)
	}
	st, stBytes, err := symtreeContext(*dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "symtree-eval: symtree context:", err)
		os.Exit(1)
	}

	fmt.Printf("symtree-eval: %s\n", *dir)
	fmt.Printf("model: %s  endpoint: %s\n", e.model, e.baseURL)
	fmt.Printf("contexts: raw %d bytes | symtree %d bytes | %.1fx smaller\n\n",
		rawBytes, stBytes, float64(rawBytes)/float64(stBytes))

	client := &http.Client{Timeout: *timeout}
	modes := []struct {
		name    string
		context string
	}{{"raw", raw}, {"symtree", st}}

	totalPrompt := map[string]int{}
	correctCount := map[string]int{}
	failed := false

	for _, mode := range modes {
		fmt.Printf("--- context: %s ---\n", mode.name)
		for i, q := range questions {
			r, err := ask(e, client, mode.context, q)
			if err != nil {
				fmt.Printf("Q%d FAILED: %v\n", i+1, err)
				failed = true
				continue
			}
			totalPrompt[mode.name] += r.promptTokens
			if r.correct {
				correctCount[mode.name]++
			}
			mark := "OK  "
			if !r.correct {
				mark = "MISS"
			}
			fmt.Printf("Q%d %-16s %s prompt=%d completion=%d %.1fs | %s\n",
				i+1, q.label, mark, r.promptTokens, r.completionTok,
				r.latency.Seconds(), firstLine(r.answer))
		}
		fmt.Println()
	}

	fmt.Println("--- summary ---")
	for _, mode := range modes {
		fmt.Printf("%-8s prompt tokens: %7d | correct: %d/%d\n",
			mode.name, totalPrompt[mode.name], correctCount[mode.name], len(questions))
	}
	if totalPrompt["symtree"] > 0 && totalPrompt["raw"] > 0 {
		fmt.Printf("reduction: %.1fx fewer prompt tokens with symtree context\n",
			float64(totalPrompt["raw"])/float64(totalPrompt["symtree"]))
	}
	if failed {
		os.Exit(1)
	}
}

func firstLine(s string) string {
	s = strings.ReplaceAll(s, "\n", " ")
	if len(s) > 90 {
		return s[:87] + "..."
	}
	return s
}
