package auth

import (
	"net/http"
	"testing"
)

func TestExtractSlackTokenFromRequest(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		headers map[string]string
		want    string
	}{
		{
			name:    "user token header wins",
			headers: map[string]string{HeaderSlackUserToken: "xoxp-user", HeaderSlackBotToken: "xoxb-bot"},
			want:    "xoxp-user",
		},
		{
			name:    "bot token header",
			headers: map[string]string{HeaderSlackBotToken: "xoxb-bot"},
			want:    "xoxb-bot",
		},
		{
			name:    "generic token header",
			headers: map[string]string{HeaderSlackToken: "xoxb-generic"},
			want:    "xoxb-generic",
		},
		{
			name:    "authorization bearer slack token",
			headers: map[string]string{"Authorization": "Bearer xoxb-from-auth"},
			want:    "xoxb-from-auth",
		},
		{
			name:    "authorization without bearer prefix",
			headers: map[string]string{"Authorization": "xoxp-plain"},
			want:    "xoxp-plain",
		},
		{
			name:    "non slack authorization ignored",
			headers: map[string]string{"Authorization": "Bearer mcp-api-key"},
			want:    "",
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			req := &http.Request{Header: http.Header{}}
			for k, v := range tt.headers {
				req.Header.Set(k, v)
			}
			got := ExtractSlackTokenFromRequest(req)
			if got != tt.want {
				t.Fatalf("ExtractSlackTokenFromRequest() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestIsSlackToken(t *testing.T) {
	t.Parallel()
	if !IsSlackToken("Bearer xoxb-123") {
		t.Fatal("expected xoxb bearer to be detected")
	}
	if IsSlackToken("Bearer not-a-slack-token") {
		t.Fatal("expected non-slack bearer to be rejected")
	}
}
