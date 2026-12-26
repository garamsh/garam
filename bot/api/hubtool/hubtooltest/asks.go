package hubtooltest

import "github.com/garamsh/garam/bot/api/hubtool"

// AskExample is one call of ask_in_chat and what a place is asked by it.
type AskExample struct {
	Arguments string
	Draft     hubtool.AskDraft
}

// AskExamples answers a call of each kind a bot asks for, which every place is asked alike.
func AskExamples() []AskExample {
	return []AskExample{
		{
			Arguments: `{"kind":"choose","question":"Which day?","choices":[{"label":"Monday","note":"early"},{"label":"Friday"}]}`,
			Draft: hubtool.AskDraft{Kind: hubtool.AskChoose, Question: "Which day?",
				Choices: []hubtool.AskChoice{{Label: "Monday", Note: "early"}, {Label: "Friday"}}},
		},
		{
			Arguments: `{"kind":"choose","question":"Go on?","choices":[{"label":"Yes"}],"task":{"id":"t1","over":"3"}}`,
			Draft: hubtool.AskDraft{Kind: hubtool.AskChoose, Question: "Go on?",
				Choices: []hubtool.AskChoice{{Label: "Yes"}}, Task: &hubtool.AskTask{ID: "t1", Over: "3"}},
		},
		{
			Arguments: `{"kind":"contact","question":"Which Kim?","contacts":["` + kim + `","` + lee + `"]}`,
			Draft:     hubtool.AskDraft{Kind: hubtool.AskContact, Question: "Which Kim?", Contacts: []string{kim, lee}},
		},
		{
			Arguments: `{"kind":"skill","question":"Add this?","skills":["p-1"]}`,
			Draft:     hubtool.AskDraft{Kind: hubtool.AskSkill, Question: "Add this?", Skills: []string{"p-1"}},
		},
		{
			Arguments: `{"kind":"connector","question":"May I?","connector":"c-1"}`,
			Draft:     hubtool.AskDraft{Kind: hubtool.AskConnector, Question: "May I?", Connector: "c-1"},
		},
	}
}
