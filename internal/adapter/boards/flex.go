package boards

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"
)

// Board APIs are loose with types (ids as numbers or strings, dates as unix
// seconds or ISO strings). These helpers accept either.

// flexString accepts a JSON string, number or null.
type flexString string

func (f *flexString) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(string(b))
	switch {
	case s == "null":
		*f = ""
	case strings.HasPrefix(s, `"`):
		var v string
		if err := json.Unmarshal(b, &v); err != nil {
			return err
		}
		*f = flexString(v)
	default:
		*f = flexString(s)
	}
	return nil
}

// flexFloat accepts a JSON number, numeric string or null.
type flexFloat float64

func (f *flexFloat) UnmarshalJSON(b []byte) error {
	s := strings.Trim(strings.TrimSpace(string(b)), `"`)
	if s == "" || s == "null" {
		*f = 0
		return nil
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		*f = 0 // non-numeric salary text: treat as unknown
		return nil
	}
	*f = flexFloat(v)
	return nil
}

// flexTime accepts unix seconds (number) or a date string.
type flexTime time.Time

func (f *flexTime) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(string(b))
	switch {
	case s == "null" || s == `""`:
		*f = flexTime(time.Time{})
	case strings.HasPrefix(s, `"`):
		var v string
		if err := json.Unmarshal(b, &v); err != nil {
			return err
		}
		*f = flexTime(parseTime(v))
	default:
		sec, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return err
		}
		*f = flexTime(unixSeconds(sec))
	}
	return nil
}

func (f flexTime) Time() time.Time { return time.Time(f) }

func strs[T ~string](in []T) []string {
	out := make([]string, len(in))
	for i, v := range in {
		out[i] = string(v)
	}
	return out
}
