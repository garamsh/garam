package app

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/account"
)

// Tongue is a language the core words a notification in.
type Tongue string

const (
	// English is the language of the app's words by default.
	English Tongue = "en"
	// Korean is the other language of the app's words.
	Korean Tongue = "ko"
)

// Speech picks the language a notification is worded in: the one the
// person chose with their account, or else the computer's. The core
// words what it tells the person itself, since a notification is raised
// with no page open to word it.
type Speech struct {
	read   func(context.Context) (account.Language, error)
	system string
	now    func() time.Time

	mu    sync.Mutex
	kept  Tongue
	asked time.Time
}

// speechKeeps is how long a read choice is reused, so a burst of
// notifications asks the platform once. A change made on another
// computer is honoured within it.
const speechKeeps = time.Minute

// NewSpeech returns a Speech that reads the person's choice by read,
// and takes system, a locale name such as "ko_KR.UTF-8", for the
// computer's language.
func NewSpeech(read func(context.Context) (account.Language, error), system string) *Speech {
	return &Speech{read: read, system: system, now: time.Now}
}

// Tongue is the language to word a notification in now. A choice that
// cannot be read, as when the person is signed out or the platform is
// out of reach, falls back to the computer's language.
func (s *Speech) Tongue(ctx context.Context) Tongue {
	if s == nil {
		return English
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.kept != "" && s.now().Sub(s.asked) < speechKeeps {
		return s.kept
	}
	tongue := tongueOf(s.system)
	if s.read != nil {
		ctx, cancel := context.WithTimeout(ctx, listWait)
		defer cancel()
		chosen, err := s.read(ctx)
		if err != nil {
			// Not kept: the next notification asks again.
			return tongue
		}
		if chosen != systemLanguage {
			tongue = tongueOf(string(chosen))
		}
	}
	s.kept, s.asked = tongue, s.now()
	return tongue
}

// Reset forgets the language read, as when the person signs in or out
// or changes the choice, so the next notification is worded in the
// language of whoever is signed in then.
func (s *Speech) Reset() {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.kept = ""
	s.mu.Unlock()
}

// systemLanguage is the choice that leaves the language to the computer.
const systemLanguage account.Language = "system"

// tongueOf is Korean for a locale name whose language is ko ("ko",
// "ko-KR", "ko_KR.UTF-8"), and English for any other, "kok" included.
func tongueOf(locale string) Tongue {
	end := strings.IndexAny(locale, "-_.@")
	if end < 0 {
		end = len(locale)
	}
	if strings.EqualFold(locale[:end], "ko") {
		return Korean
	}
	return English
}

// faultWords words a Bot that stopped responding since a time.
func faultWords(t Tongue, bot string, since time.Time) (title, body string) {
	at := since.Local().Format("15:04")
	if t == Korean {
		return bot + " 응답 없음", at + " 이후 응답이 없습니다."
	}
	return bot + " stopped responding", "No word from it since " + at
}

// startWords words a Bot that could not start.
func startWords(t Tongue, bot string) (title, body string) {
	if t == Korean {
		return bot + " 시작하지 못함", "garam을 열어 이유를 확인하세요."
	}
	return bot + " couldn't start", "Open garam to see why."
}

// egressStopWords words the stop of bot's workspace in org, which its
// place made for the workspace's egress and keeps until an
// administrator starts it again (garam#2902).
func egressStopWords(t Tongue, org, bot string) (title, body string) {
	if t == Korean {
		return org + "의 " + bot + " 작업 공간 중지됨", "작업 공간이 허용된 네트워크 사용량(메일 포트 시도나 새 연결 수)을 넘어 중지되었습니다. 봇 페이지에서 확인하세요."
	}
	return bot + "'s workspace stopped in " + org, "Its workspace went past the network use its place allows (tries at mail ports or new connections) and was stopped. Check it on the bot page."
}

// diskFullWords words the stop of bot's workspace in org, which its
// place made because the workspace filled its disk, and keeps until an
// administrator starts it again (garam#2747).
func diskFullWords(t Tongue, org, bot string) (title, body string) {
	if t == Korean {
		return org + "의 " + bot + " 작업 공간 중지됨", "작업 공간이 디스크를 가득 채워 중지되었습니다. 봇 페이지에서 확인하세요."
	}
	return bot + "'s workspace stopped in " + org, "Its workspace filled its disk and was stopped. Check it on the bot page."
}

// chatWords words a chat from sender, a reply when replied.
func chatWords(t Tongue, sender string, replied bool) (title, body string) {
	switch {
	case t == Korean && replied:
		return sender + "님이 답했습니다", "garam을 열어 읽어 보세요."
	case t == Korean:
		return sender + "님이 메시지를 보냈습니다", "garam을 열어 읽어 보세요."
	case replied:
		return sender + " replied", "Open garam to read it."
	}
	return sender + " wrote to you", "Open garam to read it."
}

// unansweredWords words an owner's answer that is none of a card's
// buttons: closed, or declined.
func unansweredWords(t Tongue, closed bool) string {
	switch {
	case t == Korean && closed:
		return "닫음"
	case t == Korean:
		return "하지 않음"
	case closed:
		return "Closed"
	}
	return "Not now"
}

// sendWords words an owner's answer to a held send.
func sendWords(t Tongue, allowed bool) string {
	switch {
	case t == Korean && allowed:
		return "보내기"
	case t == Korean:
		return "보내지 않기"
	case allowed:
		return "Send"
	}
	return "Don’t send"
}

// failingWords words the wakes of bot that keep failing.
func failingWords(t Tongue, bot string) (title, body string) {
	if t == Korean {
		return bot + "을(를) 깨우는 일이 계속 실패합니다", "점점 늦춰 다시 깨웁니다. 메시지는 남아 있습니다."
	}
	return "Waking " + bot + " keeps failing", "It is woken again, less and less often. The messages are kept."
}

// unwokenWords words a message of sender's to bot, which woke nobody.
func unwokenWords(t Tongue, bot, sender string) (title, body string) {
	if t == Korean {
		return sender + "의 메시지가 " + bot + "에게 왔습니다", "다른 사람의 메시지로는 깨우지 않습니다. 받은함에 남아 있습니다."
	}
	return "A message from " + sender + " for " + bot, "Another person's message wakes no bot. It is kept in the Inbox."
}

// wantedWords words that work others gave bot waits, as its owner lets
// none start it.
func wantedWords(t Tongue, bot string) (title, body string) {
	if t == Korean {
		return bot + "에게 온 일이 기다리고 있습니다", "다른 사람이 준 일은 저절로 시작하지 않습니다. 봇의 설정에서 누구의 일로 시작할지 고릅니다."
	}
	return "Work is waiting for " + bot, "What others give it does not start by itself. Choose whose work starts it in its settings."
}

// limitedWords words the limit that holds back bot's wakes.
func limitedWords(t Tongue, bot string) (title, body string) {
	if t == Korean {
		return bot + "에게 온 메시지가 쌓여 있습니다", "한도에 닿아 지금은 깨우지 않습니다. 쌓인 것은 남아 있습니다."
	}
	return "Messages are waiting for " + bot, "A limit was reached, so it is not woken now. What piled up is kept."
}

// workersWords words the limit on how often the workers of bot wake it.
func workersWords(t Tongue, bot string) (title, body string) {
	if t == Korean {
		return bot + "의 작업자가 끝낸 일이 쌓여 있습니다", "한도에 닿아 지금은 이어서 하지 않습니다. 그 봇에게 글을 쓰면 이어서 합니다."
	}
	return "What the workers of " + bot + " finished is waiting", "A limit was reached, so it does not go on now. It goes on once you write to it."
}
