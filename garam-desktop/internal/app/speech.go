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

// usageStopWords words the stop of an organization's bots on the
// default bot cluster for the month's run time.
func usageStopWords(t Tongue, org string) (title, body string) {
	if t == Korean {
		return org + " 봇 중지됨", "이번 달 실행 시간을 모두 사용해 기본 봇 클러스터의 봇이 중지되었습니다. 한도를 올리려면 운영자에게 요청하세요."
	}
	return org + " bots stopped", "The month's run time on the default bot cluster is used up. Ask your operator to raise the limit."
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
// place made because the workspace filled the disk the organization's
// plan gives it, and keeps until an administrator starts it again
// (garam#2747).
func diskFullWords(t Tongue, org, bot string) (title, body string) {
	if t == Korean {
		return org + "의 " + bot + " 작업 공간 중지됨", "작업 공간이 요금제가 주는 디스크를 가득 채워 중지되었습니다. 봇 페이지에서 확인하세요."
	}
	return bot + "'s workspace stopped in " + org, "Its workspace filled the disk the organization's plan gives it and was stopped. Check it on the bot page."
}

// concurrentBotCapWords words the refusal of bot in org past the cap of
// concurrent bots the organization's plan admits on the default bot
// cluster (garam#2744).
func concurrentBotCapWords(t Tongue, org, bot string) (title, body string) {
	if t == Korean {
		return org + "의 " + bot + " 실행 거부됨", "조직의 요금제가 허용하는 동시 실행 봇 수를 넘어 기본 봇 클러스터가 이 봇을 실행하지 않았습니다. 다른 봇을 지우거나 요금제를 올리세요."
	}
	return bot + " refused in " + org, "The organization's plan admits no more concurrent bots on the default bot cluster, so this bot was not run. Delete another bot or raise the plan."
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
