package reqvars

import (
	"math/rand/v2"
	"strconv"
	"strings"
	"time"
)

var (
	firstNames = []string{"Ada", "Grace", "Alan", "Linus", "Margaret", "Ken", "Barbara", "Dennis", "Radia", "Tim", "Katherine", "Guido", "Frances", "Edsger", "Hedy", "Niklaus"}
	lastNames  = []string{"Lovelace", "Hopper", "Turing", "Torvalds", "Hamilton", "Thompson", "Liskov", "Ritchie", "Perlman", "Lee", "Johnson", "Rossum", "Allen", "Dijkstra", "Lamarr", "Wirth"}
	words      = []string{"alpha", "bravo", "cedar", "delta", "ember", "falcon", "garnet", "harbor", "indigo", "juniper", "kestrel", "lumen", "maple", "nimbus", "orbit", "pebble", "quartz", "river", "summit", "tundra", "umber", "velvet", "willow", "zephyr"}
)

// builtins are the values made up each time they are used, in the order the
// web form lists them.
var builtins = []struct {
	name string
	make func() string
}{
	{"$uuid", func() string {
		return hex(8) + "-" + hex(4) + "-4" + hex(3) + "-" + string("89ab"[rand.IntN(4)]) + hex(3) + "-" + hex(12)
	}},
	{"$email", func() string {
		return strings.ToLower(pick(firstNames)+"."+pick(lastNames)) + "." + hex(4) + "@example.com"
	}},
	{"$username", func() string {
		return strings.ToLower(pick(firstNames)+"_"+pick(lastNames)) + "_" + hex(4)
	}},
	{"$firstName", func() string { return pick(firstNames) }},
	{"$lastName", func() string { return pick(lastNames) }},
	{"$fullName", func() string { return pick(firstNames) + " " + pick(lastNames) }},
	{"$phone", func() string { return "+1555" + chars("0123456789", 7) }},
	{"$password", func() string {
		w := pick(words)
		return strings.ToUpper(w[:1]) + w[1:] + "-" + pick(words) + "-" + strconv.Itoa(100+rand.IntN(900)) + "!"
	}},
	{"$randomInt", func() string { return strconv.Itoa(1 + rand.IntN(1000000)) }},
	{"$randomString", func() string { return hex(12) }},
	{"$word", func() string { return pick(words) }},
	{"$timestamp", func() string { return strconv.FormatInt(time.Now().Unix(), 10) }},
	{"$timestampMs", func() string { return strconv.FormatInt(time.Now().UnixMilli(), 10) }},
	{"$isoTimestamp", func() string { return time.Now().UTC().Format("2006-01-02T15:04:05Z") }},
	{"$date", func() string { return time.Now().UTC().Format("2006-01-02") }},
}

// Builtins returns the names of the built-in values, such as "$uuid".
func Builtins() []string {
	out := make([]string, len(builtins))
	for i, b := range builtins {
		out[i] = b.name
	}
	return out
}

// builtin returns a new value for a built-in name.
func builtin(name string) (string, bool) {
	for _, b := range builtins {
		if b.name == name {
			return b.make(), true
		}
	}
	return "", false
}

func pick(list []string) string { return list[rand.IntN(len(list))] }

func hex(n int) string { return chars("0123456789abcdef", n) }

func chars(from string, n int) string {
	b := make([]byte, n)
	for i := range b {
		b[i] = from[rand.IntN(len(from))]
	}
	return string(b)
}
