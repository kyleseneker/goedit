package editor

// Hint describes a key that could come next.
type Hint struct{ Key, Text string }

// menu holds the commands that start with Space, in the order they are shown.
var menu = []struct {
	Hint
	run func(*Editor)
}{
	{Hint{"f", "find a file"}, func(e *Editor) { e.pickFile(root()) }},
	{Hint{"o", "open a recent file"}, (*Editor).pickRecent},
	{Hint{"b", "switch to an open file"}, (*Editor).pickOpenFile},
	{Hint{"/", "search the project"}, func(e *Editor) { e.pickText("") }},
	{Hint{"*", "search the project for this word"}, (*Editor).pickWord},
	{Hint{"s", "go to a name in this file"}, (*Editor).pickSymbol},
	{Hint{"S", "go to a name in the project"}, (*Editor).pickProjectSymbol},
	{Hint{"d", "list problems"}, (*Editor).pickProblem},
	{Hint{"a", "fix or improve this"}, (*Editor).fix},
	{Hint{"r", "rename this"}, (*Editor).rename},
	{Hint{"u", "undo a change to several files"}, (*Editor).undoWide},
	{Hint{"=", "format the file"}, (*Editor).formatFile},
	{Hint{"c", "show what was here before"}, (*Editor).showHunk},
	{Hint{"z", "take back the change here"}, (*Editor).undoHunk},
	{Hint{"?", "find help"}, func(e *Editor) { e.findHelp("") }},
	{Hint{"'", "back to the last list"}, (*Editor).pickAgain},
}

func menuActions() map[string]action {
	all := map[string]action{}
	for _, m := range menu {
		all[" "+m.Key] = action{run: func(e *Editor, _ *View, _ command) { m.run(e) }}
	}
	return all
}

// Hints returns what can follow the keys typed so far, if that needs
// explaining.
func (e *Editor) Hints() []Hint {
	if n := len(e.pending); n == 0 || e.pending[n-1].String() != " " {
		return nil
	}
	var all []Hint
	for _, m := range menu {
		all = append(all, m.Hint)
	}
	return all
}
