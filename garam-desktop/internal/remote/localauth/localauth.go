// Package localauth asks the person at a Mac for Touch ID or the Mac's
// login password through LocalAuthentication, before a step of remote use
// that takes the approval key (ADR-0515).
package localauth

import (
	"context"
	"os"
	"strings"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/remote"
	"github.com/garamsh/garam/lib/errorx"
)

// What macOS answers a question with: 0, or a code of LAError.
const (
	codeConfirmed            = 0
	codeAuthenticationFailed = -1
	codeUserCancel           = -2
	codeUserFallback         = -3
	codeSystemCancel         = -4
	codePasscodeNotSet       = -5
	codeAppCancel            = -9
	codeNotInteractive       = -1004
)

// lookEvery is how often a wait for the answer looks whether the step
// that asked has ended.
const lookEvery = 100 * time.Millisecond

// question is one that macOS was asked to show.
type question interface {
	// wait waits at most d for the answer.
	wait(d time.Duration) (code int, answered bool)
	// cancel takes the question off the screen.
	cancel()
	// release frees the question, whose answer may still come.
	release()
}

// Confirmer asks one question at a time.
type Confirmer struct {
	ask func(reason string) question
	// language is "ko" for a question worded in Korean.
	language func(context.Context) string
	// uid is who the app runs as.
	uid func() int
	// turn holds a token while a question is on the screen.
	turn chan struct{}
}

var _ remote.Confirmer = (*Confirmer)(nil)

func newConfirmer(ask func(string) question, language func(context.Context) string) *Confirmer {
	return &Confirmer{ask: ask, language: language, uid: os.Geteuid, turn: make(chan struct{}, 1)}
}

// Confirm implements remote.Confirmer. The question says what act is.
func (c *Confirmer) Confirm(ctx context.Context, act remote.Act) error {
	// The administrator's login password is not the person's answer.
	if c.uid() == 0 {
		return remote.ErrAsAdministrator
	}
	select {
	case c.turn <- struct{}{}:
	case <-ctx.Done():
		return ended(ctx)
	}
	defer func() { <-c.turn }()
	reason := words(c.language(ctx), act)
	if ctx.Err() != nil {
		return ended(ctx)
	}
	q := c.ask(reason)
	defer q.release()
	for {
		code, answered := q.wait(lookEvery)
		// An answer that comes once the step has ended confirms nothing.
		if ctx.Err() != nil {
			q.cancel()
			return ended(ctx)
		}
		if answered {
			return answer(code)
		}
	}
}

func ended(ctx context.Context) error {
	return errorx.Wrap(ctx.Err(), "wait for the password", errorx.KindCanceled)
}

// answer is code as remote use knows it. Only codeConfirmed confirms.
func answer(code int) error {
	switch code {
	case codeConfirmed:
		return nil
	// The person closed the question, or asked for another way than it
	// offers.
	case codeUserCancel, codeUserFallback, codeAppCancel:
		return remote.ErrNotConfirmed
	case codePasscodeNotSet:
		return errorx.Wrap(remote.ErrCannotConfirm, "the Mac has no login password", errorx.KindUnavailable)
	}
	// What was given was not accepted, or nobody could be asked: the
	// screen is locked, another took the front, or this session shows no
	// window.
	return remote.ErrNotAsked
}

// words say what act is, in the language. macOS puts the app's name and
// its own words around them.
func words(language string, act remote.Act) string {
	korean := language == "ko"
	say := func(en, ko string) string {
		if korean {
			return ko
		}
		return en
	}
	names := make([]string, len(act.Devices))
	for i, d := range act.Devices {
		names[i] = "“" + d.Name + "”"
	}
	named := strings.Join(names, ", ")
	switch act.Kind {
	case remote.ActTurnOn:
		return say("let your other devices use this Mac", "다른 기기에서 이 Mac 쓰기 켜기")
	case remote.ActAnew:
		return say("start a new list of devices, which ends the present one", "지금 목록을 끝내고 새 기기 목록 시작하기")
	case remote.ActJoin:
		return say("add this Mac to your devices", "이 Mac을 내 기기에 더하기")
	case remote.ActLeave:
		return say("move this Mac to your account’s other list of devices", "이 Mac을 계정의 다른 기기 목록으로 옮기기")
	case remote.ActAdd:
		return say("allow "+named+" to read your chats and talk to your bots", named+"에 채팅 읽기와 봇과 대화하기 허용하기")
	case remote.ActRemove:
		return say("remove "+named+" from your devices", named+" 기기를 내 기기에서 빼기")
	case remote.ActGoOn:
		return say("go on with use from your other devices", "멈춘 ‘다른 기기에서 쓰기’ 이어 가기")
	case remote.ActForget:
		return say("delete this Mac’s keys for use from your other devices", "‘다른 기기에서 쓰기’에 쓰는 이 Mac의 열쇠 지우기")
	}
	return say("change how your other devices use this Mac", "‘다른 기기에서 쓰기’ 바꾸기")
}
