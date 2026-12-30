package runtime

import (
	"slices"
	"testing"
)

// Agenity itself passes on only what is meant, and always in the person's own words.
func TestOnlyWhatIsMeantIsQuoted(t *testing.T) {
	const log = "This is what I see:\nerror: no such file\n  at line 3. Again.\n"
	for what, c := range map[string]struct {
		said  []string
		quote string
		want  []string
	}{
		"words to somebody else in the room": {[]string{"I will look for the keys. I'm sure she doesn't know.", "She is wrong. Can the shop sell red socks?"},
			"Can the shop sell red socks?", []string{"Can the shop sell red socks?"}},
		"two of three sentences, over two messages": {[]string{"Make it blue. Where is my tea?", "And with prices!"},
			"Make it blue. And with prices!", []string{"Make it blue.", "And with prices!"}},
		"two that follow each other stay together": {[]string{"Hello. Make it blue.  And with prices."}, "Make it blue. And with prices.", []string{"Make it blue.  And with prices."}},
		"no quote":                            {[]string{"Make it blue."}, "", nil},
		"what nobody said":                    {[]string{"Make it blue."}, "Delete the blog.", nil},
		"one of them is invented":             {[]string{"Make it blue."}, "Make it blue. Delete the blog.", []string{"Make it blue."}},
		"a part brings the whole sentence":    {[]string{"Please do not make the page blue. Thanks."}, "make the page blue", []string{"Please do not make the page blue."}},
		"a short word brings no other one":    {[]string{"No.", "There is no page.", "Say no more."}, "No.", []string{"No."}},
		"two sentences without their mark":    {[]string{"Make the page blue. Add the prices."}, "make the page blue add the prices", []string{"Make the page blue. Add the prices."}},
		"other capitals and marks":            {[]string{"Don’t wait for me, begin"}, "don't wait for me — begin.", []string{"Don’t wait for me, begin"}},
		"a point inside of a word":            {[]string{"Hm. Take version 3.5 from example.org, please. Bye."}, "Take version 3.5 from example.org, please.", []string{"Take version 3.5 from example.org, please."}},
		"a text of several lines is not cut":  {[]string{"Good morning.", log}, "This is what I see:", []string{"This is what I see:\nerror: no such file\n  at line 3. Again."}},
		"another line of it brings it too":    {[]string{log}, "error: no such file", []string{"This is what I see:\nerror: no such file\n  at line 3. Again."}},
		"a script without spaces":             {[]string{"我找不到钥匙。把页面改成蓝色。"}, "把页面改成蓝色。", []string{"把页面改成蓝色。"}},
		"a script with its own question mark": {[]string{"أين مفاتيحي؟ اجعل الصفحة زرقاء."}, "اجعل الصفحة زرقاء", []string{"اجعل الصفحة زرقاء."}},
		"only marks":                          {[]string{"...", "?!"}, "...", nil},
	} {
		if got := belonging(c.said, c.quote); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", what, got, c.want)
		}
	}
}
