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
			Arguments: `{"kind":"choose","question":"Which day?","context":"c","choices":[{"label":"Monday","note":"early"},{"label":"Friday","note":"late"}]}`,
			Draft: hubtool.AskDraft{Kind: hubtool.AskChoose, Question: "Which day?", Context: "c",
				Choices: []hubtool.AskChoice{{Label: "Monday", Note: "early"}, {Label: "Friday", Note: "late"}}},
		},
		{
			Arguments: `{"kind":"contact","question":"Which Kim?","context":"c","contacts":["` + kim + `","` + lee + `"]}`,
			Draft:     hubtool.AskDraft{Kind: hubtool.AskContact, Question: "Which Kim?", Context: "c", Contacts: []string{kim, lee}},
		},
		{
			Arguments: `{"kind":"skill","question":"Add this?","context":"c","skills":["p-1"]}`,
			Draft:     hubtool.AskDraft{Kind: hubtool.AskSkill, Question: "Add this?", Context: "c", Skills: []string{"p-1"}},
		},
		{
			Arguments: `{"kind":"connector","question":"May I?","context":"c","connector":"c-1"}`,
			Draft:     hubtool.AskDraft{Kind: hubtool.AskConnector, Question: "May I?", Context: "c", Connector: "c-1"},
		},
	}
}
