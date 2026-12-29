// Package doctemplate binds JSON values to WordprocessingML. Expressions are
// paths and a closed list of formatters. Values are never evaluated as tags.
package doctemplate

import (
	"bytes"
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	MaxJSON   = 2 << 20
	MaxImages = 12
	MaxImage  = 8 << 20
	MaxTotal  = 50 << 20
)

var (
	errTag   = errors.New("invalid template expression")
	errValue = errors.New("missing or incompatible template value")
	errLimit = errors.New("template exceeds rendering limits")
	pathName = regexp.MustCompile(`^[\pL_][\pL\pN_-]*(\.[\pL_][\pL\pN_-]*){0,15}$`)
	decimal  = regexp.MustCompile(`^-?[0-9]{1,24}(\.[0-9]{1,12})?$`)
	currency = regexp.MustCompile(`^[A-Z]{3}$`)
)

type scope struct {
	root map[string]any
	row  map[string]any
}

func dataScope(raw []byte) (scope, error) {
	var root map[string]any
	if len(raw) > MaxJSON || !jsontext.Value(raw).IsValid() {
		return scope{}, errValue
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&root); err != nil || root == nil {
		return scope{}, errValue
	}
	return scope{root: root}, nil
}

func (s scope) lookup(name string) (any, error) {
	name = strings.TrimSpace(name)
	if len(name) > 256 || !pathName.MatchString(name) {
		return nil, errTag
	}
	parts := strings.Split(name, ".")
	var value any = s.root
	if s.row != nil {
		if parts[0] == "root" {
			parts = parts[1:]
		} else {
			value = s.row
		}
	}
	for _, key := range parts {
		obj, ok := value.(map[string]any)
		if !ok {
			return nil, errValue
		}
		value, ok = obj[key]
		if !ok {
			return nil, errValue
		}
	}
	return value, nil
}

func (s scope) flag(expr string) (bool, error) {
	v, err := s.lookup(expr)
	if err != nil {
		return false, err
	}
	b, ok := v.(bool)
	if !ok {
		return false, errValue
	}
	return b, nil
}

func (s scope) format(expr string) (string, error) {
	name, filter, _ := strings.Cut(expr, "|")
	v, err := s.lookup(name)
	if err != nil {
		return "", err
	}
	if filter == "" {
		switch val := v.(type) {
		case string:
			if !validText(val) {
				return "", errValue
			}
			return val, nil
		case json.Number:
			return val.String(), nil
		case bool:
			return strconv.FormatBool(val), nil
		default:
			return "", errValue
		}
	}
	args := strings.Split(strings.TrimSpace(filter), ":")
	english := len(args) > 1 && args[len(args)-1] == "en"
	if english {
		args = args[:len(args)-1]
	}
	switch args[0] {
	case "date":
		if len(args) != 1 {
			return "", errTag
		}
		str, ok := v.(string)
		if !ok {
			return "", errValue
		}
		d, err := time.Parse(time.DateOnly, str)
		if err != nil {
			d, err = time.Parse(time.RFC3339, str)
		}
		if err != nil {
			return "", errValue
		}
		if english {
			return d.Format("02 Jan 2006"), nil
		}
		return d.Format("02.01.2006"), nil
	case "number", "currency":
		amount, ok := v.(json.Number)
		if !ok {
			return "", errValue
		}
		digits, code := 2, ""
		if args[0] == "currency" {
			if len(args) != 2 || !currency.MatchString(args[1]) {
				return "", errTag
			}
			code = args[1]
		} else if len(args) == 2 {
			digits, err = strconv.Atoi(args[1])
			if err != nil || digits < 0 || digits > 6 {
				return "", errTag
			}
		} else if len(args) != 1 {
			return "", errTag
		}
		return formatNumber(amount.String(), digits, code, english)
	default:
		return "", errTag
	}
}

// Round decimal input without losing cents to float conversion. Exponents
// are not accepted by formatters, keeping allocations independent of scale.
func formatNumber(value string, digits int, code string, english bool) (string, error) {
	if !decimal.MatchString(value) {
		return "", errValue
	}
	n, ok := new(big.Rat).SetString(value)
	if !ok {
		return "", errValue
	}
	whole, fraction, _ := strings.Cut(n.FloatString(digits), ".")
	sign := ""
	if strings.HasPrefix(whole, "-") {
		sign = "-"
		whole = whole[1:]
	}
	group, point := "\u00a0", ","
	if english {
		group, point = ",", "."
	}
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + group + whole[i:]
	}
	if digits != 0 {
		whole += point + fraction
	}
	if code == "" {
		return sign + whole, nil
	}
	if english {
		return fmt.Sprintf("%s\u00a0%s%s", code, sign, whole), nil
	}
	return sign + whole + "\u00a0" + code, nil
}

func validText(v string) bool {
	for _, c := range v {
		if c == 0xfffe || c == 0xffff || (c < 32 && c != '\t' && c != '\r' && c != '\n') {
			return false
		}
	}
	return true
}
