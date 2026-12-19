package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	firebase "firebase.google.com/go/v4"
	"google.golang.org/api/option"
)

func main() {
	apiKeyFlag := flag.String("api-key", "", "Firebase Web API key (defaults to FIREBASE_API_KEY env var)")
	envFileFlag := flag.String("env", ".env", "Path to .env file to load missing env vars from")
	flag.Parse()

	uid := "dev-test-user"
	if flag.NArg() > 0 {
		uid = flag.Arg(0)
	}

	loadDotEnv(*envFileFlag)

	serviceAccount := os.Getenv("FIREBASE_SERVICE_ACCOUNT_JSON")
	if serviceAccount == "" {
		fatalf("missing FIREBASE_SERVICE_ACCOUNT_JSON (set in env or %s)", *envFileFlag)
	}

	apiKey := *apiKeyFlag
	if apiKey == "" {
		apiKey = os.Getenv("FIREBASE_API_KEY")
	}
	if apiKey == "" {
		fatalf("missing Firebase API key: pass -api-key <key> or set FIREBASE_API_KEY in %s", *envFileFlag)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	opt := option.WithAuthCredentialsJSON(option.ServiceAccount, []byte(serviceAccount))
	app, err := firebase.NewApp(ctx, nil, opt)
	if err != nil {
		fatalf("init firebase app: %v", err)
	}
	authClient, err := app.Auth(ctx)
	if err != nil {
		fatalf("init firebase auth client: %v", err)
	}

	customToken, err := authClient.CustomToken(ctx, uid)
	if err != nil {
		fatalf("mint custom token for uid %q: %v", uid, err)
	}

	idToken, err := exchangeCustomToken(ctx, apiKey, customToken)
	if err != nil {
		fatalf("exchange custom token: %v", err)
	}

	fmt.Println(idToken)
}

func exchangeCustomToken(ctx context.Context, apiKey, customToken string) (string, error) {
	endpoint := "https://identitytoolkit.googleapis.com/v1/accounts:signInWithCustomToken?key=" + url.QueryEscape(apiKey)
	body, err := json.Marshal(map[string]any{
		"token":             customToken,
		"returnSecureToken": true,
	})
	if err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("firebase returned HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(respBytes)))
	}

	var parsed struct {
		IDToken string `json:"idToken"`
	}
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return "", fmt.Errorf("decode response: %w", err)
	}
	if parsed.IDToken == "" {
		return "", fmt.Errorf("empty idToken in response")
	}
	return parsed.IDToken, nil
}

// loadDotEnv reads KEY=VALUE pairs (including multi-line single-quoted values)
// and sets any variable that is not already present in the environment.
func loadDotEnv(path string) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return
	}
	content := string(raw)
	for len(content) > 0 {
		// Trim leading whitespace/newlines and skip comments.
		content = strings.TrimLeft(content, " \t\r\n")
		if content == "" {
			break
		}
		if content[0] == '#' {
			if idx := strings.IndexByte(content, '\n'); idx >= 0 {
				content = content[idx+1:]
				continue
			}
			break
		}

		eq := strings.IndexByte(content, '=')
		if eq < 0 {
			break
		}
		key := strings.TrimSpace(content[:eq])
		content = content[eq+1:]

		var val string
		if len(content) > 0 && (content[0] == '\'' || content[0] == '"') {
			quote := content[0]
			content = content[1:]
			end := strings.IndexByte(content, quote)
			if end < 0 {
				val = content
				content = ""
			} else {
				val = content[:end]
				content = content[end+1:]
				if nl := strings.IndexByte(content, '\n'); nl >= 0 {
					content = content[nl+1:]
				} else {
					content = ""
				}
			}
		} else {
			if nl := strings.IndexByte(content, '\n'); nl >= 0 {
				val = strings.TrimSpace(content[:nl])
				content = content[nl+1:]
			} else {
				val = strings.TrimSpace(content)
				content = ""
			}
		}

		if key != "" && os.Getenv(key) == "" {
			_ = os.Setenv(key, val)
		}
	}
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "devtoken: "+format+"\n", args...)
	os.Exit(1)
}
