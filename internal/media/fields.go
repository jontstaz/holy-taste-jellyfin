package media

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
)

// Number accepts 5, 5.0 and "5". Anything else, or nothing, is 0. Media servers are loose with the kinds of their fields.
type Number float64

func (n *Number) UnmarshalJSON(raw []byte) error {
	v, err := strconv.ParseFloat(strings.Trim(string(raw), `"`), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		v = 0
	}
	*n = Number(v)
	return nil
}

// Text accepts "5" and 5. Anything else, or nothing, is empty.
type Text string

func (t *Text) UnmarshalJSON(raw []byte) error {
	var s string
	if json.Unmarshal(raw, &s) != nil {
		var n json.Number
		if json.Unmarshal(raw, &n) == nil {
			s = n.String()
		}
	}
	*t = Text(s)
	return nil
}
