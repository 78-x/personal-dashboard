package entertainment

import (
	"crypto/rand"
	"hash/fnv"
	"io"
	"math/big"
	"strconv"
)

var affirmations = []string{
	"I can take the first step before I know the whole route.",
	"I can give myself the patience I offer a friend.",
	"I can rest without earning it first.",
	"I can change my mind when I learn something new.",
	"I can ask for help with one specific thing.",
	"Five minutes of practice count.",
	"I can make time for something I enjoy.",
	"I can begin again from where I am.",
}

var themes = map[string]string{
	"aries":       "Aries, your spark may be just what a stalled project needs.",
	"taurus":      "Taurus, a familiar routine could hold a small surprise.",
	"gemini":      "Gemini, a passing remark may turn into a lively conversation.",
	"cancer":      "Cancer, a quiet corner might feel especially inviting.",
	"leo":         "Leo, someone else's good news could brighten your day.",
	"virgo":       "Virgo, a small detail may bring a larger picture into focus.",
	"libra":       "Libra, two different opinions may have more in common than you expect.",
	"scorpio":     "Scorpio, a question you set aside may feel interesting again.",
	"sagittarius": "Sagittarius, a detour could be the best part of your day.",
	"capricorn":   "Capricorn, a long effort may finally show a little progress.",
	"aquarius":    "Aquarius, an unusual suggestion could spark a new idea.",
	"pisces":      "Pisces, a song or an image may stir a favorite memory.",
}
var prompts = []string{
	"Try writing a note to your future self.",
	"Invite a friend to share a story.",
	"Leave a few minutes open for a change of plan.",
	"Take a closer look at something you usually walk past.",
	"Try a different way to start a familiar task.",
	"Make room for a little play.",
}

var cards = []string{
	"The Fool", "The Magician", "The High Priestess", "The Empress", "The Emperor", "The Hierophant",
	"The Lovers", "The Chariot", "Strength", "The Hermit", "Wheel of Fortune", "Justice", "The Hanged Man",
	"Death", "Temperance", "The Devil", "The Tower", "The Star", "The Moon", "The Sun", "Judgement", "The World",
}

type daily struct {
	Date            string  `json:"date"`
	Affirmation     string  `json:"affirmation"`
	Sign            string  `json:"zodiacSign,omitempty"`
	Horoscope       *string `json:"horoscope"`
	ProfileRequired bool    `json:"profileRequiredForHoroscope"`
}

func pick(key string, items []string) string {
	h := fnv.New64a()
	h.Write([]byte("v1/" + key))
	return items[h.Sum64()%uint64(len(items))]
}

func content(date, sign string) daily {
	d := daily{Date: date, Sign: sign, Affirmation: pick("affirmation/"+date, affirmations), ProfileRequired: sign == ""}
	if sign != "" {
		text := themes[sign] + " " + pick("horoscope/"+sign+"/"+date, prompts)
		d.Horoscope = &text
	}
	return d
}

func draw(kind string, source io.Reader) (string, error) {
	n := len(cards)
	if kind == "dice" {
		n = 6
	}
	i, err := rand.Int(source, big.NewInt(int64(n)))
	if err != nil {
		return "", err
	}
	if kind == "dice" {
		return strconv.Itoa(int(i.Int64()) + 1), nil
	}
	return cards[i.Int64()], nil
}
