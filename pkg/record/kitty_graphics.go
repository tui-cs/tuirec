package record

import (
	"bytes"
	"encoding/base64"
	"strconv"
	"strings"
)

// scanKittyGraphics consumes a Kitty APC or returns zero if a partial APC
// should be retried on the next read. An ESC other than ST starts a new escape.
func (s *sixelInterceptor) scanKittyGraphics(data []byte) int {
	const prefixLength = len("\x1b_G")
	// A direct-transfer chunk has at most 4096 base64 bytes. Allow room for
	// its header and bound the carry-over for malformed, unterminated APCs.
	const maxBody = 8192
	body := data[prefixLength:]
	end := bytes.IndexAny(body, "\x1b\x18\x1a")
	if end < 0 {
		if len(body) <= maxBody {
			return 0
		}
		return len(data)
	}
	if body[end] != '\x1b' {
		return prefixLength + end + 1
	}
	if end+1 == len(body) && end <= maxBody {
		return 0
	}
	if end+1 < len(body) && body[end+1] == '\\' {
		if end <= maxBody {
			if reply := kittyGraphicsQueryReply(string(body[:end])); reply != "" {
				s.respond([]byte(reply))
			}
		}
		return prefixLength + end + 2
	}
	return prefixLength + end
}

// kittyGraphicsQueryReply acknowledges single-chunk direct RGB/RGBA probes.
// File and shared-memory transfers require access to resources of the app.
func kittyGraphicsQueryReply(body string) string {
	header, payload, ok := strings.Cut(body, ";")
	if !ok || len(payload) > 4096 {
		return ""
	}
	fields := make(map[string]string)
	for _, field := range strings.Split(header, ",") {
		key, value, ok := strings.Cut(field, "=")
		if !ok || value == "" || fields[key] != "" {
			return ""
		}
		switch key {
		case "a", "i", "t", "f", "s", "v", "m", "q":
			fields[key] = value
		default:
			return ""
		}
	}
	if fields["a"] != "q" || (fields["t"] != "" && fields["t"] != "d") ||
		(fields["m"] != "" && fields["m"] != "0") || (fields["q"] != "" && fields["q"] != "0") {
		return ""
	}
	id, err := strconv.ParseUint(fields["i"], 10, 32)
	if err != nil || id == 0 {
		return ""
	}
	pixelBytes := uint64(4)
	switch fields["f"] {
	case "24":
		pixelBytes = 3
	case "", "32":
	default:
		return ""
	}
	width, widthErr := strconv.ParseUint(fields["s"], 10, 32)
	height, heightErr := strconv.ParseUint(fields["v"], 10, 32)
	if widthErr != nil || heightErr != nil || width == 0 || height == 0 {
		return ""
	}
	pixels, err := base64.StdEncoding.DecodeString(payload)
	if err != nil || uint64(len(pixels))%pixelBytes != 0 || width*height != uint64(len(pixels))/pixelBytes {
		return ""
	}
	return "\x1b_Gi=" + fields["i"] + ";OK\x1b\\"
}
