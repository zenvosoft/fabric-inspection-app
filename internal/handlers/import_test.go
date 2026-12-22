package handlers

import (
	"math"
	"testing"
)

func TestReadRolls(t *testing.T) {
	for name, text := range map[string]string{
		"no header":   "R-1, 100, L7\nR-2,85.5\n",
		"other order": "lot,roll,length\nL7,R-1,100\n,R-2,85.5",
		"semicolons":  "\ufeffRoll;Length;Lot\r\nR-1;100;L7\r\nR-2;85,5;\r\n",
		"tabs":        "R-1\t100\tL7\nR-2\t85,5\t",
	} {
		list, err := readRolls(text, 1)
		if err != nil || len(list) != 2 {
			t.Errorf("%s: %v %v", name, list, err)
			continue
		}
		if list[0].Number != "R-1" || list[0].LengthM != 100 || list[0].Lot != "L7" || list[1].Number != "R-2" || list[1].LengthM != 85.5 || list[1].Lot != "" {
			t.Errorf("%s: %+v", name, list)
		}
	}
	// 100 yards are 91.44 m.
	if list, err := readRolls("R-1,100", 0.9144); err != nil || math.Abs(list[0].LengthM-91.44) > 1e-9 {
		t.Errorf("yards: %v %v", list, err)
	}
	if _, err := readRolls("R-1,long", 1); err == nil {
		t.Error("a word was taken for a length")
	}
}
