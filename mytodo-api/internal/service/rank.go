package service

import (
	"errors"
	"math/big"
	"strings"
)

const (
	rankAlphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
	rankWidth    = 12
)

var rankBase = big.NewInt(62)

// RankBetween returns a fixed-width base62 key strictly between a and b.
// An empty a means "before b"; an empty b means "after a". Fixed-width keys
// keep SQL ordering identical to lexical ordering on SQLite and PostgreSQL.
func RankBetween(a, b string) (string, error) {
	lo, err := parseRank(a)
	if err != nil {
		return "", err
	}
	hi, err := parseRank(b)
	if err != nil {
		return "", err
	}
	if b == "" {
		hi = new(big.Int).Exp(rankBase, big.NewInt(rankWidth), nil)
	}
	if a == "" {
		lo = big.NewInt(0)
	}
	if hi.Cmp(lo) <= 0 {
		return "", errors.New("sort order conflict")
	}
	diff := new(big.Int).Sub(hi, lo)
	half := new(big.Int).Div(diff, big.NewInt(2))
	mid := new(big.Int).Add(lo, half)
	if mid.Cmp(lo) <= 0 {
		return "", errors.New("sort order conflict")
	}
	if b != "" && mid.Cmp(hi) >= 0 {
		return "", errors.New("sort order conflict")
	}
	if b == "" && mid.Cmp(hi) >= 0 {
		return "", errors.New("sort order conflict")
	}
	return formatRank(mid), nil
}

func AppendRank(last string) string {
	n, err := parseRank(last)
	if err != nil {
		n = big.NewInt(0)
	}
	n.Add(n, big.NewInt(1024))
	limit := new(big.Int).Exp(rankBase, big.NewInt(rankWidth), nil)
	if n.Cmp(limit) >= 0 {
		// Extremely unlikely; keep a usable key anyway.
		return strings.Repeat("z", rankWidth)
	}
	return formatRank(n)
}

func ValidRank(s string) bool {
	if len(s) != rankWidth {
		return false
	}
	for _, c := range s {
		if !strings.ContainsRune(rankAlphabet, c) {
			return false
		}
	}
	return true
}

func parseRank(s string) (*big.Int, error) {
	if s == "" {
		return big.NewInt(0), nil
	}
	if !ValidRank(s) {
		return nil, errors.New("invalid sort order")
	}
	n := new(big.Int)
	for _, c := range s {
		n.Mul(n, rankBase)
		n.Add(n, big.NewInt(int64(strings.IndexRune(rankAlphabet, c))))
	}
	return n, nil
}

func formatRank(n *big.Int) string {
	s := n.Text(62)
	// big.Int.Text uses 0-9a-z. Re-encode to our sortable alphabet.
	var canonical big.Int
	canonical.SetString(s, 62)
	digits := make([]byte, 0, rankWidth)
	base := big.NewInt(62)
	tmp := new(big.Int).Set(&canonical)
	zero := big.NewInt(0)
	for tmp.Cmp(zero) > 0 {
		mod := new(big.Int)
		tmp.DivMod(tmp, base, mod)
		digits = append(digits, rankAlphabet[mod.Int64()])
	}
	for len(digits) < rankWidth {
		digits = append(digits, '0')
	}
	for i, j := 0, len(digits)-1; i < j; i, j = i+1, j-1 {
		digits[i], digits[j] = digits[j], digits[i]
	}
	if len(digits) > rankWidth {
		return string(digits[len(digits)-rankWidth:])
	}
	return string(digits)
}
