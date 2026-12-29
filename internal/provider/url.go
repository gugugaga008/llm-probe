package provider

import "strings"

// DefaultChatPath returns the standard endpoint path for a given protocol.
func DefaultChatPath(proto string) string {
	switch proto {
	case ProtoResponses:
		return "/v1/responses"
	case ProtoAnthropic:
		return "/v1/messages"
	default:
		return "/v1/chat/completions"
	}
}

func stripTrailingEndpoint(u string) string {
	for _, sfx := range []string{"/chat/completions", "/responses", "/messages", "/models"} {
		if strings.HasSuffix(u, sfx) {
			return strings.TrimRight(strings.TrimSuffix(u, sfx), "/")
		}
	}
	return u
}

// NormalizeBaseURL ensures the base URL has a scheme and no trailing slash.
func NormalizeBaseURL(raw string) string {
	u := strings.TrimRight(strings.TrimSpace(raw), "/")
	if u == "" {
		return ""
	}
	if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
		u = "https://" + u
	}
	return u
}

// ResolveChatEndpoint builds the exact request URL for chat/responses/messages
// across bare domains, URLs ending in /v1, or full endpoint URLs.
func ResolveChatEndpoint(baseURL, proto, customChatPath string) string {
	u := NormalizeBaseURL(baseURL)
	if u == "" {
		return ""
	}
	if custom := strings.TrimSpace(customChatPath); custom != "" {
		if strings.HasPrefix(custom, "http://") || strings.HasPrefix(custom, "https://") {
			return custom
		}
		if !strings.HasPrefix(custom, "/") {
			custom = "/" + custom
		}
		u = stripTrailingEndpoint(u)
		if strings.HasSuffix(u, "/v1") && strings.HasPrefix(custom, "/v1/") {
			return u + strings.TrimPrefix(custom, "/v1")
		}
		return u + custom
	}

	// If user already supplied a full endpoint path, honor it.
	if strings.HasSuffix(u, "/chat/completions") || strings.HasSuffix(u, "/responses") || strings.HasSuffix(u, "/messages") {
		return u
	}

	suffix := DefaultChatPath(proto) // e.g. /v1/chat/completions
	if strings.HasSuffix(u, "/v1") || strings.HasSuffix(u, "/openai") || strings.HasSuffix(u, "/v1beta") {
		return u + strings.TrimPrefix(suffix, "/v1")
	}
	return u + suffix
}

// ResolveModelsEndpoint builds the exact GET /models URL.
func ResolveModelsEndpoint(baseURL, customModelsPath string) string {
	u := NormalizeBaseURL(baseURL)
	if u == "" {
		return ""
	}
	u = stripTrailingEndpoint(u)

	if custom := strings.TrimSpace(customModelsPath); custom != "" {
		if strings.HasPrefix(custom, "http://") || strings.HasPrefix(custom, "https://") {
			return custom
		}
		if !strings.HasPrefix(custom, "/") {
			custom = "/" + custom
		}
		if strings.HasSuffix(u, "/v1") && strings.HasPrefix(custom, "/v1/") {
			return u + strings.TrimPrefix(custom, "/v1")
		}
		return u + custom
	}

	if strings.HasSuffix(u, "/v1") || strings.HasSuffix(u, "/openai") || strings.HasSuffix(u, "/v1beta") {
		return u + "/models"
	}
	return u + "/v1/models"
}
