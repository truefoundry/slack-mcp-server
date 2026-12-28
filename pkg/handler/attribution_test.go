package handler

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/korotovsky/slack-mcp-server/pkg/provider"
	"github.com/slack-go/slack"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// tokenKindClient is a SlackAPI stub that only answers IsBotToken.
type tokenKindClient struct {
	provider.SlackAPI
	bot bool
}

func (c tokenKindClient) IsBotToken() bool { return c.bot }

// appliedMessage returns the blocks and text that the options would send.
func appliedMessage(t *testing.T, options []slack.MsgOption) ([]map[string]any, string) {
	t.Helper()
	_, values, err := slack.UnsafeApplyMsgOptions("token", "C123", "https://slack.com/api/", options...)
	require.NoError(t, err)
	var blocks []map[string]any
	if raw := values.Get("blocks"); raw != "" {
		require.NoError(t, json.Unmarshal([]byte(raw), &blocks))
	}
	return blocks, values.Get("text")
}

func TestUnitMessageAttribution(t *testing.T) {
	t.Run("unset", func(t *testing.T) {
		t.Setenv("SLACK_MCP_MESSAGE_ATTRIBUTION", "")
		assert.Equal(t, "", messageAttribution(tokenKindClient{bot: false}))
	})
	t.Run("user token", func(t *testing.T) {
		t.Setenv("SLACK_MCP_MESSAGE_ATTRIBUTION", "  via CodeForge  ")
		assert.Equal(t, "via CodeForge", messageAttribution(tokenKindClient{bot: false}))
	})
	t.Run("bot token", func(t *testing.T) {
		t.Setenv("SLACK_MCP_MESSAGE_ATTRIBUTION", "via CodeForge")
		assert.Equal(t, "", messageAttribution(tokenKindClient{bot: true}))
	})
}

func TestUnitMessageContentOptionsAttribution(t *testing.T) {
	t.Run("markdown gets a context block", func(t *testing.T) {
		options, err := messageContentOptions(zap.NewNop(), "*hello*", "text/markdown", nil, "via CodeForge")
		require.NoError(t, err)
		blocks, text := appliedMessage(t, options)
		require.NotEmpty(t, blocks)
		last := blocks[len(blocks)-1]
		assert.Equal(t, "context", last["type"])
		elements := last["elements"].([]any)
		require.Len(t, elements, 1)
		assert.Equal(t, "mrkdwn", elements[0].(map[string]any)["type"])
		assert.Equal(t, "via CodeForge", elements[0].(map[string]any)["text"])
		assert.Equal(t, "*hello*", text, "notification text should not include the footer")
	})

	t.Run("markdown without attribution is unchanged", func(t *testing.T) {
		options, err := messageContentOptions(zap.NewNop(), "*hello*", "text/markdown", nil, "")
		require.NoError(t, err)
		blocks, _ := appliedMessage(t, options)
		for _, b := range blocks {
			assert.NotEqual(t, "context", b["type"])
		}
	})

	t.Run("raw blocks get a context block without changing the input", func(t *testing.T) {
		input := make([]slack.Block, 1, 4)
		input[0] = slack.NewSectionBlock(slack.NewTextBlockObject(slack.MarkdownType, "hi", false, false), nil, nil)
		options, err := messageContentOptions(zap.NewNop(), "hi", "text/markdown", input, "via CodeForge")
		require.NoError(t, err)
		blocks, _ := appliedMessage(t, options)
		require.Len(t, blocks, 2)
		assert.Equal(t, "section", blocks[0]["type"])
		assert.Equal(t, "context", blocks[1]["type"])
		assert.Len(t, input, 1)
		assert.Nil(t, input[:2][1], "the caller's backing array must not be written")
	})

	t.Run("plain text gets a last line", func(t *testing.T) {
		options, err := messageContentOptions(zap.NewNop(), "hello", "text/plain", nil, "via CodeForge")
		require.NoError(t, err)
		blocks, text := appliedMessage(t, options)
		assert.Empty(t, blocks)
		assert.Equal(t, "hello\n\nvia CodeForge", text)
	})

	t.Run("no footer when the block limit is reached", func(t *testing.T) {
		input := make([]slack.Block, maxMessageBlocks)
		for i := range input {
			input[i] = slack.NewDividerBlock()
		}
		options, err := messageContentOptions(zap.NewNop(), "", "text/markdown", input, "via CodeForge")
		require.NoError(t, err)
		blocks, _ := appliedMessage(t, options)
		assert.Len(t, blocks, maxMessageBlocks)
		assert.False(t, strings.Contains(blocks[len(blocks)-1]["type"].(string), "context"))
	})
}
