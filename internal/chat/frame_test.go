package chat

import (
	"encoding/json"

	"github.com/v3danth/free-chat/internal/botclient"
)

// cardFields names the short card's places (compactCard), as the web
// client reads them (web/core/cards.js).
var cardFields = []string{"id", "name", "gender", "age", "online_since", "flags", "tags", "about", "location", "country", "knocks_from", "city"}

// decodeFrame reads a frame the way the web client does: a short room line
// becomes the chat object, and a presence notice's short card gets its
// field names back (an empty gender left out, as a hidden one is).
func decodeFrame(raw []byte) (map[string]any, error) {
	var f map[string]any
	if err := json.Unmarshal(botclient.ExpandLine(raw), &f); err != nil {
		return nil, err
	}
	if short, ok := f["user"].([]any); ok {
		card := map[string]any{}
		for i, v := range short {
			if i < len(cardFields) && (cardFields[i] != "gender" || v != "") {
				card[cardFields[i]] = v
			}
		}
		f["user"] = card
	}
	return f, nil
}
