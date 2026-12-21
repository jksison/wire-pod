package assistant

import (
	"math/rand"
	"strconv"
)

func handleFun(t, esn string) bool {
	switch t {
	case "flip a coin", "coin flip", "flip a coin for me":
		if rand.Intn(2) == 0 {
			speak(esn, "Heads!")
		} else {
			speak(esn, "Tails!")
		}
		return true
	case "roll a dice", "roll dice", "roll a die", "roll me a dice":
		speak(esn, strconv.Itoa(1+rand.Intn(6)))
		return true
	case "roll a d20", "roll a twenty sided dice", "roll twenty sided dice":
		speak(esn, strconv.Itoa(1+rand.Intn(20)))
		return true
	}
	return false
}
