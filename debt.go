package archtest

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
)

// LoadAccessDebt parses a JSON object mapping "dir.Struct" -> allowed count.
func LoadAccessDebt(data []byte) (map[string]int, error) {
	debt := map[string]int{}
	if len(data) == 0 {
		return debt, nil
	}
	err := json.Unmarshal(data, &debt)
	return debt, err
}

// ApplyAccessDebt drops violations for structs with recorded debt up to their cap.
// Counts above the cap produce one summary violation; counts below the cap are returned
// as stale notices so debt ratchets down monotonically.
func ApplyAccessDebt(found []EncapsulationViolation, debt map[string]int, debtFile string) (kept []EncapsulationViolation, stale []string) {
	if debtFile == "" {
		debtFile = "access_debt.json"
	}
	count := map[string]int{}
	for _, v := range found {
		count[v.Struct]++
	}
	for _, v := range found {
		if debt[v.Struct] == 0 {
			kept = append(kept, v)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(debt)) {
		n := count[name]
		if n > debt[name] {
			kept = append(kept, EncapsulationViolation{
				File: debtFile, Line: 1, Rule: "access_debt", Struct: name,
				Message: fmt.Sprintf("NEW DIRECT ACCESS: %s has %d uses of its private fields from outside its methods, %d allowed; use a method for the ones your diff adds", name, n, debt[name]),
			})
		}
		if n < debt[name] {
			stale = append(stale, fmt.Sprintf("ACCESS DEBT PAID: %s is down to %d direct uses from %d; set it to %d in %s (remove it at 0)", name, n, debt[name], n, debtFile))
		}
	}
	return kept, stale
}
