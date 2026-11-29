package api

import (
	"strconv"
	"strings"
)

// adminFieldText turns the API's field and message into the JSON path of the request body and the plain words the admin
// shows next to it. kind is "channel", "group", "send", "template" or "sound". An empty path means the form as a whole.
func adminFieldText(kind string, e *apiError) (path, text string) {
	f := e.Field
	switch kind {
	case "channel":
		switch {
		case f == "name":
			return f, "Enter a name, at most 256 bytes long."
		case f == "default_level" && strings.Contains(e.Msg, "exceed"):
			return f, "The starting level cannot be higher than the highest level."
		case f == "default_level", f == "max_level":
			return f, "Choose one of the levels."
		case f == "thread":
			return f, "Keep the thread name to 256 bytes or fewer."
		case f == "template_id":
			return f, "That template does not exist. Choose another one, or none."
		case f == "sound":
			return f, "That sound does not exist. Choose another one, or none."
		case strings.HasPrefix(f, "audience.mode"):
			return f, "Choose who may use this channel."
		case strings.HasPrefix(f, "audience.groups") && e.Msg == "unknown group":
			return f, "A group you picked does not exist any more. Untick it, or make it again on the Groups page."
		case strings.HasPrefix(f, "audience."):
			return f, "Names must be between 1 and 256 bytes long, with at most 1000 people and 1000 groups."
		case strings.HasPrefix(f, "actions["):
			_, field, _ := strings.Cut(f, "].")
			switch field {
			case "id":
				return f, "Give the button an id: a short word your software knows it by, such as ack."
			case "title":
				return f, "Give the button a label people can read."
			case "url":
				return f, "A link button needs a link that starts with https://"
			}
			return f, "Check this button."
		}
	case "group":
		if f == "members" {
			return f, "A group can have at most " + strconv.Itoa(maxGroupMembers) + " people."
		}
		if strings.HasPrefix(f, "members[") {
			return f, "A name is longer than 256 bytes."
		}
	case "send":
		switch f {
		case "title":
			return f, "Enter a title."
		case "body":
			return f, "Enter the message text."
		case "channel":
			return f, "Choose a channel."
		case "level":
			return f, "Choose one of the levels."
		case "page.interval_s":
			return f, "Enter a number of seconds from 1 to 86400, or leave this empty."
		case "page.max_retries":
			return f, "Enter a number from 0 to 100, or leave this empty."
		}
		switch e.Code {
		case "unknown_channel":
			return "channel", "This channel does not exist any more. Choose another one."
		case "payload_too_large":
			return "body", "The message is too big to send. Shorten it."
		}
	case "template":
		if e.Code == "invalid_template" {
			return f, f + ": " + e.Msg
		}
	case "sound":
		switch e.Code {
		case "unsupported_media_type":
			return "file", "This is not a CAF, WAV or AIFF file. Convert it first, for example in a sound editor."
		case "body_too_large":
			return "file", "This file is larger than 1 MB. Choose a smaller one."
		case "sound_too_long":
			return "file", "This sound is 30 seconds or longer. A notification sound must be shorter than 30 seconds."
		}
		return "file", "This does not look like a valid sound file. Check that it is not damaged and try again."
	}
	return "", "The hub refused this: " + f + " " + e.Msg + "."
}
